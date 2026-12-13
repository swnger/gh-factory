package ofs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestForemanSafetyAndDrift(t *testing.T) {
	dir := referenceCopy(t)
	put(t, dir, ".copilot-factory.lock.json", "private-lock-id")
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "preview")
	if err := f.GenerateForeman(out, true); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected missing files, got %v", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("check created output")
	}
	put(t, out, "notes.md", "user content")
	if err := f.GenerateForeman(out, false); err == nil || !strings.Contains(err.Error(), "no generated SKILL.md") {
		t.Fatalf("expected user directory protection, got %v", err)
	}
	if files, err := os.ReadDir(out); err != nil || len(files) != 1 {
		t.Fatal("partial output", files, err)
	}
	if err := os.Remove(filepath.Join(out, "notes.md")); err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateForeman(out, false); err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateForeman(out, true); err != nil {
		t.Fatal(err)
	}
	docs, err := f.documents()
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range docs {
		if strings.Contains(text, "private-lock-id") || strings.Contains(text, dir) {
			t.Fatal("unrelated data in", name)
		}
	}
	if !strings.HasPrefix(docs["SKILL.md"], "---\nname: foreman\ndescription: ") || !strings.Contains(docs["SKILL.md"], "\n---\n"+generated) {
		t.Fatal("frontmatter must precede ownership")
	}
	// The skill copies the definitions verbatim, so the Foreman reads what reviewers read.
	for _, name := range append([]string{"factory.yaml"}, func() (paths []string) {
		for _, slug := range f.Slugs() {
			paths = append(paths, automationPath(slug))
		}
		return
	}()...) {
		source, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		copied, err := os.ReadFile(filepath.Join(out, name))
		if err != nil || string(copied) != string(source) {
			t.Fatal("copy differs from source", name, err)
		}
	}
	put(t, out, "SKILL.md", docs["SKILL.md"]+"stale")
	put(t, out, "automations/retired/automation.md", "old")
	err = f.GenerateForeman(out, true)
	for _, want := range []string{"stale", "unexpected"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %s, got %v", want, err)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(out, "SKILL.md")); string(data) != docs["SKILL.md"]+"stale" {
		t.Fatal("check changed skill")
	}
	if err := f.GenerateForeman(out, false); err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateForeman(out, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "automations", "retired", "automation.md")); !os.IsNotExist(err) {
		t.Fatal("kept a copy of a deleted automation")
	}
}

func TestForemanSymlinks(t *testing.T) {
	f, err := Load(referenceCopy(t))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	dest := filepath.Join(root, "real")
	if err := os.Mkdir(dest, 0755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(dest, link); err != nil {
		t.Skip(err)
	}
	if err := f.GenerateForeman(filepath.Join(link, "nested"), false); err == nil {
		t.Fatal("followed symlink parent")
	}
	if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(dest, "SKILL.md")); err != nil {
		t.Skip(err)
	}
	if err := f.GenerateForeman(dest, false); err == nil {
		t.Fatal("followed output symlink")
	}
	if files, err := os.ReadDir(dest); err != nil || len(files) != 1 {
		t.Fatal("partial output")
	}
}

func TestForemanNeedsDescription(t *testing.T) {
	dir := referenceCopy(t)
	replace(t, dir, workerPath("foreman"), "description: Starts,", "x-note: Starts,")
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.documents(); err == nil || !strings.Contains(err.Error(), "description") {
		t.Fatalf("expected a missing description, got %v", err)
	}
	f, err = Load(filepath.Join("..", "..", "examples", "repo-triage"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.documents(); err != nil {
		t.Fatal(err)
	}
}

func TestPromptDrift(t *testing.T) {
	dir := referenceCopy(t)
	replace(t, dir, "stages/spec.md", "Choose the smallest design", "Choose the simplest design")
	put(t, dir, "prompts/retired.md", "old prompt")
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	err = f.GeneratePrompts(dir, true)
	for _, want := range []string{"stale " + filepath.Join(dir, "prompts", "spec.md"), "unexpected " + filepath.Join(dir, "prompts", "retired.md")} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("want %q, got %v", want, err)
		}
	}
	if err == nil || strings.Contains(err.Error(), "triage.md") {
		t.Fatalf("only the changed prompt is stale: %v", err)
	}
	if err := f.GeneratePrompts(dir, false); err != nil {
		t.Fatal(err)
	}
	if err := f.GeneratePrompts(dir, true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "prompts", "spec.md"))
	if err != nil || string(data) != f.Automations["spec"].Prompt || !strings.Contains(string(data), "Choose the simplest design") {
		t.Fatal("prompt file differs from the deployed prompt", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "prompts", "retired.md")); !os.IsNotExist(err) {
		t.Fatal("kept a prompt for a missing automation")
	}
}
