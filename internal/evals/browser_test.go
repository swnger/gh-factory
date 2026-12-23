package evals

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/swnger/gh-factory/internal/githubapi"
)

// TestBrowser serves a recorded history with the real handler and runs the
// Playwright suite in testdata/browser against it.
func TestBrowser(t *testing.T) {
	probe := exec.Command("node", "-e", "process.exit(require('fs').existsSync(require('playwright').chromium.executablePath()) ? 0 : 1)")
	if err := probe.Run(); err != nil {
		t.Skip("run npm ci and npx playwright install chromium in the repository root for browser tests")
	}
	fakeGitHub(t)
	t.Setenv("TEST_LIVE", "yes")
	dir := t.TempDir()
	db, err := open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	l, err := load(db, "a/b")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 13, 13, 40, 0, 0, time.UTC)
	session := func(id, automation, trigger string, minute int, report string) Attempt {
		a := Attempt{ID: id, Task: "task-" + id, Automation: automation, State: "completed", Trigger: trigger,
			Start: start.Add(time.Duration(minute) * time.Minute), End: start.Add(time.Duration(minute+2) * time.Minute)}
		if report != "" {
			a.Report = &Document{Body: report, URL: "https://github.com/a/b/pull/20#issuecomment-" + id, Created: a.End}
		}
		return a
	}
	// Issue 19 recovers through a revision; issue 18 never leaves a report.
	const sha = "abc1234567890123456789012345678901234567"
	l.seed(Run{ID: "19", Issue: 19, PR: 20,
		Source:  Document{Title: "Format elapsed time", Created: start, Labels: []Label{{Name: "eval:candidate"}}},
		Pull:    Document{Labels: []Label{{Name: "Eval: Candidate"}}},
		Commits: []json.RawMessage{json.RawMessage(`{"sha":"` + sha + `"}`)}, Attempts: []Attempt{
			session("r1", "Factory / Review", "automation_completed", 1, "Head SHA: `"+sha+"`\nReview: CHANGES REQUESTED"),
			session("f1", "Factory / Implementation", "for pull request #20", 4, "Fixed the scope"),
			session("r2", "Factory / Review", "automation_completed", 7, "Review: NO BLOCKERS"),
		}})
	l.seed(Run{ID: "18", Issue: 18, Source: Document{Title: "Build a calculator", Created: start}, Attempts: []Attempt{
		session("i1", "Factory / Implementation", "for issue #18", 1, ""),
		session("i2", "Factory / Implementation", "for issue #18", 4, ""),
	}})
	l.seed(Run{ID: "17", Issue: 17, Source: Document{Title: "Update the getting started guide", Created: start, Labels: []Label{{Name: "save for review"}}}, Attempts: []Attempt{
		session("classify", "Issue Triage", "for new issue #17", 1, "docs: add setup instructions"),
		session("follow", "PR Follow-up", "automation_completed", 4, ""),
	}})
	if err := l.save(db); err != nil {
		t.Fatal(err)
	}
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	gitCheckout(t)
	// The graph needs a branch, an optional return edge and a completion dependency.
	graph := Revision{
		SHA: "def5678", Directory: ".", Name: "Graph fixture",
		Files: map[string]string{"factory.yaml": "name: Graph fixture"},
		Blueprint: Blueprint{
			Start: map[string]any{"to": "triage"},
			Order: []string{"triage", "plan", "implement", "review"},
			Stages: map[string]map[string]any{
				"triage":    {"to": []map[string]string{{"stage": "plan"}, {"stage": "implement"}}},
				"plan":      {"to": "implement"},
				"implement": {"to": "end"},
				"review":    {"to": []map[string]string{{"stage": "implement", "when": "Repeat"}, {"stage": "end", "when": "Done"}}},
			},
		},
		Automations: []Automation{
			{Slug: "implement", Stage: "implement", Name: "Factory / Implementation", Enabled: true},
			{Slug: "review", Stage: "review", Name: "Factory / Review", Enabled: true, Triggers: completionTrigger("implement")},
		},
	}
	graph.MissionControl.CandidateLabel = "eval: candidate"
	triage := triageRevision()
	triage.MissionControl.CandidateLabel = "save for review"
	revs := []Revision{graph, triage}
	if err := os.WriteFile(".copilot-factory.lock.json", []byte(`{"version":1,"repository":"a/b","automations":{"issue-triage":"alpha","verify":"gamma"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	srv := http.Server{Handler: handler(db, githubapi.Repo{Owner: "a", Name: "b"}, dir, "", addr, revs)}
	go srv.Serve(ln)
	defer srv.Close()
	cmd := exec.Command("node", "--test", "testdata/browser/ui.test.cjs")
	cmd.Dir = here
	cmd.Env = append(os.Environ(), "EVALS_URL=http://"+addr+"/")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("browser suite: %v\n%s", err, out)
	}
}
