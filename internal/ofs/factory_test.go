package ofs

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/swnger/gh-factory/internal/githubapi"
)

func put(t *testing.T, dir, path, text string) {
	t.Helper()
	path = filepath.Join(dir, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadLayers(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "factory.yaml", `schemaVersion: "0.1"
name: Demo
repositories: [{owner: o, name: r}]
workerDefaults:
  model: default
  x-copilot: {tools: [one, two], reasoning_effort: low}
x-copilot: {type: shared, write_scope: trigger}
`)
	put(t, dir, "workers/lead/worker.md", "---\nworkerRole: foreman\nmodel: custom\nx-copilot: {tools: [three], continuous_history: true}\n---\nShared instructions.\n")
	put(t, dir, "automations/example/automation.md", strings.ReplaceAll(`---
enabled: false
x-copilot: {tools: [], reasoning_effort: high}
triggers:
  - provider: github
    event: issue_labeled
    filter: {labels: [docs]}
    x-copilot: {write_scope: repository}
---
Run instructions.
`, "\n", "\r\n"))
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := f.Automations["example"]
	if a.Model != "custom" || a.Effort != "high" || a.Enabled || !a.History || len(a.Tools) != 0 ||
		a.Prompt != "Shared instructions.\n\nRun instructions.\n" || a.Triggers["issue_labeled"]["write_scope"] != "repository" {
		t.Fatalf("unexpected resolved spec: %#v", a)
	}
}

func TestRejectInvalidAutomation(t *testing.T) {
	for _, tt := range []struct{ name, header, want string }{
		{"duplicate", "enabled: false\nenabled: true\ntriggers: [{provider: github, event: manual}]", "already defined"},
		{"unsupported provider", "triggers: [{provider: slack, event: received}]", "provider"},
		{"unsupported event", "triggers: [{provider: github, event: issue_status_changed}]", "issue_status_changed"},
		{"bad filter", "triggers: [{provider: github, event: issue_labeled, filter: {labels: docs}}]", "labels"},
		{"missing upstream", "triggers: [{provider: github, event: automation_completed, filter: {automation_ids: [missing]}}]", "unknown upstream"},
		{"cycle", "triggers: [{provider: github, event: automation_failed, filter: {automation_ids: [hello]}}]", "cyclic"},
		{"invalid cron", "triggers: [{provider: schedule, event: cron_fired, schedule: {cron: '17 3 * * *'}}]", "unsupported UTC cron"},
		{"missing worker", "worker: other\ntriggers: [{provider: github, event: manual}]", "unknown worker"},
		{"unknown extension option", "x-copilot: {continous_history: true}\ntriggers: [{provider: github, event: manual}]", "continous_history"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "factory")
			if err := Init(dir, githubapi.Repo{Owner: "o", Name: "r"}); err != nil {
				t.Fatal(err)
			}
			put(t, dir, "automations/hello/automation.md", "---\n"+tt.header+"\n---\nPrompt")
			if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected %q, got %v", tt.want, err)
			}
		})
	}
}

func TestWeeklySchedule(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "factory")
	if err := Init(dir, githubapi.Repo{Owner: "o", Name: "r"}); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "automations/hello/automation.md", "---\ntriggers: [{provider: schedule, event: cron_fired, schedule: {cron: '15 9 * * 1'}}]\n---\nPrompt")
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := githubapi.Options{"cadence": []any{"weekly"}, "minute_utc": 15, "hour_utc": 9, "day_of_week": 1}
	if got := f.Automations["hello"].Triggers["interval"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}
