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
	put(t, out, "routing.md", "user content")
	if err := f.GenerateForeman(out, false); err == nil || !strings.Contains(err.Error(), "unmarked") {
		t.Fatalf("expected user file protection, got %v", err)
	}
	files, err := os.ReadDir(out)
	if err != nil || len(files) != 1 {
		t.Fatal("partial output", files, err)
	}
	if err := os.Rename(filepath.Join(out, "routing.md"), filepath.Join(out, "notes.md")); err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateForeman(out, false); err != nil {
		t.Fatal(err)
	}
	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := again.GenerateForeman(out, true); err != nil {
		t.Fatal(err)
	}
	docs, err := f.documents()
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range docs {
		if strings.Contains(text, "private-lock-id") || strings.Contains(text, dir) || strings.Contains(text, "Add a regression test.") {
			t.Fatal("unrelated data in", name)
		}
	}
	if !strings.HasPrefix(docs["SKILL.md"], frontmatter+generated) {
		t.Fatal("frontmatter must precede ownership")
	}
	for slug, a := range f.Automations {
		for _, term := range append([]string{slug, a.Name}, a.Tools...) {
			if !strings.Contains(docs["factory-capabilities.md"], term) {
				t.Fatal("missing", term)
			}
		}
	}
	put(t, out, "SKILL.md", docs["SKILL.md"]+"stale")
	if err := again.GenerateForeman(out, true); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("expected drift, got %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(out, "SKILL.md")); string(data) != docs["SKILL.md"]+"stale" {
		t.Fatal("check changed skill")
	}
	if err := again.GenerateForeman(out, false); err != nil {
		t.Fatal(err)
	}
	if err := again.GenerateForeman(out, true); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(out, "notes.md")); string(data) != "user content" {
		t.Fatal("changed unrelated file")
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
	if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(dest, "routing.md")); err != nil {
		t.Skip(err)
	}
	if err := f.GenerateForeman(dest, false); err == nil {
		t.Fatal("followed output symlink")
	}
	files, err := os.ReadDir(dest)
	if err != nil || len(files) != 1 {
		t.Fatal("partial output")
	}
}

func TestForemanOrderAndActors(t *testing.T) {
	f, err := Load(filepath.Join("..", "..", "examples", "repo-triage"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.documents()
	if err != nil || !strings.Contains(d["factory-capabilities.md"], "Copilot-created issue cannot trigger") {
		t.Fatal("missing actor restriction", err)
	}
	dir := referenceCopy(t)
	f, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	original, err := f.documents()
	if err != nil {
		t.Fatal(err)
	}
	first := "- stage: spec\n          when: The classification is SPEC and the requester permits planning."
	second := "- stage: implement\n          when: The classification is BOUNDED and bounded_approval returned APPROVED."
	replace(t, dir, "factory.yaml", first+"\n        "+second, second+"\n        "+first)
	f, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := f.documents()
	if err != nil {
		t.Fatal(err)
	}
	if original["routing.md"] == changed["routing.md"] || !strings.Contains(changed["routing.md"], "1. The classification is BOUNDED") {
		t.Fatal("lost ordered decisions")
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
