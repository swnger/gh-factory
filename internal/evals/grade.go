package evals

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Output struct {
	Case              string
	Repeat            int
	Report, Error     string
	ElapsedMS, Tokens *int64
	Trace             json.RawMessage
}
type Batch struct {
	Name, Set, Revision, Model, Harness, Events string
	FactoryDir                                  string `json:",omitempty"`
	Repeats                                     int
	Outputs                                     []Output
}
type Trial struct {
	Output
	Passed             *bool
	Spec, ATIF, Result json.RawMessage
}
type Experiment struct {
	Batch
	ID, Vally string
	Created   time.Time
	Trials    []Trial
}

func (l Library) recording(c Case) Output {
	out := Output{Case: c.Hash, Repeat: 1}
	var reports []string
	for _, a := range l.Sources[c.Source].Attempts {
		if c.Session != "" && a.ID != c.Session {
			continue
		}
		if a.Report == nil || strings.TrimSpace(a.Report.Body) == "" {
			out.Error = "No matching GitHub result comment for " + a.Automation
			return out
		}
		reports = append(reports, a.Report.Body)
	}
	out.Report = strings.Join(reports, "\n\n")
	return out
}

func (l Library) grade(ctx context.Context, b Batch, study string) (string, error) {
	s, ok := l.Sets[b.Set]
	if !ok {
		return "", errors.New("unknown frozen set")
	}
	if study != "" && l.Studies[study].ID == "" {
		return "", errors.New("unknown study")
	}
	if b.Revision == "" {
		b = Batch{Name: "Grade recording · " + s.Name, Set: s.ID, Repeats: 1}
		for _, c := range s.Cases {
			b.Outputs = append(b.Outputs, l.recording(c))
		}
	} else {
		b.Name = strings.TrimSpace(b.Name)
		b.Harness = strings.TrimSpace(b.Harness)
		b.Events = strings.TrimSpace(b.Events)
		b.Model = strings.TrimSpace(b.Model)
		if b.Name == "" || b.Harness == "" || b.Events == "" || b.Model == "" || b.Repeats < 1 || b.Repeats > 100 || len(b.Outputs) == 0 {
			return "", errors.New("supply name, model settings, harness, events, 1–100 repeats and outputs")
		}
	}
	cases := map[string]Case{}
	for _, c := range s.Cases {
		cases[c.Hash] = c
	}
	seen := map[string]bool{}
	for _, o := range b.Outputs {
		key := fmt.Sprintf("%s/%d", o.Case, o.Repeat)
		if _, ok := cases[o.Case]; !ok || seen[key] || o.Repeat < 1 || o.Repeat > b.Repeats {
			return "", fmt.Errorf("unknown, duplicate or out-of-range trial %s", key)
		}
		if o.ElapsedMS != nil && *o.ElapsedMS < 0 || o.Tokens != nil && *o.Tokens < 0 {
			return "", errors.New("negative trial metric")
		}
		seen[key] = true
	}
	dir, err := os.MkdirTemp("", "factory-grade-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	command := func(ctx context.Context, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, "vally", args...)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "VALLY_TELEMETRY_OPTOUT=1", "DO_NOT_TRACK=1"}
		return cmd
	}
	v, err := command(ctx, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("install @microsoft/vally-cli@0.23.0 on PATH: %w", err)
	}
	e := Experiment{Batch: b, ID: uuid.NewString(), Created: time.Now().UTC(), Vally: strings.TrimSpace(string(v))}
	e.Outputs = nil
	for _, o := range b.Outputs {
		t := Trial{Output: o}
		c := cases[o.Case]
		if t.Error == "" && len(c.Checks) == 0 {
			t.Error = "No expected text frozen. Derive a set with checks."
		}
		if t.Error == "" && strings.TrimSpace(t.Report) == "" {
			t.Error = "Missing output text"
		}
		if t.Error == "" {
			t.Spec, t.ATIF = stimulus(c, o)
			if err := os.WriteFile(filepath.Join(dir, "eval.yaml"), t.Spec, 0600); err != nil {
				return "", err
			}
			timeout, cancel := context.WithTimeout(ctx, time.Minute)
			cmd := command(timeout, "grade", "-e", "eval.yaml", "--backend", "local", "--output", "jsonl", "--run-id", e.ID)
			cmd.Stdin = bytes.NewReader(t.ATIF)
			data, err := cmd.Output()
			cancel()
			if err != nil {
				t.Error = fmt.Sprintf("Vally grade: %v", err)
				var exit *exec.ExitError
				if errors.As(err, &exit) {
					t.Error += " " + string(exit.Stderr)
				}
			} else {
				t.read(data, len(c.Checks))
			}
		}
		e.Trials = append(e.Trials, t)
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	l.Experiments[e.ID] = e
	if study != "" {
		g := l.Studies[study]
		g.Experiments = append(g.Experiments, e.ID)
		l.Studies[study] = g
	}
	return e.ID, nil
}

func stimulus(c Case, o Output) ([]byte, []byte) {
	var graders []map[string]any
	for _, check := range c.Checks {
		text, negative := strings.CutPrefix(check, "!")
		graders = append(graders, map[string]any{"type": "output-contains", "config": map[string]any{"substring": text, "case_sensitive": true, "negate": negative}})
	}
	name := fmt.Sprintf("case-%s-%d", c.Hash, o.Repeat)
	spec, _ := json.Marshal(map[string]any{"name": "report-text-v1", "stimuli": []any{map[string]any{"name": name, "prompt": c.Hash, "graders": graders}}})
	atif, _ := json.Marshal(map[string]any{"schema_version": "ATIF-v1.6", "session_id": name, "agent": map[string]string{"name": "factory-recording", "version": "1"}, "steps": []any{map[string]any{"step_id": 1, "source": "user", "message": c.Hash}, map[string]any{"step_id": 2, "source": "agent", "message": o.Report}}})
	return spec, atif
}

func (t *Trial) read(data []byte, count int) {
	var result struct {
		Status      string
		Trajectory  struct{ Output string }
		GradeResult struct {
			Passed  *bool
			Details []struct{ Passed *bool }
		}
	}
	if json.Unmarshal(data, &result) != nil || result.Status != "success" || result.Trajectory.Output != t.Report || result.GradeResult.Passed == nil || len(result.GradeResult.Details) != count {
		t.Error = "Incomplete or mismatched Vally result"
		return
	}
	for _, d := range result.GradeResult.Details {
		if d.Passed == nil {
			t.Error = "Missing check result"
			return
		}
	}
	t.Result = data
	t.Passed = result.GradeResult.Passed
}
