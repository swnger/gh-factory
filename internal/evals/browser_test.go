package evals

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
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
	l.capture(Run{ID: "19", Issue: 19, PR: 20, Source: Document{Title: "Format elapsed time", Created: start}, Attempts: []Attempt{
		session("r1", "Factory / Review", "for new pull request #20", 1, "Review: CHANGES REQUESTED"),
		session("f1", "Factory / Autofix", "for pull request #20", 4, "Fixed the scope"),
		session("r2", "Factory / Review", "for updated pull request #20", 7, "Review: NO BLOCKERS"),
	}})
	l.capture(Run{ID: "18", Issue: 18, Source: Document{Title: "Build a calculator", Created: start}, Attempts: []Attempt{
		session("i1", "Factory / Implementation", "for issue #18", 1, ""),
		session("i2", "Factory / Implementation", "for issue #18", 4, ""),
	}})
	if err := l.save(db); err != nil {
		t.Fatal(err)
	}
	var rev Revision
	rev.SHA, rev.Name, rev.Summary = "1234567890abcdef1234567890abcdef12345678", "Example", "fixture"
	rev.Files = map[string]string{}
	rev.Blueprint.Start = map[string]any{"to": "implement"}
	rev.Blueprint.Stages = map[string]map[string]any{"implement": {"worker": "implementer"}, "review": {"worker": "reviewer"}, "remediate": {"worker": "fixer"}}
	rev.Automations = []Automation{{Name: "Factory / Implementation", Stage: "implement"}, {Name: "Factory / Review", Stage: "review"}, {Name: "Factory / Autofix", Stage: "remediate"}}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	srv := http.Server{Handler: handler(db, githubapi.Repo{Owner: "a", Name: "b"}, dir, addr, []Revision{rev})}
	go srv.Serve(ln)
	defer srv.Close()
	cmd := exec.Command("node", "--test", "testdata/browser/ui.test.cjs")
	cmd.Env = append(os.Environ(), fmt.Sprintf("EVALS_URL=http://%s/", addr))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("browser suite: %v\n%s", err, out)
	}
}
