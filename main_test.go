package main

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swnger/gh-factory/internal/githubapi"
	"github.com/swnger/gh-factory/internal/lockfile"
)

func TestDeleteRequiresConfirmation(t *testing.T) {
	cmd := command()
	cmd.SetArgs([]string{"delete", "hello", filepath.Join(t.TempDir(), "missing")})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "requires --yes") {
		t.Fatalf("delete must require confirmation before accessing the factory: %v", err)
	}
}

func TestFactoryWritesShareGuard(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "factory")
	if _, err := initFactory(dir, githubapi.Repo{Owner: "o", Name: "r"}); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockFactory(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := unlock(); err != nil {
			t.Error(err)
		}
	}()
	cmd := command()
	if err := runDelete(cmd, dir, "hello"); err == nil || !strings.Contains(err.Error(), "already in progress") {
		t.Fatalf("delete must not race another factory write: %v", err)
	}
	if err := runReconcile(cmd, dir, true, false); err == nil || !strings.Contains(err.Error(), "already in progress") {
		t.Fatalf("apply must not race another factory write: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".factory-applying")); err != nil {
		t.Fatalf("blocked writes must not remove the existing guard: %v", err)
	}
}

func cli(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var output strings.Builder
	c := command()
	c.SetArgs(args)
	c.SetOut(&output)
	c.SetErr(&output)
	err := c.Execute()
	return output.String(), err
}

func TestControlCommands(t *testing.T) {
	t.Chdir(t.TempDir())
	// A missing ref exercises UI startup without leaving a server running.
	_, err := cli(t, "control", "-R", "a/b", "--data-dir", "history", "--port", "0", "--ref", "missing")
	if err == nil || !strings.Contains(err.Error(), `cannot resolve local commit "missing"`) {
		t.Errorf("expected blueprint lookup, got %v", err)
	}
	out, err := cli(t, "evals", "--json", "-R", "a/b", "--data-dir", "history")
	if err != nil || strings.TrimSpace(out) != "{}" {
		t.Errorf("evals --json: got %q, %v", out, err)
	}
	for _, args := range [][]string{{"evals", "grade"}, {"evals", "grade", "set", "--outputs", "batch.json"}} {
		if _, err := cli(t, append(args, "-R", "a/b", "--data-dir", "history")...); err == nil || !strings.Contains(err.Error(), "either a SET-ID or --outputs") {
			t.Errorf("%v: expected one grading source, got %v", args, err)
		}
	}
}

func TestTargetHost(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GH_HOST", "fallback.ghe.com")
	t.Setenv("GH_REPO", "")
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", args, out)
		}
	}
	check := func(value, want string) {
		t.Helper()
		repo, err := target(value)
		if err != nil || repo.String() != want {
			t.Fatalf("target(%q) = %s, %v; want %s", value, repo, err, want)
		}
	}
	git("init", "-q")
	git("remote", "add", "upstream", "https://github.com/a/b.git")
	check("", "a/b")
	git("remote", "add", "work", "https://octo.ghe.com/a/b.git")
	if _, err := target(""); err == nil {
		t.Fatal("ambiguous hosts without origin")
	}
	git("remote", "add", "origin", "octo@octo.ghe.com:a/b.git")
	check("", "octo.ghe.com/a/b")
	git("remote", "set-url", "origin", "https://OCTO.ghe.com/a/b.git")
	check("", "octo.ghe.com/a/b")
	t.Setenv("GH_REPO", "a/b")
	check("", "fallback.ghe.com/a/b")
	t.Setenv("GH_REPO", "team-2.ghe.com/a/b")
	check("", "team-2.ghe.com/a/b")
	check("a/b", "fallback.ghe.com/a/b")
	check("GITHUB.COM/a/b", "a/b")
	t.Setenv("GH_HOST", "")
	check("a/b", "a/b")
	for _, bad := range []string{"ghe.com", "api.octo.ghe.com", "octo.ghe.com.test", "-bad.ghe.com", "bad-.ghe.com", "https://octo.ghe.com", "octo.ghe.com:443", "user@octo.ghe.com"} {
		t.Setenv("GH_HOST", bad)
		for _, value := range []string{"a/b", bad + "/a/b"} {
			if _, err := target(value); err == nil {
				t.Errorf("accepted %q with GH_HOST=%q", value, bad)
			}
		}
	}
}

func TestFactoryPinsTenant(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GH_HOST", "Octo.ghe.com")
	if _, err := cli(t, "init", "factory", "-R", "a/b"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GH_HOST", "github.com")
	if out, err := cli(t, "validate", "factory"); err != nil || !strings.Contains(out, "octo.ghe.com/a/b") {
		t.Fatalf("lost tenant: %s, %v", out, err)
	}
	if err := lockfile.New("a/b").Save("factory"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("PATH", t.TempDir())
	for _, args := range [][]string{{"validate", "--live", "factory"}, {"plan", "factory"}, {"apply", "factory"}, {"delete", "triage", "factory", "--yes"}} {
		if _, err := cli(t, args...); err == nil || !strings.Contains(err.Error(), "repository mismatch") {
			t.Errorf("%v must reject GitHub.com IDs before authentication: %v", args, err)
		}
	}
}

func TestEvalsDefaultDirectories(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", base)
	t.Setenv("GH_HOST", "octo.ghe.com")
	for selector, key := range map[string]string{"github.com/A/B": "a/b", "A/B": "octo.ghe.com/a/b"} {
		if _, err := cli(t, "evals", "-R", selector); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(base, "gh-factory", "evals", key, "history.sqlite")); err != nil {
			t.Fatal(err)
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestPublicRepositorySetup(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_TOKEN", "fixture")
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	requests := 0
	http.DefaultTransport = transport(func(req *http.Request) (*http.Response, error) {
		requests++
		if req.Method != "GET" || req.URL.String() != "https://api.github.com/repos/example/demo" {
			t.Fatalf("unexpected request: %s %s", req.Method, req.URL)
		}
		return &http.Response{StatusCode: 200, Request: req, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"visibility":"public"}`))}, nil
	})
	for _, args := range [][]string{{"init", "-R", "github.com/example/demo"}, {"validate"}, {"build", "--check"}} {
		if _, err := cli(t, args...); err != nil || requests != 0 {
			t.Fatalf("%v: %d requests, %v", args, requests, err)
		}
	}
	for _, args := range [][]string{{"validate", "--live"}, {"plan"}, {"apply"}} {
		requests = 0
		_, err := cli(t, args...)
		if requests != 1 || err == nil || !strings.Contains(err.Error(), "example/demo is public") || !strings.Contains(err.Error(), "private or internal") || !strings.Contains(err.Error(), "validate") {
			t.Errorf("%v: expected visibility warning after one read, got %d requests, %v", args, requests, err)
		}
	}
}

func TestOfflineInit(t *testing.T) {
	t.Setenv("GH_HOST", "")
	guide, err := os.ReadFile("examples/reference-factory/README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, remote, dir string
		args              []string
	}{
		{"explicit", "", "custom", []string{"custom", "-R", "acme/payments"}},
		{"origin", "git@github.com:acme/payments.git", ".copilot-factory", nil},
		{"https", "https://github.com/acme/payments.git", ".copilot-factory", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("GH_CONFIG_DIR", t.TempDir())
			t.Setenv("GH_TOKEN", "")
			t.Setenv("GITHUB_TOKEN", "")
			t.Setenv("GH_REPO", "")
			if test.remote != "" {
				for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", test.remote}} {
					if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
						t.Fatalf("%v %s", err, out)
					}
				}
			} else if _, err := cli(t, "init"); err == nil || !strings.Contains(err.Error(), "-R") {
				t.Fatalf("missing inference diagnostic: %v", err)
			}
			out, err := cli(t, append([]string{"init"}, test.args...)...)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"acme/payments", "shared", "7 enabled", "charges", "validate", "build"} {
				if !strings.Contains(out, want) {
					t.Fatalf("missing %s in %s", want, out)
				}
			}
			installed, err := os.ReadFile(filepath.Join(test.dir, "README.md"))
			if err != nil {
				t.Fatal(err)
			}
			if string(installed) != string(guide) {
				t.Fatal("installed guide differs from the reference factory")
			}
			for _, path := range []string{
				"foreman/SKILL.md", "github-issue-artifacts/SKILL.md", "github-issue-artifacts/LICENSE",
				"github-pr-artifacts/SKILL.md", "github-pr-artifacts/LICENSE", "github-reactions/SKILL.md", "technical-writing/SKILL.md",
				"technical-writing/reference/prd.md", "technical-writing/reference/rfc.md", "technical-writing/reference/adr.md",
			} {
				if _, err := os.Stat(filepath.Join(".github", "skills", filepath.FromSlash(path))); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := cli(t, "build", test.dir, "--check"); err != nil {
				t.Fatal("init must install current skills and prompts:", err)
			}
			for _, path := range []string{
				"examples",
				filepath.Join(test.dir, "automations", "hello"),
				filepath.Join(test.dir, "automations", "verify"),
				filepath.Join(test.dir, ".copilot-factory.lock.json"),
			} {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatal("unexpected output", path)
				}
			}
			if err := filepath.WalkDir(test.dir, func(path string, d os.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				data, err := os.ReadFile(path)
				for _, bad := range []string{"swnger", "gh-factory", "go test ./...", "go build .", "go vet ./..."} {
					if strings.Contains(string(data), bad) {
						t.Errorf("source assumption %s in %s", bad, path)
					}
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if out, err := cli(t, "validate", test.dir); err != nil || !strings.Contains(out, "Generated files — current") {
				t.Fatalf("validate after init: %q %v", out, err)
			}
			if _, err := cli(t, "build", test.dir, "--skills-dir", "preview"); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{filepath.Join("automations", "spec", "automation.md"), filepath.Join("stages", "triage.md"), filepath.Join("stages", "spec.md")} {
				path := filepath.Join(test.dir, name)
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(strings.ReplaceAll(string(data), "factory:needs-spec", "request-plan")), 0644); err != nil {
					t.Fatal(err)
				}
			}
			file := filepath.Join(test.dir, "automations", "spec", "automation.md")
			if _, err := cli(t, append([]string{"init"}, test.args...)...); err == nil {
				t.Fatal("second init succeeded")
			}
			if _, err := cli(t, "build", test.dir, "--skills-dir", "preview", "--check"); err == nil || !strings.Contains(err.Error(), "prompts") || strings.Contains(err.Error(), "preview") {
				t.Fatal("a trigger change should change prompts but not require regenerating Foreman:", err)
			}
			if out, err := cli(t, "validate", test.dir); err != nil || !strings.Contains(out, "Generated files — out of date") || !strings.Contains(out, "spec.md") {
				t.Fatalf("validate must report stale prompts without failing: %q %v", out, err)
			}
			if _, err := cli(t, "apply", test.dir); err == nil || !strings.Contains(err.Error(), "gh factory build") {
				t.Fatalf("apply must refuse stale prompts before it contacts GitHub: %v", err)
			}
			if _, err := cli(t, "build", test.dir, "--skills-dir", "preview"); err != nil {
				t.Fatal(err)
			}
			if data, err := os.ReadFile(filepath.Join(test.dir, "prompts", "spec.md")); err != nil || !strings.Contains(string(data), "request-plan") {
				t.Fatal("prompt lost the custom label", err)
			}
			if err := os.WriteFile(file, []byte("invalid"), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := cli(t, "build", test.dir, "--skills-dir", "invalid"); err == nil {
				t.Fatal("invalid source accepted")
			}
			if _, err := os.Stat("invalid"); !os.IsNotExist(err) {
				t.Fatal("invalid input wrote files")
			}
		})
	}
}

func TestInitProtectsRepositorySkills(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("repo/.git", 0755); err != nil {
		t.Fatal(err)
	}
	const root = "repo/.github/skills/"
	const dir = "repo/config/factory"
	const conflict = root + "github-issue-artifacts"
	if err := os.MkdirAll(conflict, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(conflict+"/SKILL.md", []byte("handwritten"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := cli(t, "init", dir, "-R", "a/b"); err == nil || !strings.Contains(err.Error(), "github-issue-artifacts") {
		t.Fatalf("expected a skill conflict, got %v", err)
	}
	for _, path := range []string{dir, root + "foreman", ".github"} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected output %s: %v", path, err)
		}
	}
	if err := os.Rename(conflict, root+"mine"); err != nil {
		t.Fatal(err)
	}
	if _, err := cli(t, "init", dir, "-R", "a/b"); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(root + "mine/SKILL.md"); err != nil || string(data) != "handwritten" {
		t.Fatalf("changed existing skill: %q, %v", data, err)
	}
	if _, err := cli(t, "build", dir, "--check"); err != nil {
		t.Fatal(err)
	}
}

func TestInitRejectsSymlink(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Symlink("missing", "link"); err != nil {
		t.Skip(err)
	}
	if _, err := cli(t, "init", "link", "-R", "o/r"); err == nil {
		t.Fatal("accepted symlink")
	}
	if dest, err := os.Readlink("link"); err != nil || dest != "missing" {
		t.Fatal("symlink changed")
	}
}

// Building hooks for a factory in another repository must write there,
// not into the repository where the command runs.
func TestHooksFollowTheFactoryRepository(t *testing.T) {
	root := t.TempDir()
	here, other := filepath.Join(root, "here"), filepath.Join(root, "other")
	for _, repo := range []string{here, other} {
		if err := os.MkdirAll(filepath.Join(repo, ".git"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	mine := filepath.Join(here, ".github", "hooks", "gh-factory.json")
	if err := os.MkdirAll(filepath.Dir(mine), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mine, []byte("mine"), 0644); err != nil {
		t.Fatal(err)
	}
	factory := filepath.Join(other, "factory")
	if _, err := initFactory(factory, githubapi.Repo{Owner: "o", Name: "r"}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(other, "guard"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "guard", "a.json"), []byte(`{"version": 1, "hooks": {"sessionStart": [{"bash": "true"}]}}`), 0644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(factory, "factory.yaml")
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, append(data, "hooks: [{format: copilot, path: guard, repository: {owner: o, name: r}}]\n"...), 0644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(here)
	if out, err := cli(t, "build", "../other/factory"); err != nil || !strings.Contains(out, filepath.Join(other, ".github", "hooks")) {
		t.Fatalf("build hooks: %q %v", out, err)
	}
	if data, _ := os.ReadFile(mine); string(data) != "mine" {
		t.Fatalf("changed the current repository's hooks: %q", data)
	}
	if _, err := os.Stat(filepath.Join(other, ".github", "hooks", "gh-factory.json")); err != nil {
		t.Fatal(err)
	}
}
