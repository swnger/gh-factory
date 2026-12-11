package reconcile

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/swnger/gh-factory/internal/githubapi"
	"github.com/swnger/gh-factory/internal/lockfile"
	"github.com/swnger/gh-factory/internal/ofs"
)

// Model server-side identity and optimistic locking, not display-name lookups.
type server struct {
	autos      map[string]githubapi.Automation
	group      githubapi.Group
	writes     []string
	failCreate bool
}

func (s *server) ListIDs(context.Context, string) ([]string, error) {
	return slices.Collect(maps.Keys(s.autos)), nil
}
func (s *server) Automation(_ context.Context, id string, _ bool) (githubapi.Automation, error) {
	a, ok := s.autos[id]
	if !ok {
		return a, fmt.Errorf("unknown ID %s", id)
	}
	// Each read returns independent JSON data, as on the wire.
	a.Triggers = maps.Clone(a.Triggers)
	for k, v := range a.Triggers {
		cp := maps.Clone(v)
		if ids, ok := cp["automation_ids"].([]any); ok {
			cp["automation_ids"] = slices.Clone(ids)
		}
		a.Triggers[k] = cp
	}
	return a, nil
}
func (s *server) CreateAutomation(_ context.Context, c githubapi.Create) (string, error) {
	id := fmt.Sprintf("id-%d", len(s.autos)+1)
	s.autos[id] = githubapi.Automation{Create: c, ID: id, MembershipVersion: "initial"}
	s.writes = append(s.writes, "create "+id)
	if s.failCreate {
		return "", errors.New("response lost")
	}
	return id, nil
}
func (s *server) UpdateAutomation(_ context.Context, id string, spec githubapi.Spec) error {
	a := s.autos[id]
	a.Spec = spec
	s.autos[id] = a
	s.writes = append(s.writes, "update "+id)
	return nil
}
func (s *server) Group(_ context.Context, id string) (githubapi.Group, error) {
	if id != s.group.ID {
		return githubapi.Group{}, errors.New("unknown group")
	}
	return s.group, nil
}
func (s *server) CreateGroup(_ context.Context, spec githubapi.GroupSpec, key string) (githubapi.Group, error) {
	if key == "" || s.group.ID != "" {
		return githubapi.Group{}, errors.New("invalid or duplicate group create")
	}
	s.writes = append(s.writes, "create group")
	s.group = githubapi.Group{GroupSpec: spec, ID: "target", Version: "v1"}
	return s.group, nil
}
func (s *server) UpdateGroup(_ context.Context, g githubapi.Group, spec githubapi.GroupSpec) error {
	if g.Version != s.group.Version {
		return errors.New("stale tag version")
	}
	s.group.GroupSpec = spec
	s.group.Version = "v2"
	s.writes = append(s.writes, "update group")
	return nil
}
func (s *server) Membership(_ context.Context, id, tag, version string, attach bool) (string, error) {
	a := s.autos[id]
	if a.MembershipVersion != version {
		return "", errors.New("stale membership version")
	}
	if attach {
		if len(a.Tags) > 0 {
			return "", errors.New("already attached")
		}
		a.Tags = []string{tag}
		s.writes = append(s.writes, "attach "+id)
	} else {
		if !slices.Equal(a.Tags, []string{tag}) {
			return "", errors.New("wrong tag")
		}
		a.Tags = nil
		s.writes = append(s.writes, "detach "+id)
	}
	a.MembershipVersion += "+"
	s.autos[id] = a
	return a.MembershipVersion, nil
}

func TestChainGroupAndPullConverge(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	repo := githubapi.Repo{Owner: "owner", Name: "repo"}
	base := githubapi.Spec{Name: "Duplicate name", Prompt: "Full prompt", Enabled: true, ActorWrite: true}
	next := base
	next.Triggers = githubapi.Triggers{"automation_completed": {"automation_ids": []any{"upstream"}}}
	f := &ofs.Factory{Repo: repo, Type: "personal", Group: &githubapi.GroupSpec{Name: "group"}, Automations: map[string]githubapi.Spec{"downstream": next, "upstream": base}}
	l := lockfile.New(repo.String())
	s := &server{autos: map[string]githubapi.Automation{}}
	p, err := Build(ctx, s, f, l)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Changes) != 5 || len(s.writes) > 0 {
		t.Fatalf("unexpected plan: %+v", p.Changes)
	}
	if err := p.Apply(ctx, dir); err != nil {
		t.Fatal(err)
	}
	want := []string{"create group", "create id-1", "create id-2", "attach id-1", "update id-1", "attach id-2", "update id-2"}
	if !slices.Equal(s.writes, want) {
		t.Fatalf("writes: %v", s.writes)
	}
	if refs := s.autos["id-1"].Triggers["automation_completed"]["automation_ids"]; !reflect.DeepEqual(refs, []any{"id-2"}) {
		t.Fatalf("upstream IDs: %v", refs)
	}
	l, err = lockfile.Read(dir, repo.String())
	if err != nil {
		t.Fatal(err)
	}
	p, err = Build(ctx, s, f, l)
	if err != nil || len(p.Changes) > 0 {
		t.Fatalf("second plan: %+v, %v", p, err)
	}

	// Move back from another group using the detach response's new version.
	a := s.autos["id-2"]
	a.Tags = []string{"other"}
	s.autos["id-2"] = a
	f.Group.Name = "renamed"
	s.writes = nil
	p, err = Build(ctx, s, f, l)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Apply(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.writes, []string{"update group", "detach id-2", "attach id-2"}) {
		t.Fatalf("drift writes: %v", s.writes)
	}

	pulled := filepath.Join(t.TempDir(), "import")
	if err := Pull(ctx, s, repo, PullOptions{}, pulled); err != nil {
		t.Fatal(err)
	}
	f, err = ofs.Load(pulled)
	if err != nil {
		t.Fatal(err)
	}
	l, err = lockfile.Read(pulled, repo.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Automations) != 2 || l.Group != "target" {
		t.Fatalf("lost imported identities: %+v", l)
	}
	p, err = Build(ctx, s, f, l)
	if err != nil || len(p.Changes) > 0 {
		t.Fatalf("import plan: %+v, %v", p, err)
	}
}

func TestAmbiguousCreateIsNotRetried(t *testing.T) {
	dir := t.TempDir()
	repo := githubapi.Repo{Owner: "o", Name: "r"}
	f := &ofs.Factory{Repo: repo, Type: "personal", Automations: map[string]githubapi.Spec{"one": {Name: "demo", Prompt: "prompt"}}}
	s := &server{autos: map[string]githubapi.Automation{}, failCreate: true}
	p, err := Build(t.Context(), s, f, lockfile.New(repo.String()))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Apply(t.Context(), dir); err == nil {
		t.Fatal("expected create error")
	}
	if _, err := lockfile.Read(dir, repo.String()); err == nil || !strings.Contains(err.Error(), "unconfirmed") {
		t.Fatalf("expected recovery instruction, got %v", err)
	}
}
