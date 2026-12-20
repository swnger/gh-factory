package evals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCaptureCandidates(t *testing.T) {
	fakeGitHub(t)
	t.Setenv("TEST_GH_HOST", "octo.ghe.com")
	git := gitCheckout(t)
	if err := os.Mkdir("custom", 0700); err != nil {
		t.Fatal(err)
	}
	for _, extra := range []string{"x-mission-control: {candidate_label: save for review}\n", ""} {
		if err := os.WriteFile("custom/factory.yaml", []byte("name: Demo\n"+extra), 0600); err != nil {
			t.Fatal(err)
		}
		git("add", "custom")
		git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "--no-gpg-sign", "-qm", "Factory")
	}
	dir := t.TempDir()
	const repo = "octo.ghe.com/a/b"
	db, err := open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	history := func() Library {
		t.Helper()
		l, err := load(db, repo)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	run := func(flags ...string) (string, error) {
		t.Helper()
		cmd := commands(append([]string{"capture", "-R", repo, "--data-dir", dir}, flags...)...)
		var out strings.Builder
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		err := cmd.Execute()
		return out.String(), err
	}
	sync := func(want string, flags ...string) Library {
		t.Helper()
		t.Setenv("TEST_TASK_LIST", filepath.Join(t.TempDir(), "once"))
		out, err := run(append([]string{"--candidates", "--factory-dir", "custom"}, flags...)...)
		if err != nil || !strings.Contains(out, want) {
			t.Fatalf("sync: %v, got %s, want %q", err, out, want)
		}
		return history()
	}
	if _, err := run("--pr", "8", "--task", "follow", "--logs"); err != nil {
		t.Fatal(err)
	}
	// Only the PR has the custom label. Its closing link brings in issue 7.
	l := sync("1 updated", "--ref", "HEAD~1")
	r := l.Sources[l.Current["7"]]
	if len(l.Current) != 1 || r.PR != 8 || len(r.Attempts) != 3 || r.Attempts[1].Log == "" || r.Attempts[2].Task != "follow" {
		t.Fatalf("lost or duplicated associated history: %+v", l)
	}
	t.Setenv("TEST_SYNC", "fail")
	t.Setenv("TEST_TASK_LIST", "")
	if _, err := run("--candidates", "--factory-dir", "custom", "--logs"); err == nil || !strings.Contains(err.Error(), "issues/9") || history().Version != l.Version {
		t.Fatalf("failed sync should not save the first candidate: %v", err)
	}
	t.Setenv("TEST_SYNC", "both")
	l = sync("2 candidates · 1 new · 1 updated")
	key := l.Current["7"]
	if len(l.Current) != 2 || l.Sources[l.Current["9"]].Attempts == nil || len(l.Sources[l.Current["9"]].Attempts) != 0 {
		t.Fatalf("expected one pair and one issue without sessions: %+v", l.Current)
	}
	if next := sync("2 unchanged"); next.Version != l.Version || next.Current["7"] != key {
		t.Fatal("unchanged candidates replaced recordings")
	}
	if _, err := l.freeze(Set{Name: "Frozen", Cases: []Case{{Source: key, Session: "attempt"}}}, ""); err != nil {
		t.Fatal(err)
	}
	if err := l.save(db); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_SYNC", "removed")
	l = sync("2 no longer labeled")
	r = l.Sources[l.Current["7"]]
	if len(r.Attempts) != 3 || len(r.Source.Labels) != 1 || len(r.Pull.Labels) != 1 || len(l.Sources[key].Source.Labels) != 2 || len(l.Sets) != 1 {
		t.Fatalf("removing labels changed the recording or its frozen snapshot: %+v", l)
	}
}

func TestCandidateLinksRequireUniqueLocalPair(t *testing.T) {
	issue, pr := linkedItem{Number: 7}, linkedItem{Number: 8}
	issue.Repository.NameWithOwner, pr.Repository.NameWithOwner = "a/b", "a/b"
	pr.Back.Nodes = []linkedItem{issue, {Number: 9}}
	issue.Links.Nodes = []linkedItem{pr}
	if issue.partner("a/b") != 0 {
		t.Fatal("paired a PR closing multiple issues")
	}
	issue.Links.Nodes[0].Back.Nodes = pr.Back.Nodes[:1]
	issue.Links.Nodes[0].Repository.NameWithOwner = "other/repo"
	if issue.partner("a/b") != 0 {
		t.Fatal("paired across repositories")
	}
}
