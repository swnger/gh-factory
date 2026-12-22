package ofs

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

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
	put(t, dir, "factory.yaml", `schemaVersion: "0.2.0"
name: Demo
repositories: [{owner: o, name: r}]
workerDefaults:
  harness: {type: github-copilot, model: default, reasoningLevel: low}
  x-copilot: {tools: [one, two], continuous_history: true}
x-copilot: {type: shared, write_scope: trigger}
`)
	put(t, dir, "workers/lead/worker.md", "---\nworkerRole: foreman\n---\n")
	put(t, dir, "automations/inherited/automation.md", "---\ntriggers: [{provider: github, event: issue_opened}]\n---\nIndependent prompt.")
	put(t, dir, "automations/example/automation.md", strings.ReplaceAll(`---
enabled: false
harness: {model: custom, reasoningLevel: high}
x-copilot: {tools: []}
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
			minimal(t, dir)
			put(t, dir, "automations/hello/automation.md", "---\n"+tt.header+"\n---\nPrompt")
			if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected %q, got %v", tt.want, err)
			}
		})
	}
}

func minimal(t *testing.T, dir string) {
	t.Helper()
	put(t, dir, "factory.yaml", "schemaVersion: '0.2.0'\nname: Demo\nrepositories: [{owner: o, name: r}]\nworkerDefaults: {model: one}\n")
	put(t, dir, "workers/lead/worker.md", "---\nworkerRole: foreman\n---\n")
}
func TestFilterCannotOverridePolicy(t *testing.T) {
	_, err := buildTriggers([]trigger{{Provider: "github", Event: "issue_opened", Filter: githubapi.Options{"write_scope": "repository"}}}, "trigger")
	if err == nil || !strings.Contains(err.Error(), "filter.write_scope") {
		t.Fatalf("expected policy error, got %v", err)
	}
}
func TestInvalidInit(t *testing.T) {
	root := t.TempDir()
	_, err := Init(filepath.Join(root, "nested", "factory"), githubapi.Repo{Owner: "o", Name: "r"}, fstest.MapFS{"factory.yaml": {Data: []byte("bad: value")}})
	files, readErr := os.ReadDir(root)
	if err == nil || readErr != nil || len(files) != 0 {
		t.Fatalf("bad publication %v %v %v", files, err, readErr)
	}
}
func TestAutomationRequiresOwnPrompt(t *testing.T) {
	dir := t.TempDir()
	minimal(t, dir)
	put(t, dir, "automations/empty/automation.md", "---\ntriggers: [{provider: github, event: manual}]\n---\n \t\n")
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "nonblank composed prompt") {
		t.Fatalf("expected blank automation prompt to fail, got %v", err)
	}
}

func TestWeeklySchedule(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "factory")
	minimal(t, dir)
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

func TestWorkerLayers(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "factory.yaml", `schemaVersion: "0.2.0"
name: Test
repositories: [{owner: o, name: r}]
workerDefaults:
  harness: {type: github-copilot, model: inherited, reasoningLevel: low, auth: {source: environment}}
  mcpServers: {example: {command: example}}
  secrets: [KEY]
  x-copilot: {tools: [one], write_scope: trigger}
`)
	put(t, dir, workerPath("lead"), "---\nworkerRole: foreman\n---\n")
	put(t, dir, workerPath("dev"), `---
harness: {type: null, model: null, reasoningLevel: high, auth: null}
requiredRepos: [{owner: o, name: r}]
secrets: []
mcpServers: {}
x-copilot: {tools: [two], require_actor_write_permission: false}
---
Worker text.
`)
	put(t, dir, "skills/check/SKILL.md", "---\nname: check\ndescription: Check\n---\nShared text.")
	put(t, dir, "skills/report/SKILL.md", "---\nname: report\ndescription: Report\n---\nReport results.")
	for name, setting := range map[string]string{"inherited": "model: null", "clear": "harness: {reasoningLevel: null}", "empty": "harness: {model: '', reasoningLevel: ''}"} {
		put(t, dir, automationPath(name), "---\nworker: dev\n"+setting+"\ntriggers: [{provider: github, event: issue_opened}]\n---\nEvent.")
	}
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := f.Automations["inherited"]
	if a.Model != "inherited" || a.Effort != "high" || a.ActorWrite || !reflect.DeepEqual(a.Tools, []string{"two"}) {
		t.Fatalf("bad inheritance %#v", a)
	}
	if want := "Worker text.\n\nEvent."; a.Prompt != want {
		t.Fatalf("shared skills are published, not added to prompts: got %q", a.Prompt)
	}
	if body := f.source.skills["check"]["SKILL.md"]; body != "---\nname: check\ndescription: Check\n---\n"+generated+"Shared text." {
		t.Fatalf("expected the skill with the marker after its frontmatter, got %q", body)
	}
	put(t, dir, "workers/dev/skills/check/SKILL.md", "---\nname: check\ndescription: Check\n---\nWorker skill.")
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "cannot limit a skill to one worker") {
		t.Fatalf("expected worker skills to be rejected, got %v", err)
	}
	if f.Automations["clear"].Effort != "" || f.Automations["empty"].Effort != "" || f.Automations["empty"].Model != "" || !strings.Contains(f.runs["clear"].origin["reasoningLevel"], "clear/automation.md") {
		t.Fatal("clear or provenance lost")
	}
}

func referenceCopy(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(referenceDir)); err != nil {
		t.Fatal(err)
	}
	return dir
}
func replace(t *testing.T, dir, path, old, next string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, path))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("no %q in %s", old, path)
	}
	put(t, dir, path, strings.Replace(string(data), old, next, 1))
}

func TestCompilerDiagnostics(t *testing.T) {
	for _, test := range []struct{ path, old, new, want string }{
		{"factory.yaml", "workerDefaults:", "x-mission-control: {candidate_label: 'eval: example'}\nworkerDefaults:", ""},
		{"factory.yaml", "workerDefaults:", "x-mission-control: {candidate_label: ' '}\nworkerDefaults:", "candidate_label"},
		{"factory.yaml", "workerDefaults:", "x-mission-control: {candidate_label: false}\nworkerDefaults:", "candidate_label"},
		{"factory.yaml", "workerDefaults:", "x-mission-control: {candidate_lable: example}\nworkerDefaults:", "candidate_lable"},
		{"factory.yaml", "workerDefaults:", "defaults:", "workerDefaults"},
		{"factory.yaml", "worker: foreman", "worker: triage", "blueprint.worker"},
		{"factory.yaml", "to: triage", "to: end", "start.to"},
		{"factory.yaml", "to: triage", "to: review", ""},
		{"factory.yaml", "stages/pr.md", "../pr.md", "relative path"},
		{"factory.yaml", "stages/pr.md", "stages/gone.md", "prompt.file"},
		{"factory.yaml", "to: end", "to: implement", "reachable end"},
		{"factory.yaml", "to: triage", "to: implement", ""},
		{"factory.yaml", "granted bounded_approval", "granted a decision", "allow_copilot_triggers"},
		{"factory.yaml", "bounded_approval:", "second: {prompt: Ask, outputs: Response}\n        bounded_approval:", "multiple ordered pauses"},
		{workerPath("foreman"), "workerRole: foreman", "workerRole: custom", "exactly one foreman"},
		{workerPath("triage"), "workerRole: triage", "workerRole: foreman", "exactly one foreman"},
		{workerPath("triage"), "workerRole: triage", "spawnableBy: []", "spawnableBy"},
		{workerPath("triage"), "workerRole: triage", "networkPolicy: {}", "networkPolicy"},
		{workerPath("triage"), "workerRole: triage", "runner: missing", "runner"},
		{workerPath("triage"), "workerRole: triage", "requiredRepos: [{owner: x, name: y}]", "requiredRepos"},
		{workerPath("triage"), "workerRole: triage", "secrets: [KEY]", "secrets"},
		{automationPath("review"), "stage: review", "stage: gone", "stage"},
		{automationPath("review"), "stage: review", "stage: review\nworker: review", "forbids worker"},
		{automationPath("review"), "stage: review", "stage: review\nmodel: null", "forbids model"},
		{automationPath("review"), "stage: review", "stage: review\nsecrets: []", "forbids secrets"},
		{automationPath("spec"), "allow_copilot_triggers: true", "allow_copilot_triggers: false", "allow_copilot_triggers"},
		{automationPath("spec"), "factory:needs-spec", "factory:ready", "conflicts"},
		{automationPath("spec"), "is:open", "is:closed", "query"},
		{automationPath("spec"), `is:open label:"factory:spec-input"`, `is:open label:"factory:spec-input" OR is:closed`, "query"},
		{automationPath("implement"), "allow_copilot_triggers: false", "allow_copilot_triggers: true", "allow_copilot_triggers"},
		{automationPath("implement"), "github/update_issue_labels", "github/list_label", "update_issue_labels"},
		{automationPath("remediate"), "github/update_issue_labels", "github/list_label", "update_issue_labels"},
		{automationPath("remediate"), "allow_copilot_triggers: true", "allow_copilot_triggers: false", "allow_copilot_triggers"},
		{automationPath("remediate"), "tools:", "require_actor_write_permission: false\n  tools:", "require_actor_write_permission"},
		{automationPath("remediate"), "tools:", "write_scope: repository\n  tools:", "trigger write_scope"},
		{automationPath("remediate"), "report_progress", "create_pull_request", "without create_pull_request"},
		{automationPath("remediate"), "report_progress", "report_progress\n    - github/merge_pull_request", "outside the automatic revision"},
		{automationPath("remediate"), "github/pull_request_artifact_read", "github/pull_request_artifact_write", "outside the automatic revision"},
		{automationPath("remediate"), "github/add_issue_reaction", "github/issue_artifact_write", "outside the automatic revision"},
		{automationPath("remediate"), "github/add_issue_reaction", "upload_attachment", "outside the automatic revision"},
		{automationPath("review"), "github/add_issue_reaction", "github/add_issue_comment_reaction", "outside the automatic revision"},
		{automationPath("review"), "github/pull_request_artifact_write", "github/issue_artifact_write", "outside the automatic revision"},
		{automationPath("review"), "github/update_issue_labels", "github/list_label", "update_issue_labels"},
		{automationPath("review"), "tools:", "write_scope: repository\n  tools:", "trigger write_scope"},
		{automationPath("review"), "pull_request_opened", "pull_request_reopened", "PR open or synchronize"},
		{automationPath("review"), "enabled: true", "enabled: false", "matching review handoff"},
		{workerPath("review"), "workerRole: review", "workerRole: custom", "only a review worker"},
		{"factory.yaml", "- stage: remediate", "- stage: end", "matching review handoff"},
		{automationPath("triage"), "github/update_issue_labels", "github/list_label", "update_issue_labels"},
		{automationPath("triage"), "event: issue_opened", "event: pull_request_opened", "write_scope"},
		{automationPath("observer"), "triage, spec, implement", "triage, spec, implement, verify", "automation_ids"},
		{"stages/spec.md", "Read the issue", strings.Repeat("x", 9900), "10000"},
		{"stages/triage.md", `Add "factory:needs-spec" to this issue`, "Add the planning label to this issue", `name "factory:needs-spec", the label that starts stage spec`},
		{"stages/spec.md", `"Do you approve this exact proposal for implementation?"`, `"Do you approve this proposal?"`, "quote the question of gate plan_approval"},
		{"stages/spec.md", "Do you approve this exact proposal for implementation?", "Do you approve this exact\n   proposal for implementation?", ""},
		{"stages/pr.md", "## PR checks", `Never add "factory:ready".`, `remove "factory:ready": it starts stage implement, and stage remediate does not route there`},
	} {
		t.Run(test.path+" "+test.old, func(t *testing.T) {
			dir := referenceCopy(t)
			replace(t, dir, test.path, test.old, test.new)
			_, err := Load(dir)
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("want %q, got %v", test.want, err)
			}
		})
	}
}

func TestAutomaticWriterRequiresItsOwnHandoff(t *testing.T) {
	dir := referenceCopy(t)
	data, err := os.ReadFile(filepath.Join(dir, automationPath("remediate")))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ old, next, want string }{
		{"is:open author:@copilot", "is:open", "matching review handoff"},
		{"allow_copilot_triggers: true", "allow_copilot_triggers: false", "conflicts"},
		{"factory:autofix", "factory:other", "ambiguous"},
	} {
		put(t, dir, automationPath("other"), strings.Replace(string(data), test.old, test.next, 1))
		if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatalf("second writer with %q: want %q, got %v", test.next, test.want, err)
		}
	}
}

func TestStagePromptNamesItsStartLabel(t *testing.T) {
	dir := referenceCopy(t)
	path := filepath.Join(dir, "stages", "implement.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, "stages/implement.md", strings.ReplaceAll(string(data), `"factory:ready"`, "the label"))
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), `name "factory:ready", the label that starts stage implement`) {
		t.Fatalf("expected a missing start label, got %v", err)
	}
}

func TestAmbiguousAndUnsafe(t *testing.T) {
	dir := referenceCopy(t)
	data, err := os.ReadFile(filepath.Join(dir, automationPath("spec")))
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, automationPath("second"), string(data))
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("expected ambiguity, got %v", err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "unsafe")); err != nil {
		t.Skip(err)
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink refusal, got %v", err)
	}
}

func TestRevisionLoopWithExit(t *testing.T) {
	dir := referenceCopy(t)
	replace(t, dir, "factory.yaml", "- stage: spec", "- stage: triage\n          when: The requester supplied new input.\n        - stage: spec")
	if _, err := Load(dir); err != nil {
		t.Fatal(err)
	}
}
