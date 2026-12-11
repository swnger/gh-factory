package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swnger/gh-factory/internal/githubapi"
	"github.com/swnger/gh-factory/internal/ofs"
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
	if err := ofs.Init(dir, githubapi.Repo{Owner: "o", Name: "r"}); err != nil {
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
