package evals

import (
	"os"
	"strings"
	"testing"

	"github.com/swnger/gh-factory/internal/githubapi"
	"github.com/swnger/gh-factory/internal/lockfile"
)

func TestLiveOlderPages(t *testing.T) {
	fakeGitHub(t)
	t.Setenv("TEST_LIVE", "pages")
	t.Setenv("TEST_SYNC", "removed")
	db, err := open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &liveStore{db: db, repo: githubapi.Repo{Owner: "a", Name: "b"}, ids: map[string]string{"triage": "alpha"}}
	for i, action := range []string{"refresh", "older", "refresh"} {
		result, err := s.update(t.Context(), liveRequest{Action: action})
		want := 101
		if i == 0 {
			want = 100
		}
		if err != nil || len(result.Feed.Rows) != want || result.Feed.More != (i == 0) {
			t.Fatalf("%s: %d rows, more=%v: %v", action, len(result.Feed.Rows), result.Feed.More, err)
		}
	}
	result, err := s.update(t.Context(), liveRequest{"inspect", "task:pending"})
	if err != nil || result.Feed.Rows["task:pending"].Source != "" {
		t.Fatal("a queued task should wait for sessions without recording an empty run", err)
	}
}

func completionTrigger(slug string) []map[string]any {
	return []map[string]any{{"event": "automation_completed", "filter": map[string]any{"automation_ids": []string{slug}}}}
}

// Match the task names returned by testdata/gh.go, independent of the examples.
func triageRevision() Revision {
	r := Revision{
		SHA: "abc1234", Directory: "triage", Name: "Repo Triage Factory",
		Files: map[string]string{"factory.yaml": "name: Repo Triage Factory"},
		Automations: []Automation{
			{Slug: "issue-triage", Name: "Issue Triage", Enabled: true, Triggers: []map[string]any{{"event": "issue_opened"}}},
			{Slug: "pr-followup", Name: "PR Follow-up", Enabled: true, Triggers: completionTrigger("issue-triage")},
		},
	}
	r.MissionControl.CandidateLabel = "eval: candidate"
	return r
}

func TestLiveTaskAttribution(t *testing.T) {
	fakeGitHub(t)
	gitCheckout(t)
	rev := triageRevision()
	if err := os.Mkdir(rev.Directory, 0700); err != nil {
		t.Fatal(err)
	}
	repo := githubapi.Repo{Owner: "a", Name: "b", Host: "octo.ghe.com"}
	t.Setenv("TEST_GH_HOST", repo.Hostname())
	db, err := open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := func() *liveStore { return newLiveStore(db, repo, []Revision{rev}) }
	s := store()
	update := func(action, id string) liveResult {
		t.Helper()
		got, err := s.update(t.Context(), liveRequest{action, id})
		if err != nil || got.Feed.Warning != "" {
			t.Fatalf("%s: %v %s", action, err, got.Feed.Warning)
		}
		return got
	}
	// Without a lock only a unique definition name can suggest a match.
	rows := update("refresh", "").Feed.Rows
	if rows["7"].Tasks[0].Attribution != "name" || !rows["task:manual"].Other {
		t.Fatal(rows)
	}
	lock := lockfile.New(repo.String())
	lock.Automations = map[string]string{"issue-triage": "alpha", "pr-followup": "beta"}
	if err = lock.Save("triage"); err != nil {
		t.Fatal(err)
	}
	s = store()
	if index, err := s.index(); err != nil || len(index.Feed.Rows) != 0 {
		t.Fatal("changed ID bindings reused prior matches")
	}
	rows = update("refresh", "").Feed.Rows
	row := rows["7"]
	if row.Title != "Check invoice totals" || row.PR != 8 || !row.IssueLabel || row.Source != "" || len(row.Tasks) != 1 || row.Tasks[0].Attribution != "id" {
		t.Fatalf("wrong membership: %+v", row)
	}
	if !rows["task:duplicate"].Other || !rows["task:verify"].Other || rows["task:follow"].Other || len(rows["9"].Tasks) != 0 {
		t.Fatal("same-name, unrelated PR or unnumbered task misattributed")
	}
	result := update("inspect", "7")
	key := result.Feed.Rows["7"].Source
	r := result.Sources[key]
	if len(r.Attempts) != 1 || r.Attempts[0].Log != "octo.ghe.com:attempt" || r.Attempts[0].Slug != "issue-triage" {
		t.Fatalf("wrong sessions: %+v", r.Attempts)
	}
	if _, err = s.update(t.Context(), liveRequest{"inspect", "task:injected"}); err == nil {
		t.Fatal("inspected a task outside discovery")
	}
	// Candidate removal must not break ordinary closing links or force another download.
	t.Setenv("TEST_SYNC", "removed")
	s = store()
	rows = update("refresh", "").Feed.Rows
	if rows["7"].IssueLabel || rows["7"].PR != 8 || rows["7"].Source != key || rows["7"].Dirty || rows["9"] != nil {
		t.Fatalf("unexpected refresh: %+v", rows["7"])
	}
	if !update("archive", "").Feed.Archived {
		t.Fatal("missing archived history")
	}
	t.Run("custom label on the PR only", func(t *testing.T) {
		t.Setenv("TEST_SYNC", "")
		custom := rev
		custom.MissionControl.CandidateLabel = "save for review"
		other := newLiveStore(db, repo, []Revision{custom, rev})
		result, err := other.update(t.Context(), liveRequest{Action: "refresh"})
		pair := result.Feed.Rows["7"]
		if err != nil || pair == nil || pair.PR != 8 || !pair.PRLabel || pair.IssueLabel || result.Feed.Rows["9"] != nil {
			t.Fatalf("wrong candidate for custom label: %+v, %v", pair, err)
		}
	})
	t.Setenv("TEST_LIVE", "limit")
	for range 2 {
		if _, err = s.update(t.Context(), liveRequest{"refresh", ""}); err == nil || !strings.Contains(err.Error(), "rate limit") {
			t.Fatalf("missing backoff: %v", err)
		}
		t.Setenv("TEST_LIVE", "")
	}
	if _, err = s.source(key); err != nil {
		t.Fatal("failed poll lost the cache", err)
	}
	if l, err := load(db, repo.String()); err != nil || l.Version != 0 || len(l.Sources) != 0 {
		t.Fatal("background reads wrote to saved history")
	}
	update("clear", "")
	if _, err = s.source(key); err == nil {
		t.Fatal("cache retained a private log")
	}
	lock.Repository = "a/b"
	if err = lock.Save("triage"); err != nil {
		t.Fatal(err)
	}
	if _, err = store().update(t.Context(), liveRequest{"refresh", ""}); err == nil || !strings.Contains(err.Error(), "repository mismatch") {
		t.Fatalf("wrong host lock accepted: %v", err)
	}
}
