package ofs

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/swnger/gh-factory/internal/githubapi"
)

const referenceDir = "../../examples/starter-factory"

func loadReference(t *testing.T) *Factory {
	t.Helper()
	f, err := Load(referenceDir)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestRepositoryFactory(t *testing.T) {
	t.Setenv("GH_HOST", "other.ghe.com") // A hostless manifest still targets GitHub.com.
	f := loadReference(t)
	if f.Type != "shared" || f.Repo.String() != "swnger/gh-factory" {
		t.Fatalf("unexpected factory target %s (%s)", f.Repo, f.Type)
	}
	if err := f.GenerateSkills(filepath.Join("..", "..", ".github", "skills"), true); err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateAutomations(true); err != nil {
		t.Fatal(err)
	}
}

// Check the whole entry surface. An additional trigger on the right automation
// can still bypass an approval or start a second billable session.
func TestReferenceTriggers(t *testing.T) {
	f := loadReference(t)
	issue := func(label string, copilot bool) githubapi.Options {
		o := githubapi.Options{"query": "is:open", "allow_copilot_triggers": copilot}
		if label != "" {
			o["labels"] = []any{label}
		}
		return o
	}
	reply := func(label string) githubapi.Options {
		return githubapi.Options{"query": `is:open label:"` + label + `"`, "allow_copilot_triggers": false}
	}
	failure := func(ids ...any) githubapi.Options {
		return githubapi.Options{"reasons": []any{"reported", "crashed", "timed_out"}, "automation_ids": ids, "allow_copilot_triggers": true}
	}
	const prQuery = "is:open author:@copilot"
	pr := githubapi.Options{"query": prQuery, "allow_copilot_triggers": true}
	want := map[string]githubapi.Triggers{
		"triage": {
			"issue_opened": issue("", true), "issue_labeled": issue("factory:triage", true),
			"issue_comment": reply("factory:triage-input"),
		},
		"spec": {
			"issue_labeled": issue("factory:needs-spec", true), "issue_comment": reply("factory:spec-input"),
		},
		"implement": {"issue_labeled": issue("factory:ready", false)},
		"review":    {"pull_request_opened": pr, "pull_request_synchronize": pr},
		"remediate": {"pull_request_labeled": {
			"query": prQuery, "labels": []any{"factory:autofix"}, "allow_copilot_triggers": true,
		}},
		"observer": {
			"interval":          {"cadence": []any{"daily"}, "hour_utc": 7, "minute_utc": 15},
			"automation_failed": failure("triage", "spec", "implement"),
		},
		"pr-observer": {"automation_failed": failure("review", "remediate")},
	}
	if len(want) != len(f.Automations) {
		t.Fatalf("unexpected automations: %v", f.Slugs())
	}
	for slug, triggers := range want {
		a := f.Automations[slug]
		if !a.Enabled || !a.ActorWrite || a.History || a.Model != "gpt-6.2-sol" || a.Effort != "high" {
			t.Errorf("%s: check actor, session and model settings", slug)
		}
		for _, opts := range triggers {
			opts["write_scope"] = "trigger"
		}
		if !reflect.DeepEqual(a.Triggers, triggers) {
			t.Errorf("%s: got %v, want %v", slug, a.Triggers, triggers)
		}
	}
	if !strings.Contains(f.Automations["observer"].Prompt, prQuery+" head:copilot/task-") {
		t.Error("use the branch qualifier for discovery, not event filtering")
	}
}

func TestReferencePermissions(t *testing.T) {
	f := loadReference(t)
	// Every tool is opt-in, including reads. Observers never write.
	tools := map[string][]string{}
	allow := func(slugs, names string) {
		for _, slug := range strings.Fields(slugs) {
			tools[slug] = append(tools[slug], strings.Fields(names)...)
		}
	}
	const active = "triage spec implement review remediate"
	allow(active+" observer pr-observer", "github/issue_read")
	allow(active+" observer", "github/issue_artifact_read")
	allow(active, "github/get_file_contents github/add_issue_comment github/update_issue_labels github/add_issue_reaction github/remove_issue_reaction")
	allow("triage spec remediate", "github/add_issue_comment_reaction github/remove_issue_comment_reaction")
	allow("triage spec implement", "github/issue_artifact_write")
	allow("triage spec review", "upload_attachment")
	allow("triage spec implement observer", "github/search_pull_requests")
	allow("triage review remediate observer", "github/search_issues")
	allow("implement review remediate observer pr-observer", "github/pull_request_read")
	allow("review remediate", "github/pull_request_artifact_read")
	allow("review", "github/pull_request_artifact_write")
	allow("remediate", "github/add_pull_request_review_comment_reaction github/remove_pull_request_review_comment_reaction")
	allow("implement remediate", "report_progress")
	allow("implement", "create_pull_request")
	for slug, a := range f.Automations {
		want := tools[slug]
		slices.Sort(want)
		if got := slices.Sorted(slices.Values(a.Tools)); !slices.Equal(got, want) {
			t.Errorf("%s tools: got %v, want %v", slug, got, want)
		}
		if strings.Contains(a.Prompt, "github-reactions") != slices.Contains(a.Tools, "github/add_issue_reaction") {
			t.Errorf("%s: reaction instructions disagree with permissions", slug)
		}
	}
}

// Only pin text that crosses a session or tool boundary. Wording within a
// session is free to change; a substring cannot prove a worker follows it.
func TestReferenceHandoffs(t *testing.T) {
	f := loadReference(t)
	shared := f.source.stages["review"].Procedure
	if f.runs["remediate"].Worker != "implement" || f.runs["remediate"].Stage != "remediate" || shared != f.source.stages["remediate"].Procedure {
		t.Fatal("Autofix must reuse the writer and share PR checks with Review")
	}
	require := func(slugs string, markers ...string) {
		t.Helper()
		for _, slug := range strings.Fields(slugs) {
			for _, m := range markers {
				if !strings.Contains(f.Automations[slug].Prompt, m) {
					t.Errorf("%s: missing handoff %q", slug, m)
				}
			}
		}
	}
	require("triage spec", "NEEDS INPUT", "factory:ready")
	require("triage", "factory:triage-input", "SPEC")
	require("spec", "factory:spec-input", "Snapshot:")
	require("triage implement", "Factory triage", "BOUNDED")
	require("spec implement", "Factory spec", "AWAITING APPROVAL", "ADR")
	require("implement observer", "Factory publication failed")
	require("implement review remediate observer", "Factory implementation")
	require("review remediate observer pr-observer", "Factory review", "Factory revision", "factory:autofix")
	require("implement review remediate observer", "copilot/task-")
	require("review remediate", "is:issue", "in:comments", "github/search_issues")
	require("review remediate", "factory:needs-human", "Request: factory:autofix",
		"CHANGES REQUESTED + PASS", "CHANGES REQUESTED + FAIL", "NO BLOCKERS + FAIL")
	require("review", "Head SHA", "Base SHA", "Review:", "Verification:", "INCOMPLETE")
	// The shared Autofix eligibility rule mentions the same verdicts and label.
	review := strings.TrimSuffix(f.Automations["review"].Prompt, shared)
	if !slices.ContainsFunc(strings.Split(review, "\n"), func(rule string) bool {
		return strings.Contains(rule, "factory:needs-human") &&
			strings.Contains(rule, "CHANGES REQUESTED") && strings.Contains(rule, "NO BLOCKERS + FAIL")
	}) {
		t.Error("review: after the last round, escalate both blockers and verification-only failures to factory:needs-human")
	}

	// A draft can start Review immediately. Check each writer's publication
	// order without counting references in the shared PR history checks.
	for slug, sequence := range map[string][]string{
		"implement": {"report_progress", "SHA", "create_pull_request", "Factory implementation", "factory:ready"},
		"remediate": {"report_progress", "SHA", "Factory revision", "factory:autofix"},
	} {
		rest := strings.TrimSuffix(f.Automations[slug].Prompt, shared)
		for _, step := range sequence {
			var found bool
			_, rest, found = strings.Cut(rest, step)
			if !found {
				t.Fatalf("%s: missing or out-of-order %q", slug, step)
			}
		}
	}
	for _, line := range []string{"Factory issue: #N", "Closes #N"} {
		if strings.Count(f.Automations["implement"].Prompt, "\n"+line+"\n") != 1 {
			t.Errorf("draft PR needs one %q line", line)
		}
	}
}

func TestReferenceAutofixRounds(t *testing.T) {
	dir := referenceCopy(t)
	const first = "`factory:autofix-1`"
	const both = first + ", `factory:autofix-2`"
	for _, want := range []string{both, first} {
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
