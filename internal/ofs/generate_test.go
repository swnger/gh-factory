package ofs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillsSafetyAndDrift(t *testing.T) {
	dir := referenceCopy(t)
	put(t, dir, ".copilot-factory.lock.json", "private-lock-id")
	put(t, dir, "skills/build/SKILL.md", "---\nname: build\ndescription: How to build offline.\n---\nRun the build.\n")
	put(t, dir, "skills/build/scripts/build.sh", "#!/bin/sh\nmake\n")
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for slug, a := range f.Automations {
		if strings.Contains(a.Prompt, "Run the build.") {
			t.Fatal("shared skill inlined into", slug)
		}
	}
	root := filepath.Join(t.TempDir(), "skills")
	if err := f.GenerateSkills(root, true); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected missing files, got %v", err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("check created output")
	}
	// A handwritten skill with a generated name blocks the write; one with
	// another name stays unchanged.
	put(t, root, "build/SKILL.md", "---\nname: build\ndescription: Mine\n---\nhandwritten")
	put(t, root, "mine/SKILL.md", "---\nname: mine\ndescription: Mine\n---\nhandwritten")
	if err := f.GenerateSkills(root, false); err == nil || !strings.Contains(err.Error(), "no generated SKILL.md") {
		t.Fatalf("expected user folder protection, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "foreman")); !os.IsNotExist(err) {
		t.Fatal("partial output")
	}
	if err := os.RemoveAll(filepath.Join(root, "build")); err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateSkills(root, false); err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateSkills(root, true); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "mine", "SKILL.md")); !strings.HasSuffix(string(data), "handwritten") {
		t.Fatal("changed a handwritten skill")
	}
	if data, _ := os.ReadFile(filepath.Join(root, "build", "scripts", "build.sh")); string(data) != "#!/bin/sh\nmake\n" {
		t.Fatal("skill resources must be copied byte for byte")
	}
	if data, _ := os.ReadFile(filepath.Join(root, "build", "SKILL.md")); string(data) != "---\nname: build\ndescription: How to build offline.\n---\n"+generated+"Run the build.\n" {
		t.Fatalf("unexpected published skill %q", data)
	}
	files, err := os.ReadDir(filepath.Join(root, "foreman"))
	if err != nil || len(files) != 1 || files[0].Name() != "SKILL.md" {
		t.Fatalf("expected only foreman/SKILL.md, got %v: %v", files, err)
	}
	data, err := os.ReadFile(filepath.Join(root, "foreman", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	skill := string(data)
	if strings.Contains(skill, "private-lock-id") || strings.Contains(skill, dir) || strings.Contains(skill, "Run the build.") {
		t.Fatal("unrelated data in foreman/SKILL.md")
	}
	if !strings.HasPrefix(skill, "---\nname: foreman\ndescription: ") || !strings.Contains(skill, "\n---\n"+generated) {
		t.Fatal("frontmatter must precede ownership")
	}
	// Older releases bundled the manifest and automation definitions.
	put(t, root, "foreman/SKILL.md", skill+"stale")
	put(t, root, "foreman/factory.yaml", "old")
	put(t, root, "foreman/automations/spec/automation.md", "old")
	if err := os.RemoveAll(filepath.Join(dir, "skills", "build")); err != nil {
		t.Fatal(err)
	}
	if f, err = Load(dir); err != nil {
		t.Fatal(err)
	}
	obsolete := []string{filepath.Join(root, "foreman", "automations"), filepath.Join(root, "foreman", "factory.yaml"), filepath.Join(root, "build")}
	err = f.GenerateSkills(root, true)
	if err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("expected stale skill, got %v", err)
	}
	for _, path := range obsolete {
		if !strings.Contains(err.Error(), "unexpected "+path) {
			t.Fatalf("expected unexpected %s, got %v", path, err)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(root, "foreman", "SKILL.md")); string(data) != skill+"stale" {
		t.Fatal("check changed skill")
	}
	if err := f.GenerateSkills(root, false); err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateSkills(root, true); err != nil {
		t.Fatal(err)
	}
	for _, gone := range obsolete {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Fatal("kept generated output without a source:", gone)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "mine", "SKILL.md")); err != nil {
		t.Fatal("removed a handwritten skill")
	}
}

func TestSkillsSymlinks(t *testing.T) {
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
	if err := f.GenerateSkills(filepath.Join(link, "nested"), false); err == nil {
		t.Fatal("followed symlink parent")
	}
	if err := os.MkdirAll(filepath.Join(dest, "foreman"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(dest, "foreman", "SKILL.md")); err != nil {
		t.Skip(err)
	}
	if err := f.GenerateSkills(dest, false); err == nil {
		t.Fatal("followed output symlink")
	}
	if files, err := os.ReadDir(filepath.Join(dest, "foreman")); err != nil || len(files) != 1 {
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
	if err := f.GenerateSkills(t.TempDir(), false); err == nil || !strings.Contains(err.Error(), "description") {
		t.Fatalf("expected a missing description, got %v", err)
	}
	f, err = Load(filepath.Join("..", "..", "examples", "repo-triage"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateSkills(t.TempDir(), false); err != nil {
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
