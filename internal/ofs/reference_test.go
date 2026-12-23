package ofs

import (
	"os"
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
	pr := func(label string, copilot bool) githubapi.Options {
		return githubapi.Options{"query": prQuery, "labels": []any{label}, "allow_copilot_triggers": copilot}
	}
	want := map[string]githubapi.Triggers{
		"triage": {
			"issue_opened": issue("", true), "issue_labeled": issue("factory:triage", true),
			"issue_comment": reply("factory:triage-input"),
		},
		"spec": {
			"issue_labeled": issue("factory:needs-spec", true), "issue_comment": reply("factory:spec-input"),
		},
		"implement": {
			"issue_labeled":        issue("factory:ready", false),
			"pull_request_labeled": pr("factory:revise", true),
		},
		"review": {
			"automation_completed": {"automation_ids": []any{"implement"}, "allow_copilot_triggers": true},
			"pull_request_labeled": pr("factory:review", false),
		},
		"observer": {
			"interval":          {"cadence": []any{"daily"}, "hour_utc": 7, "minute_utc": 15},
			"automation_failed": failure("triage", "spec", "implement"),
		},
		"pr-observer": {"automation_failed": failure("review")},
	}
	if len(want) != len(f.Automations) {
		t.Fatalf("unexpected automations: %v", f.Slugs())
	}
	for slug, triggers := range want {
		a := f.Automations[slug]
		enabled := slug != "observer" && slug != "pr-observer"
		if a.Enabled != enabled || !a.ActorWrite || a.History || a.Model != "gpt-6.2-sol" || a.Effort != "high" {
			t.Errorf("%s: check enabled, actor, session and model settings", slug)
		}
		for _, opts := range triggers {
			opts["write_scope"] = "trigger"
		}
		if !reflect.DeepEqual(a.Triggers, triggers) {
			t.Errorf("%s: got %v, want %v", slug, a.Triggers, triggers)
		}
	}
}

func TestStarterWithoutObservers(t *testing.T) {
	dir := referenceCopy(t)
	for _, slug := range []string{"observer", "pr-observer"} {
		if err := os.RemoveAll(filepath.Join(dir, "automations", slug)); err != nil {
			t.Fatal(err)
		}
	}
	f, err := Init(filepath.Join(t.TempDir(), "factory"), githubapi.Repo{Owner: "o", Name: "r"}, os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.Slugs(), []string{"implement", "review", "spec", "triage"}) || len(f.Warnings()) != 0 {
		t.Fatalf("core workflow depends on observers: %v %v", f.Slugs(), f.Warnings())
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
	const active = "triage spec implement review"
	allow(active+" observer pr-observer", "github/issue_read")
	allow(active+" observer", "github/issue_artifact_read")
	allow(active, "github/get_file_contents github/add_issue_comment github/update_issue_labels github/add_issue_reaction github/remove_issue_reaction")
	allow("triage spec implement", "github/add_issue_comment_reaction github/remove_issue_comment_reaction")
	allow("triage spec implement", "github/issue_artifact_write")
	allow("triage spec review", "upload_attachment")
	allow(active+" observer", "github/search_pull_requests")
	allow("triage review implement observer", "github/search_issues")
	allow("implement review observer pr-observer", "github/pull_request_read")
	allow("review implement", "github/pull_request_artifact_read")
	allow("review", "github/pull_request_artifact_write")
	allow("implement", "github/add_pull_request_review_comment_reaction github/remove_pull_request_review_comment_reaction")
	allow("implement", "report_progress create_pull_request")
	for slug, a := range f.Automations {
		want := tools[slug]
		slices.Sort(want)
		if got := slices.Sorted(slices.Values(a.Tools)); !slices.Equal(got, want) {
			t.Errorf("%s tools: got %v, want %v", slug, got, want)
		}
	}
}
