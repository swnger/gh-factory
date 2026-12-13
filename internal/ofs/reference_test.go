package ofs

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRepositoryFactory(t *testing.T) {
	root := filepath.Join("..", "..")
	f, err := Load(filepath.Join(root, ".copilot-factory"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Type != "shared" || f.Repo.String() != "swnger/gh-factory" {
		t.Fatalf("unexpected factory target %s (%s)", f.Repo, f.Type)
	}
	stages := []string{"implement", "observer", "pr-observer", "remediate", "review", "spec", "triage", "verify"}
	if !slices.Equal(f.Slugs(), stages) {
		t.Fatalf("check factory stages and observer coverage: %v", f.Slugs())
	}
	for slug, a := range f.Automations {
		if !a.Enabled || !a.ActorWrite || a.History {
			t.Errorf("%s: check enabled, actor and session settings", slug)
		}
		for event, opts := range a.Triggers {
			if opts["write_scope"] != "trigger" {
				t.Errorf("%s/%s: expected trigger scope", slug, event)
			}
		}
		push := slug == "implement" || slug == "remediate"
		if slices.Contains(a.Tools, "report_progress") != push ||
			slices.Contains(a.Tools, "create_pull_request") != (slug == "implement") {
			t.Errorf("%s: unexpected code publication tools", slug)
		}
	}
	for _, route := range []struct {
		slug, event, label string
		copilot            bool
	}{
		{"triage", "issue_opened", "", true},
		{"triage", "issue_labeled", "factory:triage", true},
		{"spec", "issue_labeled", "factory:needs-spec", true},
		{"implement", "issue_labeled", "factory:ready", false},
		{"remediate", "pull_request_labeled", "factory:revise", false},
		{"review", "pull_request_opened", "", true},
		{"review", "pull_request_synchronize", "", true},
		{"verify", "pull_request_opened", "", true},
		{"verify", "pull_request_synchronize", "", true},
	} {
		a := f.Automations[route.slug]
		opts := a.Triggers[route.event]
		if opts["allow_copilot_triggers"] != route.copilot {
			t.Errorf("%s/%s: unexpected Copilot routing", route.slug, route.event)
		}
		labels, _ := opts["labels"].([]any)
		if route.label != "" && !slices.Equal(labels, []any{route.label}) {
			t.Errorf("%s: expected only %s", route.slug, route.label)
		}
		if !route.copilot && len(a.Triggers) != 1 {
			t.Errorf("%s: unexpected second entry point", route.slug)
		}
	}
	observer := f.Automations["observer"]
	if observer.Triggers["interval"] == nil {
		t.Error("observer needs a schedule")
	}
	for name, watched := range map[string][]string{
		"observer":    {"triage", "spec", "implement"},
		"pr-observer": {"review", "verify", "remediate"},
	} {
		a := f.Automations[name]
		upstream, _ := a.Triggers["automation_failed"]["automation_ids"].([]any)
		for _, slug := range watched {
			if !slices.Contains(upstream, any(slug)) {
				t.Errorf("%s: missing failure observation for %s", name, slug)
			}
		}
		for _, tool := range a.Tools {
			switch tool {
			case "github/search_issues", "github/search_pull_requests", "github/issue_read", "github/pull_request_read":
			default:
				t.Errorf("%s: unexpected observer tool %s", name, tool)
			}
		}
	}
	if err := f.GenerateSkills(filepath.Join(root, ".github", "skills"), true); err != nil {
		t.Fatal(err)
	}
	if err := f.GeneratePrompts(filepath.Join(root, ".copilot-factory"), true); err != nil {
		t.Fatal(err)
	}
}

func TestReferenceBehavior(t *testing.T) {
	f, err := Load(filepath.Join("..", "..", ".copilot-factory"))
	if err != nil {
		t.Fatal(err)
	}
	for slug, phrases := range map[string][]string{
		"triage":      {"BOUNDED", "without a separate plan", "1. The classification is SPEC", "2. The classification is BOUNDED", "NEEDS INPUT", "Never add this label yourself", "factory:needs-spec", "follow the first that matches", "start no other stage", "do not wait for the answer"},
		"spec":        {"Do you approve this exact plan for implementation?", "AWAITING APPROVAL", "Never add this label yourself", "do not wait for the answer"},
		"implement":   {"Do you approve the linked bounded scope for implementation without a separate plan?", "Do you approve this exact plan for implementation?", "such as a manual run", "The label approves the latest proposal", "People need no fixed wording", "changed the requirements or asked for changes after the proposal", "If you stop", `remove "factory:ready"`, "Factory issue: #N", "Never start a second PR", "one draft PR", "This path ends here", "do not retry it", "never remove and re-add a label"},
		"remediate":   {"since the last \"Factory revision\" comment", "People need no fixed wording", "pushed to the PR after the latest request", "Push once", "such as a manual run", `Remove "factory:revise"`},
		"verify":      {"Factory verify", "current head SHA", "INCOMPLETE", "PASS"},
		"review":      {"Factory review", "current head SHA", "INCOMPLETE", "CHANGES REQUESTED"},
		"observer":    {"read tools only", "last confirmed write"},
		"pr-observer": {"read tools only", "last confirmed write"},
	} {
		a := f.Automations[slug]
		if a.Model != "gpt-6.2-sol" || a.Effort != "high" {
			t.Fatalf("unexpected model for %s", slug)
		}
		for _, phrase := range phrases {
			if !strings.Contains(a.Prompt, phrase) {
				t.Errorf("%s missing %q", slug, phrase)
			}
		}
	}
	o := f.Automations["observer"].Triggers["interval"]
	if o["hour_utc"] != 7 || o["minute_utc"] != 15 {
		t.Fatalf("wrong scan time %v", o)
	}
}

func TestReferencePublication(t *testing.T) {
	f, err := Load(filepath.Join("..", "..", ".copilot-factory"))
	if err != nil {
		t.Fatal(err)
	}
	prompt := strings.Join(strings.Fields(f.Automations["implement"].Prompt), " ")
	if strings.Contains(prompt, "Start a new branch") {
		t.Error("implementation must stay on the branch that GitHub assigned")
	}
	for _, step := range []string{
		"Use the branch that GitHub assigned to this task",
		"Do not create or switch branches",
		"the current branch is the default branch",
		"For documentation changes only",
		"Use report_progress",
		"Verify the remote head SHA",
		"Do not call report_progress after you open the PR",
		"Use create_pull_request",
		"Verify the draft PR",
		"read the comment again and check each value",
		"Finish with a text summary",
		"Do not call report_progress to record completion",
		"stop publishing",
	} {
		_, rest, found := strings.Cut(prompt, step)
		if !found {
			t.Fatalf("missing or out-of-order publication step %q", step)
		}
		prompt = rest
	}
	for _, slug := range []string{"implement", "observer"} {
		if !strings.Contains(f.Automations[slug].Prompt, "Factory publication failed") {
			t.Errorf("%s must use the publication failure marker", slug)
		}
	}
	if !strings.Contains(f.Automations["observer"].Prompt, "even after label removal") {
		t.Error("the daily scan must find publication failures after label removal")
	}
}

func TestReferencePRHandoff(t *testing.T) {
	f, err := Load(filepath.Join("..", "..", ".copilot-factory"))
	if err != nil {
		t.Fatal(err)
	}
	const query = "is:open author:@copilot"
	for _, slug := range []string{"review", "verify", "remediate"} {
		a := f.Automations[slug]
		for event, opts := range a.Triggers {
			if opts["query"] != query {
				t.Errorf("%s/%s: unexpected PR filter %q", slug, event, opts["query"])
			}
		}
		if !slices.Contains(a.Tools, "github/search_issues") {
			t.Errorf("%s cannot find the implementation comment", slug)
		}
		prompt := strings.Join(strings.Fields(a.Prompt), " ")
		for _, required := range []string{
			"Factory implementation", "exact PR URL", "same repository",
			"head branch that starts with copilot/task-", "full base SHA and full head SHA",
			"original head SHA", "ancestor", "repeat the search",
			"the issue that GitHub links to the PR", "The description is only a hint",
			"post one PR comment", "Do not post the same question again",
		} {
			if !strings.Contains(prompt, required) {
				t.Errorf("%s: missing %q", slug, required)
			}
		}
	}
	implementation := f.Automations["implement"].Prompt
	for _, line := range []string{"Factory issue: #N", "Closes #N"} {
		if strings.Count(implementation, "\n"+line+"\n") != 1 {
			t.Errorf("implementation must supply one %q line", line)
		}
	}
	if !strings.Contains(f.Automations["observer"].Prompt, query+" head:copilot/task-") {
		t.Error("observer must find PRs after description changes")
	}
}

func TestReferencePRDiff(t *testing.T) {
	f, err := Load(filepath.Join("..", "..", ".copilot-factory"))
	if err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"review", "verify"} {
		prompt := strings.Join(strings.Fields(f.Automations[slug].Prompt), " ")
		for _, required := range []string{"full PR diff", "merge base", "stop if the base SHA changed"} {
			if !strings.Contains(prompt, required) {
				t.Errorf("%s: missing %q", slug, required)
			}
		}
	}
	verify := strings.Join(strings.Fields(f.Automations["verify"].Prompt), " ")
	for _, required := range []string{
		"Run each check separately",
		"Only cite commands that ran in this session",
		"git merge-base BASE HEAD",
		"git diff --name-status --no-renames BASE...HEAD",
		"git diff --check BASE...HEAD",
		"all pages of the PR file list",
		"INCOMPLETE: you could not check a criterion or the full diff",
	} {
		if !strings.Contains(verify, required) {
			t.Errorf("verify: missing %q", required)
		}
	}
}
