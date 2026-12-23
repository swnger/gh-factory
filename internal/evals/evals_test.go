package evals

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/swnger/gh-factory/internal/githubapi"
)

func fakeGitHub(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("go", "build", "-o", dir, "testdata/gh.go").CombinedOutput(); err != nil {
		t.Fatalf("build fixture: %v: %s", err, out)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TEST_GH_HOST", "github.com")
	t.Setenv("TEST_SYNC", "")
}

func (l Library) seed(r Run) {
	key := digest(r)
	l.Current[r.ID] = key
	l.Sources[key] = r
}

func TestReadSessionEvidence(t *testing.T) {
	fakeGitHub(t)
	repo := githubapi.Repo{Owner: "a", Name: "b"}
	r, err := record(t.Context(), repo, 7, 0, []string{"task"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Attempts) != 1 || r.Attempts[0].Prompt != "original trigger" || r.Attempts[0].Report == nil || r.Attempts[0].Report.ID != 22 {
		t.Fatalf("wrong issue evidence: %+v", r)
	}
	r, err = record(t.Context(), repo, 7, 8, []string{"verify", "task"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Attempts) != 2 || len(r.Commits) != 1 || r.Attempts[0].ID != "attempt" {
		t.Fatalf("wrong issue and PR history: %+v", r)
	}
	a := r.Attempts[1]
	if a.Task != "verify" || a.Automation != "Factory / Verification" || a.Report == nil || a.Report.ID != 23 {
		t.Fatalf("wrong PR verification report: %+v", a)
	}
	if _, err := record(t.Context(), repo, 8, 0, nil); err == nil || !strings.Contains(err.Error(), "expected issue") {
		t.Fatalf("PR supplied as the issue: %v", err)
	}
	r, err = record(t.Context(), repo, 0, 8, []string{"verify"})
	if err != nil || r.ID != "pr:8" || r.Source.URL != r.Pull.URL || len(r.Attempts) != 1 || r.Attempts[0].Report == nil {
		t.Fatalf("PR without issue: %+v, %v", r, err)
	}
	r, err = record(t.Context(), repo, 0, 0, []string{"follow"})
	if err != nil || r.ID != "task:follow" || len(r.Attempts) != 1 || r.Attempts[0].Automation != "PR Follow-up" || r.Source.Created != r.Attempts[0].Start {
		t.Fatalf("standalone task: %+v, %v", r, err)
	}
	r, err = record(t.Context(), repo, 7, 0, []string{"task", "follow"})
	if err != nil || len(r.Attempts) != 2 || r.Attempts[1].State != "completed" || r.Attempts[1].Report != nil {
		t.Fatalf("explicit follow-up: %+v, %v", r, err)
	}
	if _, err := record(t.Context(), repo, 7, 0, []string{"verify"}); err == nil {
		t.Fatal("included a task from an unrelated PR")
	}

	t.Run("same issue and session IDs in a shared database", func(t *testing.T) {
		history := t.TempDir()
		t.Setenv("GH_HOST", "other.ghe.com")
		db, err := open(history)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		for _, host := range []string{"github.com", "octo.ghe.com"} {
			t.Setenv("TEST_GH_HOST", host)
			selected, err := githubapi.ParseRepo(host + "/a/b")
			if err != nil {
				t.Fatal(err)
			}
			run, err := record(t.Context(), selected, 7, 8, []string{"task", "verify"})
			if err != nil {
				t.Fatal(err)
			}
			l, err := load(db, selected.String())
			if err != nil {
				t.Fatal(err)
			}
			l.seed(run)
			if err := l.save(db); err != nil {
				t.Fatal(err)
			}
		}
		for key, host := range map[string]string{"a/b": "github.com", "octo.ghe.com/a/b": "octo.ghe.com"} {
			selected, err := githubapi.ParseRepo(host + "/a/b")
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("GET", "http://127.0.0.1:7000/api", nil)
			req.Header.Set("X-Factory", "local")
			w := httptest.NewRecorder()
			handler(db, selected, history, "", req.Host, nil).ServeHTTP(w, req)
			var view struct {
				Library
				QualifiedRepo string
			}
			if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil {
				t.Fatal(err)
			}
			run := view.Sources[view.Current["7"]]
			if view.Repo != key || view.QualifiedRepo != host+"/a/b" || len(view.Sources) != 1 || run.Repo != key || len(run.Attempts) != 2 || len(run.Warnings) != 0 {
				t.Fatalf("wrong history for %s: %+v", key, view)
			}
			if len(run.Source.Labels) != 2 || run.Source.Labels[1].Name != "eval: candidate" || len(run.Pull.Labels) != 1 || run.Pull.Labels[0].Name != "save for review" {
				t.Fatalf("lost issue or PR labels: %+v, %+v", run.Source.Labels, run.Pull.Labels)
			}
			pr := run.Attempts[1]
			if pr.Log != host+":pr-attempt" || pr.Report == nil || pr.Report.URL != "https://"+host+"/a/b/pull/8#issuecomment-23" {
				t.Fatalf("wrong report or log for %s: %+v", key, pr)
			}
		}
	})
}

func TestMatchReplySession(t *testing.T) {
	r := Run{Issue: 21}
	reply := task{Name: `Running automation "Factory / Specification" for new comment on issue #21`}
	if r.match(reply) != "Factory / Specification" {
		t.Fatal("missing spec revision from the writer's reply")
	}
	r.Issue = 2
	if r.match(reply) != "" {
		t.Fatal("matched a different issue")
	}
}

func TestReportAttribution(t *testing.T) {
	now := time.Now()
	pr := Document{URL: "https://github.com/a/b/pull/8"}
	c := Document{ID: 1, URL: pr.URL + "#issuecomment-1", Created: now, Updated: now, Body: "This looks like a docs issue."}
	c.User.Login = "Copilot"
	a := Attempt{Automation: "Classify", Trigger: `Running automation "Classify" for new pull request #8`, Start: now.Add(-time.Minute), End: now.Add(time.Minute)}
	r := Run{Pull: pr, Comments: []Document{c}, Attempts: []Attempt{a, a}}
	r.Attempts[1].Automation = "Someone else"
	r.linkReports()
	if r.Attempts[0].Report != nil || r.Attempts[1].Report != nil {
		t.Fatal("assigned ambiguous report")
	}
	r.Attempts[1].End = time.Time{}
	r.linkReports()
	if r.Attempts[0].Report != nil || r.Attempts[1].Report != nil {
		t.Fatal("assigned a comment during an overlapping ongoing session")
	}
	r.Attempts = r.Attempts[:1]
	other := c
	other.ID, other.URL, other.Body = 2, pr.URL+"#issuecomment-2", "## Classify"
	r.Comments = append(r.Comments, other)
	r.linkReports()
	if r.Attempts[0].Report != nil {
		t.Fatal("preferred a heading over ambiguous evidence")
	}
	r.Comments = r.Comments[:1]
	r.Comments[0].User.Login = "maintainer"
	r.linkReports()
	if r.Attempts[0].Report != nil {
		t.Fatal("assigned a comment from a personal account")
	}
	r.Comments[0] = c
	r.Comments[0].Updated = now.Add(time.Second)
	r.linkReports()
	if r.Attempts[0].Report != nil {
		t.Fatal("assigned edited report")
	}
	r.Comments[0] = c
	r.Comments[0].URL = "https://github.com/a/b/issues/7#issuecomment-1"
	r.linkReports()
	if r.Attempts[0].Report != nil {
		t.Fatal("assigned issue comment to a PR session")
	}
	r.Comments[0] = c
	r.linkReports()
	if r.Attempts[0].Report == nil {
		t.Fatal("missing PR report")
	}
}

func TestFrozenLibrary(t *testing.T) {
	dir := t.TempDir()
	db, err := open(dir)
	if err != nil {
		t.Fatal(err)
	}
	l, err := load(db, "a/b")
	if err != nil {
		t.Fatal(err)
	}
	r := Run{ID: "7", Attempts: []Attempt{{ID: "one", Report: &Document{Body: "old"}}, {ID: "two", Report: &Document{Body: "second"}}}}
	l.seed(r)
	source := l.Current["7"]
	study, err := l.organize(Study{Name: "scope"})
	if err != nil {
		t.Fatal(err)
	}
	stage := Case{Source: source, Session: "one", Checks: []string{"old"}}
	full := Case{Source: source, Checks: []string{"second"}}
	for _, invalid := range [][]Case{{stage, full}, {stage, stage}, {{Source: source, Session: "missing"}}, {{Source: "missing"}}} {
		if _, err := l.freeze(Set{Name: "bad", Cases: invalid}, ""); err == nil {
			t.Fatal("invalid selection accepted")
		}
	}
	id, err := l.freeze(Set{Name: "pair", Cases: []Case{stage}}, study)
	if err != nil {
		t.Fatal(err)
	}
	child, err := l.freeze(Set{Name: "full", Parent: id, Cases: []Case{full}}, study)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.save(db); err != nil {
		t.Fatal(err)
	}
	if err := l.save(db); !errors.Is(err, stale) {
		t.Fatalf("stale write: %v", err)
	}
	l, err = load(db, "a/b")
	if err != nil {
		t.Fatal(err)
	}
	l.seed(Run{ID: "7", Attempts: []Attempt{{ID: "one", Report: &Document{Body: "new"}}}})
	if err := l.save(db); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	l, err = load(db, "a/b")
	if err != nil {
		t.Fatal(err)
	}
	if l.Current["7"] == source || l.Sets[child].Parent != id || len(l.Studies[study].Sets) != 2 || l.recording(l.Sets[id].Cases[0]).Report != "old" || l.recording(l.Sets[child].Cases[0]).Report != "old\n\nsecond" {
		t.Fatal("refresh or restart changed frozen inputs or links")
	}
	other, err := load(db, "a/c")
	if err != nil || len(other.Sets) != 0 {
		t.Fatal("repository isolation failed")
	}
}

func TestSaveWaitsForAnotherWriter(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "history #1 100%")
	first, err := open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	l, err := load(second, "a/b")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := first.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE library SET version=version`); err != nil {
		t.Fatal(err)
	}
	saved := make(chan error, 1)
	go func() { saved <- l.save(second) }()
	select {
	case err := <-saved:
		t.Fatalf("save returned while another writer held the lock: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	if err := l.save(first); !errors.Is(err, stale) {
		t.Fatalf("earlier version overwrote concurrent save: %v", err)
	}
}

func TestBrowserBoundary(t *testing.T) {
	db, err := open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	h := handler(db, githubapi.Repo{Owner: "a", Name: "b"}, "history", "", "127.0.0.1:7000", nil)
	for _, tc := range []struct {
		host, origin, header string
		code                 int
	}{
		{"other.test", "", "local", 403}, {"127.0.0.1:7000", "https://other.test", "local", 403}, {"127.0.0.1:7000", "", "", 403}, {"127.0.0.1:7000", "http://127.0.0.1:7000", "local", 200}, {"127.0.0.1:7000", "", "local", 409},
	} {
		req := httptest.NewRequest("POST", "http://"+tc.host+"/api", strings.NewReader(`{"Action":"study","Study":{"Name":"study"}}`))
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("X-Factory", tc.header)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Fatalf("%+v: got %d", tc, w.Code)
		}
	}
}

func requireVally(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("vally"); err != nil {
		if os.Getenv("GITHUB_ACTIONS") == "true" {
			t.Fatal(err)
		}
		t.Skip("install @microsoft/vally-cli for offline grading tests")
	}
}

func TestVallyRecording(t *testing.T) {
	requireVally(t)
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
	l.seed(Run{ID: "7", Attempts: []Attempt{{ID: "good", Report: &Document{Body: "Review: clean"}}, {ID: "bad", Report: &Document{Body: "Review: blocked"}}, {ID: "gap"}}})
	set := Set{Name: "text"}
	for _, id := range []string{"good", "bad", "gap"} {
		set.Cases = append(set.Cases, Case{Source: l.Current["7"], Session: id, Checks: []string{"Review: clean", "!blocked"}})
	}
	sid, err := l.freeze(set, "")
	if err != nil {
		t.Fatal(err)
	}
	id, err := l.grade(t.Context(), Batch{Set: sid}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.save(db); err != nil {
		t.Fatal(err)
	}
	l, err = load(db, "a/b")
	if err != nil {
		t.Fatal(err)
	}
	trials := l.Experiments[id].Trials
	if len(trials) != 3 || trials[0].Passed == nil || !*trials[0].Passed || trials[1].Passed == nil || *trials[1].Passed || trials[2].Passed != nil || trials[2].Error == "" || !json.Valid(trials[1].Result) {
		t.Fatalf("unexpected Vally outcomes: %+v", trials)
	}
}

func gitCheckout(t *testing.T) func(...string) string {
	t.Helper()
	t.Chdir(t.TempDir())
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	return git
}

func TestRevision(t *testing.T) {
	git := gitCheckout(t)
	if err := os.MkdirAll(".copilot-factory/automations/review", 0700); err != nil {
		t.Fatal(err)
	}
	const path = ".copilot-factory/factory.yaml"
	const factory = "name: Example\nblueprint:\n  start: {to: review}\n  stages:\n    review: {worker: reviewer}\n"
	const automation = "---\ndisplayName: Factory / Review\nstage: review\ntriggers:\n  - event: pull_request_opened\n---\nReview the PR.\n"
	if err := os.WriteFile(path, []byte(factory), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(".copilot-factory/automations/review/automation.md", []byte(automation), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", ".copilot-factory")
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "--no-gpg-sign", "-qm", "Blueprint")
	sha := git("rev-parse", "HEAD")
	if err := os.WriteFile(path, []byte("uncommitted"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := revision(t.Context(), "HEAD", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(r.Summary, " · Blueprint") {
		t.Fatalf("missing revision subject: %q", r.Summary)
	}
	t.Run("from subdirectory", func(t *testing.T) {
		t.Chdir(".copilot-factory/automations")
		fromSubdir, err := revision(t.Context(), sha, "")
		if err != nil || fromSubdir.Files["factory.yaml"] != factory {
			t.Fatalf("could not load committed factory from a subdirectory: %v", err)
		}
	})
	t.Run("folder argument", func(t *testing.T) {
		root := git("rev-parse", "--show-toplevel")
		t.Chdir(".copilot-factory/automations")
		for arg, want := range map[string]string{"..": legacyDir, "review": legacyDir + "/automations/review", filepath.Join(root, "gone"): "gone"} {
			if got, err := fromRoot(t.Context(), []string{arg}); err != nil || got != want {
				t.Errorf("fromRoot(%q) = %q, %v; want %q", arg, got, err, want)
			}
		}
	})
	if r.SHA != sha || r.Name != "Example" || r.Blueprint.Start["to"] != "review" || r.Blueprint.Stages["review"]["worker"] != "reviewer" || r.Files["factory.yaml"] != factory || len(r.Automations) != 1 {
		t.Fatalf("wrong committed blueprint: %+v", r)
	}
	a := r.Automations[0]
	if a.Name != "Factory / Review" || a.Stage != "review" || len(a.Triggers) != 1 || a.Triggers[0]["event"] != "pull_request_opened" {
		t.Fatalf("wrong automation: %+v", a)
	}
	t.Run("import", func(t *testing.T) {
		t.Setenv("GH_HOST", "")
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
		l.seed(Run{ID: "7", Attempts: []Attempt{{ID: "missing-report"}}})
		set, err := l.freeze(Set{Name: "verdict", Cases: []Case{{Source: l.Current["7"], Session: "missing-report", Checks: []string{"clean"}}}}, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := l.save(db); err != nil {
			t.Fatal(err)
		}
		hash := l.Sets[set].Cases[0].Hash
		trial := fmt.Sprintf(`{"Case":%q,"Repeat":1,"Report":"blocked","Tokens":19,"Trace":{"steps":2}}`, hash)
		importFile := func(outputs string) error {
			body := fmt.Sprintf(`{"Name":"candidate","Set":%q,"Revision":"HEAD","Model":"m","Harness":"v1","Events":"e","Repeats":1,"Outputs":[%s]}`, set, outputs)
			if err := os.WriteFile("batch.json", []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := commands("evals", "grade", "--outputs", "batch.json", "-R", "a/b", "--data-dir", dir)
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)
			return cmd.Execute()
		}
		if err := importFile(`{"Passed":true}`); err == nil || !strings.Contains(err.Error(), "unknown field") {
			t.Fatalf("supplied verdict: %v", err)
		}
		if err := importFile(trial + "," + trial); err == nil || !strings.Contains(err.Error(), "duplicate") {
			t.Fatalf("duplicate trial: %v", err)
		}
		requireVally(t)
		if err := importFile(trial); err != nil {
			t.Fatal(err)
		}
		l, err = load(db, "a/b")
		if err != nil || len(l.Experiments) != 1 {
			t.Fatalf("expected one persisted experiment, got %d: %v", len(l.Experiments), err)
		}
		for _, e := range l.Experiments {
			if e.Revision != sha || e.FactoryDir != legacyDir || e.Set != set || len(e.Trials) != 1 {
				t.Fatalf("wrong imported experiment: %+v", e)
			}
			o := e.Trials[0]
			if o.Case != hash || o.Passed == nil || *o.Passed || o.Tokens == nil || *o.Tokens != 19 || string(o.Trace) != `{"steps":2}` {
				t.Fatalf("wrong imported grade: %+v", o)
			}
		}
	})
	t.Run("standalone automation in a different directory", func(t *testing.T) {
		for file, body := range map[string]string{
			"custom/factory.yaml":                     "name: Scheduled\nworkerDefaults: {x-copilot: {tools: [create_pull_request]}}\n",
			"custom/workers/planner/worker.md":        "---\nworkerRole: foreman\nx-copilot: {tools: [report_progress]}\n---\n",
			"custom/automations/daily/automation.md":  "---\nenabled: false\ntriggers: [{event: cron_fired}]\n---\n",
			"custom/automations/manual/automation.md": "---\ntriggers: [{event: manual}]\nx-copilot: {tools: []}\n---\n",
		} {
			if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
		}
		git("add", "custom")
		git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "--no-gpg-sign", "-qm", "Add schedule")
		got, err := revision(t.Context(), "HEAD", "custom")
		if err != nil || got.Name != "Scheduled" || len(got.Automations) != 2 || got.Automations[0].Name != "daily" || got.Automations[0].Enabled {
			t.Fatalf("wrong standalone automation: %+v, %v", got, err)
		}
		if got.Automations[0].Publishes != "pull_request_synchronize" || got.Automations[1].Publishes != "" {
			t.Fatalf("worker override or explicit tool clear ignored: %+v", got.Automations)
		}
		if _, err := revision(t.Context(), sha, "custom"); err == nil {
			t.Fatal("silently switched to another factory")
		}
	})
	t.Run("root factory with a nested scope", func(t *testing.T) {
		const nested = `name: Dispatch
blueprint:
  start: {to: warehouse}
  stages:
    warehouse:
      start: {to: pack}
      stages:
        pack:
          prompt: {file: packing.md}
          gates: {weigh: {prompt: 'Weight?'}, approve: {prompt: 'Ready?'}}
          to: end
      to: deliver
    deliver: {to: end}
`
		for file, body := range map[string]string{"factory.yaml": nested, "packing.md": "Check the weight."} {
			if err := os.WriteFile(file, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
		}
		git("add", "factory.yaml", "packing.md")
		git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "--no-gpg-sign", "-qm", "Dispatch")
		got, err := revision(t.Context(), "HEAD", ".")
		b := got.Blueprint
		if err != nil || got.Files["packing.md"] != "Check the weight." || strings.Join(b.Order, ",") != "warehouse,pack,deliver" || b.Parent["pack"] != "warehouse" || strings.Join(b.GateOrder["pack"], ",") != "weigh,approve" {
			t.Fatalf("wrong scope: %+v, %v", got, err)
		}
		git("rm", "factory.yaml", "packing.md")
	})
	t.Run("factory moves", func(t *testing.T) {
		git("restore", path)
		if err := errors.Join(os.Mkdir(".github", 0700), os.Mkdir("examples", 0700)); err != nil {
			t.Fatal(err)
		}
		from := ".copilot-factory"
		for _, to := range []string{".github/factory", "examples/reference-factory", "examples/starter-factory"} {
			git("mv", from, to)
			git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "--no-gpg-sign", "-qm", "Move factory")
			for ref, dir := range map[string]string{"HEAD": to, "HEAD~1": from} {
				got, err := revision(t.Context(), ref, "")
				if err != nil || got.Directory != dir || got.Files["factory.yaml"] != factory || got.Files["automations/review/automation.md"] != automation {
					t.Fatalf("could not read factory-relative files at %s: %q, %v", ref, got.Directory, err)
				}
			}
			from = to
		}
	})
}

// commands runs the Mission Control commands under a stand-in root, as gh factory does.
func commands(args ...string) *cobra.Command {
	root := &cobra.Command{Use: "factory"}
	root.AddCommand(Commands(githubapi.ParseRepo)...)
	root.SetArgs(args)
	return root
}
