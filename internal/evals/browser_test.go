package evals

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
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
	// Issue 19 recovers through an autofix; issue 18 never leaves a report.
	const sha = "abc1234567890123456789012345678901234567"
	l.capture(Run{ID: "19", Issue: 19, PR: 20,
		Source:  Document{Title: "Format elapsed time", Created: start, Labels: []Label{{Name: "eval:candidate"}}},
		Pull:    Document{Labels: []Label{{Name: "Eval: Candidate"}}},
		Commits: []json.RawMessage{json.RawMessage(`{"sha":"` + sha + `"}`)}, Attempts: []Attempt{
			session("r1", "Factory / Review", "for new pull request #20", 1, "Head SHA: `"+sha+"`\nReview: CHANGES REQUESTED"),
			session("f1", "Factory / Autofix", "for pull request #20", 4, "Fixed the scope"),
			session("r2", "Factory / Review", "for updated pull request #20", 7, "Review: NO BLOCKERS"),
		}})
	l.capture(Run{ID: "18", Issue: 18, Source: Document{Title: "Build a calculator", Created: start}, Attempts: []Attempt{
		session("i1", "Factory / Implementation", "for issue #18", 1, ""),
		session("i2", "Factory / Implementation", "for issue #18", 4, ""),
	}})
	l.capture(Run{ID: "17", Issue: 17, Source: Document{Title: "Update the getting started guide", Created: start, Labels: []Label{{Name: "save for review"}}}, Attempts: []Attempt{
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
	git := gitCheckout(t)
	var revs []Revision
	for _, example := range []string{"reference-factory", "repo-triage"} {
		if err := os.CopyFS(example, os.DirFS(filepath.Join(here, "../../examples", example))); err != nil {
			t.Fatal(err)
		}
		if example == "repo-triage" {
			path := filepath.Join(example, "factory.yaml")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, append(data, "\nx-mission-control:\n  candidate_label: save for review\n"...), 0600); err != nil {
				t.Fatal(err)
			}
		}
		git("add", example)
		git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "--no-gpg-sign", "-qm", example)
		rev, err := revision(t.Context(), "HEAD", example)
		if err != nil {
			t.Fatal(err)
		}
		revs = append(revs, rev)
	}
	if err := os.WriteFile("reference-factory/.copilot-factory.lock.json", []byte(`{"version":1,"repository":"a/b","automations":{"issue-triage":"alpha","verify":"gamma"}}`), 0600); err != nil {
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
