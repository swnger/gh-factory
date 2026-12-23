package ofs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentsPlanAndApply(t *testing.T) {
	root := t.TempDir()
	put(t, root, ".git/HEAD", "")
	dir := filepath.Join(root, "nested", "factory")
	if err := os.CopyFS(dir, os.DirFS(fixtureDir)); err != nil {
		t.Fatal(err)
	}
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "AGENTS.md")
	preview, err := f.ReconcileAgents(false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("plan wrote the map")
	}
	for _, want := range []string{
		"How this factory works", strings.TrimSpace(f.source.Description),
		"a_alpha --> a_beta", "Declared gates, not enforced: choice",
		"issue labeled example", "automation completed [alpha]",
	} {
		if !strings.Contains(preview, want) {
			t.Errorf("missing %q in %s", want, preview)
		}
	}
	if strings.Contains(preview, "extra") {
		t.Fatal("included disabled automation", preview)
	}
	if written, err := f.ReconcileAgents(true); err != nil || written != preview {
		t.Fatalf("apply differs from plan: %s %v", written, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != preview+"\n" {
		t.Fatal("wrong file", err)
	}
	put(t, root, "AGENTS.md", "# Local\r\n"+agentsStart+"\r\nstale\r\n"+agentsEnd+"\r\nkeep")
	if _, err := f.ReconcileAgents(true); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "# Local\r\n"+strings.ReplaceAll(preview, "\n", "\r\n")+"\r\nkeep" {
		t.Fatal("handwritten instructions or line endings changed", err)
	}
	if next, err := f.ReconcileAgents(false); err != nil || next != "" {
		t.Fatalf("plan after apply: %s %v", next, err)
	}
}

func TestAgentsRefusesUnsafeReplacement(t *testing.T) {
	dir := fixtureCopy(t)
	put(t, dir, ".git/HEAD", "")
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "AGENTS.md")
	for _, text := range []string{agentsStart, agentsEnd + "\n" + agentsStart, agentsStart + "\n" + agentsStart + "\n" + agentsEnd, "inline " + agentsStart + "\n" + agentsEnd} {
		put(t, dir, "AGENTS.md", text)
		if _, err := f.ReconcileAgents(true); err == nil {
			t.Fatal("accepted unsafe markers", text)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != text {
			t.Fatal("changed instructions on failure", err)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "factory.yaml"), path); err != nil {
		t.Skip(err)
	}
	if _, err := f.ReconcileAgents(true); err == nil {
		t.Fatal("followed a symlink")
	}
}
