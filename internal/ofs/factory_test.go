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

func TestAutomationOverridesFactoryDefaults(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "factory.yaml", `schemaVersion: "0.1"
name: Demo
repositories: [{owner: o, name: r}]
defaults:
  model: default
  x-copilot: {tools: [one, two], reasoning_effort: low, continuous_history: true}
x-copilot: {type: shared, write_scope: trigger}
`)
	put(t, dir, "automations/inherited/automation.md", "---\ntriggers: [{provider: github, event: issue_opened}]\n---\nIndependent prompt.")
	put(t, dir, "automations/example/automation.md", strings.ReplaceAll(`---
enabled: false
model: custom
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
		a.Prompt != "Run instructions.\n" || a.Triggers["issue_labeled"]["write_scope"] != "repository" {
		t.Fatalf("unexpected resolved spec: %#v", a)
	}
	inherited := f.Automations["inherited"]
	if inherited.Model != "default" || inherited.Effort != "low" || !reflect.DeepEqual(inherited.Tools, []string{"one", "two"}) ||
		inherited.Prompt != "Independent prompt." || inherited.Triggers["issue_opened"]["write_scope"] != "trigger" {
		t.Fatalf("expected unmodified factory defaults and an independent prompt: %#v", inherited)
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
		{"unsupported worker", "worker: other\ntriggers: [{provider: github, event: manual}]", "worker"},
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

func TestTriggerFilterOverridesInheritedWriteScope(t *testing.T) {
	triggers, err := buildTriggers([]trigger{{
		Provider: "github", Event: "issue_opened", Filter: githubapi.Options{"write_scope": "trigger"},
	}}, "repository")
	if err != nil {
		t.Fatal(err)
	}
	if got := triggers["issue_opened"]["write_scope"]; got != "trigger" {
		t.Fatalf("explicit trigger write scope was overridden: got %v", got)
	}
}

func TestWorkerFreeLayout(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "factory")
	if err := Init(dir, githubapi.Repo{Owner: "o", Name: "r"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "workers")); !os.IsNotExist(err) {
		t.Fatalf("init should not create workers: stat returned %v", err)
	}
	put(t, dir, "workers/lead/worker.md", "unused")
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "workers") {
		t.Fatalf("expected unsupported workers directory, got %v", err)
	}
}

func TestRejectWorkerDefaults(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "factory.yaml", "schemaVersion: '0.1'\nname: Demo\nrepositories: [{owner: o, name: r}]\nworkerDefaults: {model: old}\n")
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "workerDefaults") {
		t.Fatalf("expected unsupported workerDefaults, got %v", err)
	}
}

func TestAutomationRequiresOwnPrompt(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "factory.yaml", "schemaVersion: '0.1'\nname: Demo\nrepositories: [{owner: o, name: r}]\ndefaults: {x-copilot: {tools: []}}\n")
	put(t, dir, "automations/empty/automation.md", "---\ntriggers: [{provider: github, event: manual}]\n---\n \t\n")
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "automation prompt must be nonblank") {
		t.Fatalf("expected blank automation prompt to fail, got %v", err)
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
