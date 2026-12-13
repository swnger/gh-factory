package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swnger/gh-factory/internal/githubapi"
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

func TestEvalsDefaultsToUI(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"evals"}, {"eval", "ui"}} {
		// A missing ref exercises UI startup without leaving a server running.
		_, err := cli(t, append(args, "-R", "a/b", "--data-dir", "history", "--port", "0", "--ref", "missing")...)
		if err == nil || !strings.Contains(err.Error(), `cannot resolve local commit "missing"`) {
			t.Errorf("%v: expected blueprint lookup, got %v", args, err)
		}
	}
	for _, name := range []string{"evals", "eval"} {
		out, err := cli(t, name, "sets", "-R", "a/b", "--data-dir", "history")
		if err != nil || strings.TrimSpace(out) != "{}" {
			t.Errorf("%s sets: got %q, %v", name, out, err)
		}
	}
}

func TestInvalidCaptureLeavesNoHistory(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, flags := range [][]string{nil, {"--issue", "0"}, {"--issue", "7", "--pr", "7"}, {"--issue", "7", "--pr", "-1"}, {"--issue", "7", "--pr", "0"}} {
		dir := filepath.Join(t.TempDir(), "history")
		args := []string{"evals", "capture", "-R", "a/b", "--data-dir", dir}
		if _, err := cli(t, append(args, flags...)...); err == nil || !strings.Contains(err.Error(), "--issue") {
			t.Errorf("%v: expected number validation, got %v", flags, err)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("%v: unexpected history directory: %v", flags, err)
		}
	}
}

func TestOfflineInit(t *testing.T) {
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
			for _, want := range []string{"acme/payments", "shared", "7 enabled", "charges", "validate", "generate skills"} {
				if !strings.Contains(out, want) {
					t.Fatalf("missing %s in %s", want, out)
				}
			}
			for _, path := range []string{".github", filepath.Join(test.dir, "automations", "hello"), filepath.Join(test.dir, ".copilot-factory.lock.json")} {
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
			if _, err := cli(t, "validate", test.dir); err != nil {
				t.Fatal(err)
			}
			if _, err := cli(t, "generate", "prompts", test.dir, "--check"); err != nil {
				t.Fatal("init must write current prompts:", err)
			}
			if _, err := cli(t, "generate", "skills", test.dir, "--output-dir", "preview"); err != nil {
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
			if _, err := cli(t, "generate", "skills", test.dir, "--output-dir", "preview", "--check"); err != nil {
				t.Fatal("a trigger change should not require regenerating Foreman:", err)
			}
			if _, err := cli(t, "apply", test.dir); err == nil || !strings.Contains(err.Error(), "generate prompts") {
				t.Fatalf("apply must refuse stale prompts before it contacts GitHub: %v", err)
			}
			if _, err := cli(t, "generate", "prompts", test.dir); err != nil {
				t.Fatal(err)
			}
			if data, err := os.ReadFile(filepath.Join(test.dir, "prompts", "spec.md")); err != nil || !strings.Contains(string(data), "request-plan") {
				t.Fatal("prompt lost the custom label", err)
			}
			if err := os.WriteFile(file, []byte("invalid"), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := cli(t, "generate", "skills", test.dir, "--output-dir", "invalid"); err == nil {
				t.Fatal("invalid source accepted")
			}
			if _, err := os.Stat("invalid"); !os.IsNotExist(err) {
				t.Fatal("invalid input wrote files")
			}
		})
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
