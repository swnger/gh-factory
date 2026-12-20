package ofs

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const referenceDir = "../../examples/reference-factory"

func TestRepositoryFactory(t *testing.T) {
	t.Setenv("GH_HOST", "other.ghe.com") // A hostless manifest still targets GitHub.com.
	f, err := Load(referenceDir)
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
		if slug == "verify" {
			if a.Enabled || len(a.Triggers) != 0 || len(a.Tools) != 0 {
				t.Error("retired verifier must have no events or tools")
			}
			continue
		}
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
		if slices.Contains(a.Tools, "github/issue_artifact_write") != (slug == "triage" || slug == "spec" || slug == "implement") ||
			slices.Contains(a.Tools, "github/pull_request_artifact_write") != (slug == "review") ||
			slices.Contains(a.Tools, "github/issue_artifact_read") != (slug != "pr-observer") ||
			slices.Contains(a.Tools, "github/pull_request_artifact_read") != (slug == "review" || slug == "remediate") {
			t.Errorf("%s: unexpected artifact permissions", slug)
		}
		active := slug != "observer" && slug != "pr-observer"
		if strings.Contains(a.Prompt, "github-reactions") != active {
			t.Errorf("%s: only workers handling requests should signal activity", slug)
		}
		for target, want := range map[string]bool{
			"issue":                       active,
			"issue_comment":               slug == "triage" || slug == "spec" || slug == "remediate",
			"pull_request_review_comment": slug == "remediate",
		} {
			for _, action := range []string{"add", "remove"} {
				tool := "github/" + action + "_" + target + "_reaction"
				if slices.Contains(a.Tools, tool) != want {
					t.Errorf("%s: expected %s enabled=%t", slug, tool, want)
				}
			}
		}
		reply := a.Triggers["issue_comment"]
		if slug == "triage" || slug == "spec" {
			label := "factory:" + slug + "-input"
			if reply["query"] != `is:open label:"`+label+`"` || reply["allow_copilot_triggers"] != false || !strings.Contains(a.Prompt, label) {
				t.Errorf("%s: route only writer replies while waiting for %s", slug, label)
			}
		} else if reply != nil {
			t.Errorf("%s: unexpected issue reply trigger", slug)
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
		{"remediate", "pull_request_labeled", "factory:autofix", true},
		{"review", "pull_request_opened", "", true},
		{"review", "pull_request_synchronize", "", true},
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
		"pr-observer": {"review", "remediate"},
	} {
		a := f.Automations[name]
		upstream, _ := a.Triggers["automation_failed"]["automation_ids"].([]any)
		if len(upstream) != len(watched) {
			t.Errorf("%s: unexpected failure subscriptions %v", name, upstream)
		}
		for _, slug := range watched {
			if !slices.Contains(upstream, any(slug)) {
				t.Errorf("%s: missing failure observation for %s", name, slug)
			}
		}
		for _, tool := range a.Tools {
			switch tool {
			case "github/search_issues", "github/search_pull_requests", "github/issue_read", "github/pull_request_read", "github/issue_artifact_read":
			default:
				t.Errorf("%s: unexpected observer tool %s", name, tool)
			}
		}
	}
	if err := f.GenerateSkills(filepath.Join("..", "..", ".github", "skills"), true); err != nil {
		t.Fatal(err)
	}
	if err := f.GeneratePrompts(referenceDir, true); err != nil {
		t.Fatal(err)
	}
}

func TestReferenceBehavior(t *testing.T) {
	f, err := Load(referenceDir)
	if err != nil {
		t.Fatal(err)
	}
	for name, worker := range f.source.workers {
		if !strings.Contains(worker.Body, "technical-writing") || !strings.Contains(worker.Body, "simplified technical English") {
			t.Errorf("%s: missing shared writing guidance", name)
		}
	}
	for _, name := range []string{"triage", "spec"} {
		gates := f.source.stages[name].Gates
		if len(gates) != 1 || !strings.Contains(f.Automations["implement"].Prompt, gates[0].Value.Prompt) {
			t.Errorf("implementation must recognize the %s approval question", name)
		}
	}
	for slug, phrases := range map[string][]string{
		"triage":    {"Factory triage", "BOUNDED", "SPEC", "NEEDS INPUT", "Never add this label yourself", "requester hasn't authorized planning"},
		"spec":      {"Factory spec", "PRD", "RFC", "ADR", "write no document", "separate issue artifact", "AWAITING APPROVAL", "Never add this label yourself", "exact version", "full text verbatim", "Snapshot:"},
		"implement": {"such as a manual run", "The label approves the latest proposal", "People need no fixed wording", "changed the requirements or asked for changes after the proposal", "If you stop", `remove "factory:ready"`, "Factory issue: #N", "Never start a second PR", "one draft PR", "This path ends here", "do not retry it", "never remove and re-add a label"},
		"remediate": {
			"Do not look up who applied it", "such as a manual run", "use the first matching rule",
			"1. Manual:", "explicit, unhandled request", "current head after the last confirmed revision",
			"Verify from GitHub metadata that the request author is a human with write access",
			"even when a report also qualifies", "People need no fixed wording", "one push after the automatic limit",
			"Manual fixes neither consume nor reset rounds", "Never use an unverified request to expand the report or bypass the limit",
			"2. Automatic: without a verified human request", "Verify its author from GitHub metadata", "Request: factory:autofix",
			"CHANGES REQUESTED + PASS", "CHANGES REQUESTED + FAIL", "NO BLOCKERS + FAIL",
			"already handled", "Reproduce every blocker", "Stop if no round remains",
			"3. Neither qualifies: stop without pushing", "repeat the decision", "route or request changed",
			"Automatic only: add the exact unused marker", "Read it back before pushing", "reserved marker if automatic",
			"Push once", "Verify the remote head SHA", `remove "factory:autofix"`,
		},
		"review": {
			"Factory review", "current head SHA", "either verdict is INCOMPLETE", "NO BLOCKERS and PASS", "CHANGES REQUESTED or FAIL",
			"If all markers are used", `add "factory:needs-human" if absent`, "Do not request another fix",
			"name the next unused marker", "Request: factory:autofix", "Read back the published report",
		},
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
	f, err := Load(referenceDir)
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
	f, err := Load(referenceDir)
	if err != nil {
		t.Fatal(err)
	}
	const query = "is:open author:@copilot"
	for _, slug := range []string{"review", "remediate"} {
		a := f.Automations[slug]
		if slug != "review" && (f.runs[slug].Worker != "implement" || f.runs[slug].Stage != "remediate" || len(a.Triggers) != 1) {
			t.Errorf("%s must reuse implementation in PR-only mode", slug)
		}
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
			"Stop if the base SHA changed", "requirements changed after approval",
			"every included issue artifact", "approved version or full text snapshot",
			"Never treat missing history as zero", "one per confirmed automatic revision, with no gaps",
			"Never remove, reuse or invent a marker", "neither request nor start an automatic fix",
		} {
			if !strings.Contains(prompt, required) {
				t.Errorf("%s: missing %q", slug, required)
			}
		}
	}
	implementation := f.Automations["implement"].Prompt
	if !strings.Contains(implementation, "every included issue artifact") || !strings.Contains(implementation, "compare the entire saved text") {
		t.Error("implementation must check every approved document, including snapshots when GitHub omits history")
	}
	for _, line := range []string{"Factory issue: #N", "Closes #N"} {
		if strings.Count(implementation, "\n"+line+"\n") != 1 {
			t.Errorf("implementation must supply one %q line", line)
		}
	}
	if !strings.Contains(f.Automations["observer"].Prompt, query+" head:copilot/task-") {
		t.Error("observer must find PRs after description changes")
	}
}

func TestReferenceAutofixRounds(t *testing.T) {
	dir := referenceCopy(t)
	const first = "Round markers in order: `factory:autofix-1`"
	const both = first + ", `factory:autofix-2`."
	for _, want := range []string{both, first + "."} {
		if want != both {
			replace(t, dir, "stages/pr.md", both, want)
		}
		f, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, slug := range []string{"review", "remediate"} {
			prompt := f.Automations[slug].Prompt
			if !strings.Contains(prompt, want) || strings.Contains(strings.Replace(prompt, want, "", 1), "factory:autofix-") {
				t.Errorf("%s must use only the shared round list %q", slug, want)
			}
		}
	}
}

func TestReferencePRDiff(t *testing.T) {
	f, err := Load(referenceDir)
	if err != nil {
		t.Fatal(err)
	}
	prompt := strings.Join(strings.Fields(f.Automations["review"].Prompt), " ")
	for _, required := range []string{
		"full PR diff from the merge base",
		"expected result and observed result",
		"severity, file and line, failing case",
		"Report GitHub checks on a separate line",
		"Run each check separately",
		"Only cite commands that ran in this session",
		"git merge-base BASE HEAD",
		"git diff --name-status --no-renames BASE...HEAD",
		"git diff --check BASE...HEAD",
		"all pages of the PR file list",
		"INCOMPLETE: you could not check a criterion or the full diff",
	} {
		if !strings.Contains(prompt, required) {
			t.Errorf("review: missing %q", required)
		}
	}
}
