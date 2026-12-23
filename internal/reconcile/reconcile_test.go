package reconcile

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/cli/go-gh/v2/pkg/api"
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
	deleteErr  error
	groupErr   error
	groupKeys  []string
	groupCalls []string
}

func (s *server) ListIDs(_ context.Context, group string) ([]string, error) {
	if group != "" {
		s.groupCalls = append(s.groupCalls, "list group "+group)
	}
	return slices.Collect(maps.Keys(s.autos)), nil
}
func (s *server) Automation(_ context.Context, id string, membership bool) (githubapi.Automation, error) {
	a, ok := s.autos[id]
	if !ok {
		return a, fmt.Errorf("unknown ID %s: %w", id, &api.HTTPError{StatusCode: 404})
	}
	if membership {
		s.groupCalls = append(s.groupCalls, "read membership "+id)
	} else {
		a.Tags, a.UnavailableTags, a.MembershipVersion = nil, nil, ""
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
func (s *server) DeleteAutomation(_ context.Context, id string) error {
	s.writes = append(s.writes, "delete "+id)
	if s.deleteErr != nil {
		return s.deleteErr
	}
	if _, ok := s.autos[id]; !ok {
		return fmt.Errorf("unknown ID %s", id)
	}
	delete(s.autos, id)
	return nil
}
func (s *server) Group(_ context.Context, id string) (githubapi.Group, error) {
	s.groupCalls = append(s.groupCalls, "get group "+id)
	if id != s.group.ID {
		return githubapi.Group{}, errors.New("unknown group")
	}
	return s.group, nil
}
func (s *server) CreateGroup(_ context.Context, spec githubapi.GroupSpec, key string) (githubapi.Group, error) {
	s.groupCalls = append(s.groupCalls, "create group")
	s.groupKeys = append(s.groupKeys, key)
	if s.groupErr != nil {
		return githubapi.Group{}, s.groupErr
	}
	if key == "" || s.group.ID != "" {
		return githubapi.Group{}, errors.New("invalid or duplicate group create")
	}
	s.writes = append(s.writes, "create group")
	s.group = githubapi.Group{GroupSpec: spec, ID: "target", Version: "v1"}
	return s.group, nil
}
func (s *server) UpdateGroup(_ context.Context, g githubapi.Group, spec githubapi.GroupSpec) error {
	s.groupCalls = append(s.groupCalls, "update group")
	if g.Version != s.group.Version {
		return errors.New("stale tag version")
	}
	s.group.GroupSpec = spec
	s.group.Version = "v2"
	s.writes = append(s.writes, "update group")
	return nil
}
func (s *server) Membership(_ context.Context, id, tag, version string, attach bool) (string, error) {
	s.groupCalls = append(s.groupCalls, fmt.Sprintf("membership %s %s attach=%t", id, tag, attach))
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

func TestRejectedGroupCreateCanBeReplanned(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		replay     bool
		deleted    bool
		retainsKey bool
	}{
		{name: "unprocessable request", status: 422},
		{name: "rate limited", status: 429, retainsKey: true},
		{name: "request timed out", status: 408, retainsKey: true},
		{name: "server error", status: 500, retainsKey: true},
		{name: "other conflict", status: 409},
		{name: "confirmed deleted tag on first attempt", status: 409, deleted: true},
		{name: "confirmed deleted tag on replay", replay: true, status: 409, deleted: true},
		{name: "unrelated conflict on replay", replay: true, status: 409, retainsKey: true},
		{name: "expired credentials on replay", replay: true, status: 401, retainsKey: true},
		{name: "authorization lost on replay", replay: true, status: 403, retainsKey: true},
		{name: "not visible on replay", replay: true, status: 404, retainsKey: true},
		{name: "invalid edit on replay", replay: true, status: 422, retainsKey: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			repo := githubapi.Repo{Owner: "o", Name: "r"}
			f := &ofs.Factory{Repo: repo, Type: "personal", Group: &githubapi.GroupSpec{Name: "new"}, Automations: map[string]githubapi.Spec{}}
			l := lockfile.New(repo.String())
			s := &server{groupErr: &api.HTTPError{StatusCode: tt.status}}
			if tt.replay {
				l.GroupKey = "earlier-unknown-outcome"
				if err := l.Save(dir); err != nil {
					t.Fatal(err)
				}
			}
			if tt.deleted {
				s.groupErr = errors.Join(githubapi.ErrGroupDeleted, s.groupErr)
			}
			p, err := Build(t.Context(), s, f, l, groupsOn)
			if err != nil {
				t.Fatal(err)
			}
			err = p.Apply(t.Context(), dir)
			if !errors.Is(err, s.groupErr) || (tt.deleted && !strings.Contains(err.Error(), "retry apply")) {
				t.Fatalf("unexpected group create error: %v", err)
			}
			got, readErr := lockfile.Read(dir, repo.String())
			if readErr != nil {
				t.Fatal(readErr)
			}
			if (got.GroupKey != "") != tt.retainsKey {
				t.Fatalf("key after error: %q, want retained=%t", got.GroupKey, tt.retainsKey)
			}
			if len(s.groupKeys) != 1 || s.groupKeys[0] == "" || (tt.replay && s.groupKeys[0] != "earlier-unknown-outcome") {
				t.Fatalf("unexpected initial create keys: %v", s.groupKeys)
			}
			_, err = Build(t.Context(), s, &ofs.Factory{Repo: repo}, got, groupsOn)
			if (err != nil) != tt.retainsKey {
				t.Fatalf("group removal with pending key %q: %v", got.GroupKey, err)
			}
			s.groupErr = nil
			retry, err := Build(t.Context(), s, f, got, groupsOn)
			if err != nil {
				t.Fatal(err)
			}
			if err := retry.Apply(t.Context(), dir); err != nil {
				t.Fatal(err)
			}
			if len(s.groupKeys) != 2 || (s.groupKeys[0] == s.groupKeys[1]) != tt.retainsKey {
				t.Fatalf("unexpected retry keys: %v", s.groupKeys)
			}
		})
	}
}

func TestChainGroupAndPullConverge(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	repo := githubapi.Repo{Host: "octo.ghe.com", Owner: "owner", Name: "repo"}
	base := githubapi.Spec{Name: "Duplicate name", Prompt: "First line\r\nSecond line\rLast line\n", Enabled: true, ActorWrite: true}
	next := base
	next.Triggers = githubapi.Triggers{"automation_completed": {"automation_ids": []any{"upstream"}}}
	f := &ofs.Factory{Repo: repo, Type: "personal", Group: &githubapi.GroupSpec{Name: "group"}, Automations: map[string]githubapi.Spec{"downstream": next, "upstream": base}}
	l := lockfile.New(repo.String())
	s := &server{autos: map[string]githubapi.Automation{}}
	p, err := Build(ctx, s, f, l, groupsOn)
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
	if refs := s.autos["id-2"].Triggers["automation_completed"]["automation_ids"]; !reflect.DeepEqual(refs, []any{"id-1"}) {
		t.Fatalf("upstream IDs: %v", refs)
	}
	l, err = lockfile.Read(dir, repo.String())
	if err != nil {
		t.Fatal(err)
	}
	p, err = Build(ctx, s, f, l, groupsOn)
	if err != nil || len(p.Changes) > 0 {
		t.Fatalf("second plan: %+v, %v", p, err)
	}

	// Move back from another group using the detach response's new version.
	a := s.autos["id-2"]
	a.Tags = []string{"other"}
	s.autos["id-2"] = a
	f.Group.Name = "renamed"
	s.writes = nil
	p, err = Build(ctx, s, f, l, groupsOn)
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
	if err := Import(ctx, s, repo, ImportOptions{Groups: true}, pulled); err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join(pulled, "factory.yaml"))
	if err != nil || strings.Contains(string(manifest), "blueprint:") {
		t.Fatalf("pull must not invent a blueprint: %s %v", manifest, err)
	}
	f, err = ofs.Load(pulled)
	if err != nil {
		t.Fatal(err)
	}
	if f.Repo != repo {
		t.Fatalf("pull changed the target to %s", f.Repo)
	}
	for _, other := range []string{"owner/repo", "elsewhere.ghe.com/owner/repo"} {
		if _, err := lockfile.Read(pulled, other); err == nil {
			t.Fatalf("accepted IDs from %s on %s", repo, other)
		}
	}
	l, err = lockfile.Read(pulled, "octo.ghe.com/owner/repo")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Automations) != 2 || l.Group != "target" {
		t.Fatalf("lost imported identities: %+v", l)
	}
	p, err = Build(ctx, s, f, l, groupsOn)
	if err != nil || len(p.Changes) > 0 {
		t.Fatalf("import plan: %+v, %v", p, err)
	}

	// A plan can show an unknown ID alongside a known slug. An import must
	// refuse that same partial translation, even if the ID looks like a slug.
	s.autos["id-2"].Triggers["automation_completed"]["automation_ids"] = []any{"id-1", "outside"}
	p, err = Build(ctx, s, f, l, groupsOn)
	if err != nil || !strings.Contains(p.String(), "outside") || strings.Contains(p.String(), "id-1") {
		t.Fatalf("expected slug and unknown ID in plan: %v, %v", p, err)
	}
	if err := p.Recheck(ctx); err != nil {
		t.Fatal("showing the plan changed the live snapshot:", err)
	}
	partial := filepath.Join(t.TempDir(), "partial")
	if err := Import(ctx, s, repo, ImportOptions{}, partial); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("expected unknown upstream, got %v", err)
	}
	if _, err := os.Stat(partial); !os.IsNotExist(err) {
		t.Fatal("published incomplete import")
	}

	// An unknown ID equal to the desired slug must not hide the change.
	s.autos["id-2"].Triggers["automation_completed"]["automation_ids"] = []any{"duplicate-name"}
	p, err = Build(ctx, s, f, l, groupsOn)
	if err != nil || !strings.Contains(p.String(), "triggers.automation_completed.automation_ids:") {
		t.Fatalf("missing upstream change: %v, %v", p, err)
	}
}

func TestAmbiguousCreateIsNotRetried(t *testing.T) {
	dir := t.TempDir()
	repo := githubapi.Repo{Owner: "o", Name: "r"}
	f := &ofs.Factory{Repo: repo, Type: "personal", Automations: map[string]githubapi.Spec{"one": {Name: "demo", Prompt: "prompt"}}}
	s := &server{autos: map[string]githubapi.Automation{}, failCreate: true}
	p, err := Build(t.Context(), s, f, lockfile.New(repo.String()), Options{})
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

func TestScheduleDefaultsDoNotCreateDrift(t *testing.T) {
	tests := []struct {
		name        string
		cadence     []any
		values      githubapi.Options
		changedKey  string
		changedTime int
	}{
		{name: "daily", cadence: []any{"daily"}, values: githubapi.Options{"hour_utc": 0, "minute_utc": 0}, changedKey: "minute_utc", changedTime: 15},
		{name: "weekly", cadence: []any{"weekly"}, values: githubapi.Options{"hour_utc": 0, "minute_utc": 0, "day_of_week": 1}, changedKey: "day_of_week", changedTime: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := githubapi.Spec{Triggers: githubapi.Triggers{"interval": {"cadence": tt.cadence}}}
			remoteOptions := maps.Clone(tt.values)
			remoteOptions["cadence"] = slices.Clone(tt.cadence)
			remote := want
			remote.Triggers = githubapi.Triggers{"interval": remoteOptions}
			if !equal(want, remote) {
				t.Fatalf("default schedule anchors caused drift: local=%#v remote=%#v", want, remote)
			}
			remoteOptions[tt.changedKey] = tt.changedTime
			if equal(want, remote) {
				t.Fatalf("non-default %s was ignored", tt.changedKey)
			}
		})
	}
	local := githubapi.Spec{Triggers: githubapi.Triggers{"interval": {"cadence": []any{"daily"}, "hour_utc": 3, "minute_utc": 15}}}
	live := local
	live.Triggers = githubapi.Triggers{"interval": {"cadence": []any{"daily"}, "hour_utc": 3, "minute_utc": 15, "write_scope": "repository"}}
	if !equal(local, live) {
		t.Fatal("schedule write_scope has no effect and should not produce drift")
	}
}

var groupsOn = Options{Groups: true}

func TestGroupsAreOffByDefault(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	repo := githubapi.Repo{Owner: "o", Name: "r"}
	base := githubapi.Spec{Name: "Automation", Prompt: "current", Enabled: true}
	stale := base
	stale.Prompt = "old"
	chained := base
	chained.Triggers = githubapi.Triggers{"automation_completed": {"automation_ids": []any{"upstream"}}}
	f := &ofs.Factory{Repo: repo, Type: "shared", Group: &githubapi.GroupSpec{Name: "renamed"}, Automations: map[string]githubapi.Spec{"downstream": chained, "locked": base, "upstream": base}}
	l := lockfile.New(repo.String())
	l.Group, l.GroupKey, l.Automations["locked"] = "target", "pending-key", "id-1"
	s := &server{autos: map[string]githubapi.Automation{
		"id-1": {Create: githubapi.Create{Spec: stale, Type: "shared"}, ID: "id-1", Tags: []string{"other"}, MembershipVersion: "v1"},
	}}
	p, err := Build(ctx, s, f, l, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"create automation: downstream", "update automation: locked", "create automation: upstream"}; !slices.Equal(p.Changes, want) {
		t.Fatalf("changes: %v", p.Changes)
	}
	if err := p.Apply(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if want := []string{"create id-2", "create id-3", "update id-1"}; !slices.Equal(s.writes, want) {
		t.Fatalf("writes: %v", s.writes)
	}
	if len(s.groupCalls) > 0 || len(s.groupKeys) > 0 {
		t.Fatalf("group API used without opt-in: %v", s.groupCalls)
	}
	if !s.autos["id-3"].Enabled || !slices.Equal(s.autos["id-1"].Tags, []string{"other"}) {
		t.Fatalf("unexpected remote state: %+v", s.autos)
	}
	got, err := lockfile.Read(dir, repo.String())
	if err != nil {
		t.Fatal(err)
	}
	if got.Group != "target" || got.GroupKey != "pending-key" || len(got.Automations) != 3 {
		t.Fatalf("lockfile changed group state: %+v", got)
	}
	if p, err = Build(ctx, s, f, got, Options{}); err != nil || len(p.Changes) > 0 || len(s.groupCalls) > 0 {
		t.Fatalf("second plan: %+v, %v, group calls %v", p, err, s.groupCalls)
	}
}

func TestRemovedGroupConfigOnlyBlocksOptIn(t *testing.T) {
	repo := githubapi.Repo{Owner: "o", Name: "r"}
	for name, set := range map[string]func(*lockfile.Lock){
		"locked group": func(l *lockfile.Lock) { l.Group = "target" },
		"pending key":  func(l *lockfile.Lock) { l.GroupKey = "pending-key" },
	} {
		t.Run(name, func(t *testing.T) {
			f := &ofs.Factory{Repo: repo, Type: "personal", Automations: map[string]githubapi.Spec{}}
			l := lockfile.New(repo.String())
			set(l)
			s := &server{autos: map[string]githubapi.Automation{}}
			if _, err := Build(t.Context(), s, f, l, Options{}); err != nil {
				t.Fatal(err)
			}
			if _, err := Build(t.Context(), s, f, l, groupsOn); err == nil {
				t.Fatal("opt-in must still refuse to drop saved group state")
			}
		})
	}
}

func TestGroupsSkippedWarning(t *testing.T) {
	repo := githubapi.Repo{Owner: "o", Name: "r"}
	grouped := &ofs.Factory{Repo: repo, Group: &githubapi.GroupSpec{Name: "g"}}
	plain := &ofs.Factory{Repo: repo}
	locked, pending := lockfile.New(repo.String()), lockfile.New(repo.String())
	locked.Group, pending.GroupKey = "target", "pending-key"
	if msg := GroupsSkipped(plain, lockfile.New(repo.String())); msg != "" {
		t.Fatalf("unexpected warning: %q", msg)
	}
	for name, got := range map[string]string{
		"configured": GroupsSkipped(grouped, lockfile.New(repo.String())),
		"locked":     GroupsSkipped(plain, locked),
		"pending":    GroupsSkipped(plain, pending),
	} {
		if !strings.Contains(got, "--experimental-groups") || strings.Contains(got, "pending group_create_key") != (name == "pending") {
			t.Fatalf("%s warning: %q", name, got)
		}
	}
}

func TestPullDoesNotReadGroupsByDefault(t *testing.T) {
	ctx := t.Context()
	repo := githubapi.Repo{Owner: "o", Name: "r"}
	s := &server{
		autos: map[string]githubapi.Automation{"id-1": {Create: githubapi.Create{Spec: githubapi.Spec{Name: "Grouped", Prompt: "prompt"}, Type: "shared"}, ID: "id-1", Tags: []string{"target"}, MembershipVersion: "v1"}},
		group: githubapi.Group{GroupSpec: githubapi.GroupSpec{Name: "pulled"}, ID: "target", Version: "v1"},
	}
	pull := func(opts ImportOptions) (string, error) {
		dir := filepath.Join(t.TempDir(), "import")
		return dir, Import(ctx, s, repo, opts, dir)
	}
	dir, err := pull(ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	f, err := ofs.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	l, err := lockfile.Read(dir, repo.String())
	if err != nil {
		t.Fatal(err)
	}
	if f.Group != nil || l.Group != "" || len(l.Automations) != 1 {
		t.Fatalf("imported group state: %+v %+v", f.Group, l)
	}
	for name, opts := range map[string]ImportOptions{
		"group": {Group: "target"}, "ungrouped": {Ungrouped: true},
	} {
		dir, err := pull(opts)
		if err == nil || !strings.Contains(err.Error(), "--experimental-groups") {
			t.Fatalf("%s: expected opt-in error, got %v", name, err)
		}
		if _, statErr := os.Stat(dir); !os.IsNotExist(statErr) {
			t.Fatalf("%s created %s: %v", name, dir, statErr)
		}
	}
	if len(s.groupCalls) > 0 {
		t.Fatalf("group API used without opt-in: %v", s.groupCalls)
	}

	dir, err = pull(ImportOptions{Groups: true, Group: "target"})
	if err != nil {
		t.Fatal(err)
	}
	if l, err := lockfile.Read(dir, repo.String()); err != nil || l.Group != "target" || len(s.groupCalls) == 0 {
		t.Fatalf("opt-in pull: %+v, %v, group calls %v", l, err, s.groupCalls)
	}
}

func TestDeleteOnlyCheckpointsConfirmedTarget(t *testing.T) {
	for _, tt := range []struct {
		name string
		err  error
	}{
		{"confirmed", nil},
		{"inaccessible", &api.HTTPError{StatusCode: 403}},
		{"missing", &api.HTTPError{StatusCode: 404}},
		{"response lost", errors.New("response lost")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			l := lockfile.New("o/r")
			l.Automations = map[string]string{"target": "id-1", "other": "id-2"}
			l.Group, l.GroupKey = "saved-group", "pending-group"
			if err := l.Save(dir); err != nil {
				t.Fatal(err)
			}
			s := &server{autos: map[string]githubapi.Automation{"id-1": {}, "id-2": {}}, deleteErr: tt.err}
			err := Delete(t.Context(), s, dir, l, "target")
			if !errors.Is(err, tt.err) {
				t.Fatalf("unexpected deletion result: %v", err)
			}
			got, err := lockfile.Read(dir, "o/r")
			if err != nil {
				t.Fatal(err)
			}
			retained := tt.err != nil
			if (got.Automations["target"] != "") != retained || (l.Automations["target"] != "") != retained {
				t.Fatalf("incorrect target checkpoint: disk=%v memory=%v", got.Automations, l.Automations)
			}
			if got.Automations["other"] != "id-2" || got.Group != "saved-group" || got.GroupKey != "pending-group" {
				t.Fatalf("unrelated saved state changed: %+v", got)
			}
			if len(s.groupCalls) != 0 {
				t.Fatalf("deletion used the group API: %v", s.groupCalls)
			}
			if _, ok := s.autos["id-2"]; !ok || !slices.Equal(s.writes, []string{"delete id-1"}) {
				t.Fatalf("deletion affected another resource: %v", s.writes)
			}
			if _, ok := s.autos["id-1"]; ok != retained {
				t.Fatalf("incorrect remote deletion state: %v", s.autos)
			}
		})
	}
}

func TestApplyDeletesRemovedAutomations(t *testing.T) {
	watch := func(ids ...any) githubapi.Triggers {
		return githubapi.Triggers{"automation_failed": {"automation_ids": ids}}
	}
	setup := func(t *testing.T) (*server, *ofs.Factory, *lockfile.Lock) {
		f := &ofs.Factory{Repo: githubapi.Repo{Owner: "o", Name: "r"}, Type: "shared", Automations: map[string]githubapi.Spec{
			"keep": {Name: "Keep"},
		}}
		l := lockfile.New(f.Repo.String())
		// "a" is watched by "b", so slug order alone would delete them the wrong way round.
		l.Automations = map[string]string{"a": "id-a", "b": "id-b", "keep": "id-keep"}
		s := &server{autos: map[string]githubapi.Automation{}}
		for id, spec := range map[string]githubapi.Spec{
			"id-a": {Name: "A"}, "id-b": {Name: "B", Triggers: watch("id-a")},
			"id-keep": {Name: "Keep", Triggers: watch("id-a")}, "id-other": {Name: "Unmanaged"},
		} {
			s.autos[id] = githubapi.Automation{ID: id, Create: githubapi.Create{Type: "shared", Spec: spec}}
		}
		return s, f, l
	}
	t.Run("order and scope", func(t *testing.T) {
		s, f, l := setup(t)
		dir := t.TempDir()
		p, err := Build(t.Context(), s, f, l, Options{})
		if err != nil || len(s.writes) != 0 {
			t.Fatalf("plan: %v, writes=%v", err, s.writes)
		}
		want := []string{
			"update automation: keep",
			`delete automation: b ("B", ID id-b) and its data on GitHub`,
			`delete automation: a ("A", ID id-a) and its data on GitHub`,
		}
		if !slices.Equal(p.Changes, want) {
			t.Fatalf("got %q, want %q", p.Changes, want)
		}
		if err := p.Apply(t.Context(), dir); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(s.writes, []string{"update id-keep", "delete id-b", "delete id-a"}) {
			t.Fatalf("unexpected writes: %v", s.writes)
		}
		got, err := lockfile.Read(dir, f.Repo.String())
		if err != nil || !maps.Equal(got.Automations, map[string]string{"keep": "id-keep"}) {
			t.Fatalf("lockfile: %+v, %v", got, err)
		}
		if p, err = Build(t.Context(), s, f, got, Options{}); err != nil || len(p.Changes) != 0 {
			t.Fatalf("expected convergence: %+v, %v", p, err)
		}
	})
	t.Run("unreadable", func(t *testing.T) {
		s, f, l := setup(t)
		delete(s.autos, "id-b")
		if _, err := Build(t.Context(), s, f, l, Options{}); err == nil || !strings.Contains(err.Error(), "id-b") || l.Automations["b"] != "id-b" {
			t.Fatalf("a failed read must not drop the saved ID: %v, %v", err, l.Automations)
		}
	})
}

func TestPlanExplainsUpdatesAndRemoteEdits(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	spec := githubapi.Spec{Name: "One", Prompt: "first\nsecond\nthird\n", Model: "small", Tools: []string{"b", "a"},
		Triggers: githubapi.Triggers{"interval": {"cadence": []any{"daily"}, "hour_utc": 3}}}
	f := &ofs.Factory{Repo: githubapi.Repo{Owner: "o", Name: "r"}, Type: "shared", Automations: map[string]githubapi.Spec{"one": spec}}
	s := &server{autos: map[string]githubapi.Automation{}}
	build := func() *Plan {
		t.Helper()
		l, err := lockfile.Read(dir, f.Repo.String())
		if err != nil {
			t.Fatal(err)
		}
		p, err := Build(ctx, s, f, l, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if err := build().Apply(ctx, dir); err != nil {
		t.Fatal(err)
	}

	next := spec
	next.Enabled, next.Model, next.Tools, next.Prompt = true, "large", []string{"a", "c"}, "first\n2nd\nthird\nfourth\n"
	next.Triggers = githubapi.Triggers{"interval": {"cadence": []any{"daily"}, "hour_utc": 4}}
	f.Automations["one"] = next
	want := `update automation: one
    enabled: false → true (can start paid runs)
    model: "small" → "large"
    tools: - "b"
    tools: + "c"
    triggers.interval.hour_utc: 3 → 4
    prompt: 2 lines added, 1 removed
      - second
      + 2nd
      + fourth
Plan: 0 to create, 1 to update, 0 to delete.`
	if got := build().String(); got != want {
		t.Fatalf("local edit:\n%s\nwant:\n%s", got, want)
	}

	a := s.autos["id-1"]
	a.Prompt = "edited\x1b[2J on GitHub"
	s.autos["id-1"] = a
	p := build()
	if got := p.String(); !strings.Contains(got, "WARNING: changed on GitHub") || !strings.Contains(got, "- edited") || strings.Contains(got, "\x1b") {
		t.Fatalf("remote edit: %q", got)
	}
	if err := p.Recheck(ctx); err != nil {
		t.Fatal(err)
	}
	a.Prompt = "edited again"
	s.autos["id-1"] = a
	if err := p.Recheck(ctx); err == nil || !strings.Contains(err.Error(), "one changed on GitHub") {
		t.Fatalf("missed an edit made after planning: %v", err)
	}
	if err := p.Apply(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if p = build(); len(p.Changes) != 0 {
		t.Fatalf("expected convergence: %s", p)
	}

	// Lockfiles from before fingerprints say so, and an unchanged apply adds the record.
	p.lock.Applied = map[string]string{}
	if err := p.lock.Save(dir); err != nil {
		t.Fatal(err)
	}
	f.Automations["one"] = spec
	if got := build().String(); !strings.Contains(got, "no record of the last apply") || strings.Contains(got, "WARNING") {
		t.Fatalf("older lockfile: %s", got)
	}
	f.Automations["one"] = next
	if err := build().Apply(ctx, dir); err != nil {
		t.Fatal(err)
	}
	f.Automations["one"] = spec
	if got := build().String(); strings.Contains(got, "no record") {
		t.Fatalf("unchanged apply did not record the state: %s", got)
	}
}

func TestRecoverSavedIDs(t *testing.T) {
	spec := githubapi.Spec{Name: "One", Prompt: "p"}
	setup := func(t *testing.T) (*server, *ofs.Factory, string) {
		f := &ofs.Factory{Repo: githubapi.Repo{Owner: "o", Name: "r"}, Type: "shared", Automations: map[string]githubapi.Spec{"one": spec}}
		return &server{autos: map[string]githubapi.Automation{}}, f, t.TempDir()
	}
	pending := func(t *testing.T, dir string) *lockfile.Lock {
		t.Helper()
		l, err := lockfile.ReadPending(dir, "o/r")
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	converged := func(t *testing.T, s *server, f *ofs.Factory, dir string) {
		t.Helper()
		l, err := lockfile.Read(dir, "o/r")
		if err != nil {
			t.Fatal(err)
		}
		if p, err := Build(t.Context(), s, f, l, Options{}); err != nil || len(p.Changes) != 0 {
			t.Fatalf("expected convergence: %v, %v", p, err)
		}
	}
	t.Run("link a lost creation", func(t *testing.T) {
		s, f, dir := setup(t)
		s.failCreate = true
		p, err := Build(t.Context(), s, f, lockfile.New("o/r"), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Apply(t.Context(), dir); err == nil {
			t.Fatal("expected a lost response")
		}
		l := pending(t, dir)
		found, err := Unlinked(t.Context(), s, l)
		if err != nil || len(found) != 1 || found[0].ID != "id-1" {
			t.Fatalf("unlinked: %v, %v", found, err)
		}
		if _, err := Link(t.Context(), s, f, l, dir, "one", "id-1"); err != nil {
			t.Fatal(err)
		}
		converged(t, s, f, dir)
		if !slices.Equal(s.writes, []string{"create id-1"}) {
			t.Fatalf("link wrote to GitHub: %v", s.writes)
		}
	})
	t.Run("forget a lost creation", func(t *testing.T) {
		s, f, dir := setup(t)
		s.autos["id-9"] = githubapi.Automation{ID: "id-9", Create: githubapi.Create{Spec: spec, Type: "shared"}}
		l := lockfile.New("o/r")
		l.Pending = "one"
		advice, err := Forget(t.Context(), s, f, l, dir, "one")
		if err != nil || !strings.Contains(advice, "--id id-9") || pending(t, dir).Pending != "" {
			t.Fatalf("advice %q, %v", advice, err)
		}
	})
	t.Run("recreate after deletion on GitHub", func(t *testing.T) {
		s, f, dir := setup(t)
		l := lockfile.New("o/r")
		l.Automations["one"] = "gone"
		if _, err := Build(t.Context(), s, f, l, Options{}); err == nil || !strings.Contains(err.Error(), "gh factory forget one") {
			t.Fatalf("expected recovery command: %v", err)
		}
		if advice, err := Forget(t.Context(), s, f, l, dir, "one"); err != nil || !strings.Contains(advice, "did not find ID gone") {
			t.Fatalf("advice %q, %v", advice, err)
		}
		p, err := Build(t.Context(), s, f, pending(t, dir), Options{})
		if err != nil || !slices.Equal(p.Changes, []string{"create automation: one"}) {
			t.Fatalf("plan %v, %v", p, err)
		}
	})
	t.Run("refuse unsafe links", func(t *testing.T) {
		s, f, dir := setup(t)
		f.Automations["two"] = spec
		s.autos["personal"] = githubapi.Automation{ID: "personal", Create: githubapi.Create{Spec: spec, Type: "personal"}}
		s.autos["used"] = githubapi.Automation{ID: "used", Create: githubapi.Create{Spec: spec, Type: "shared"}}
		s.autos["free"] = githubapi.Automation{ID: "free", Create: githubapi.Create{Spec: spec, Type: "shared"}}
		l := lockfile.New("o/r")
		l.Automations["two"] = "used"
		for _, bad := range [][2]string{{"one", "personal"}, {"one", "used"}, {"one", "missing"}, {"two", "free"}, {"undefined", "free"}} {
			if _, err := Link(t.Context(), s, f, l, dir, bad[0], bad[1]); err == nil {
				t.Errorf("linked %v", bad)
			}
		}
		if !maps.Equal(l.Automations, map[string]string{"two": "used"}) {
			t.Fatalf("refused links changed the lockfile: %v", l.Automations)
		}
	})
}

func TestDeleteRequiresLockedID(t *testing.T) {
	s := &server{autos: map[string]githubapi.Automation{"unmanaged": {}}}
	err := Delete(t.Context(), s, t.TempDir(), lockfile.New("o/r"), "unmanaged")
	if err == nil || !strings.Contains(err.Error(), "no ID in the lockfile") || len(s.writes) != 0 {
		t.Fatalf("unlocked automation should not be deleted: %v, writes=%v", err, s.writes)
	}
}

func TestDeleteReportsCheckpointFailure(t *testing.T) {
	dir := t.TempDir()
	l := lockfile.New("o/r")
	l.Automations["target"] = "id-1"
	if err := os.Mkdir(filepath.Join(dir, lockfile.Name), 0755); err != nil {
		t.Fatal(err)
	}
	s := &server{autos: map[string]githubapi.Automation{"id-1": {}}}
	err := Delete(t.Context(), s, dir, l, "target")
	if err == nil || !strings.Contains(err.Error(), "deleted \"target\" (ID id-1), but could not save") {
		t.Fatalf("expected confirmed deletion with checkpoint recovery guidance: %v", err)
	}
	if len(s.autos) != 0 || l.Automations["target"] != "id-1" {
		t.Fatal("confirmed deletion or recovery ID was lost")
	}
}

func TestStarterUpgradeKeepsIDs(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../examples/starter-factory")); err != nil {
		t.Fatal(err)
	}
	f, err := ofs.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	l := lockfile.New(f.Repo.String())
	api := &server{autos: map[string]githubapi.Automation{}}
	for _, slug := range []string{"triage", "spec", "implement", "review", "remediate", "observer", "pr-observer", "verify"} {
		id := "saved-" + slug
		l.Automations[slug] = id
		api.autos[id] = githubapi.Automation{ID: id, Create: githubapi.Create{Type: f.Type, Spec: githubapi.Spec{Name: slug}}}
	}
	before := maps.Clone(l.Automations)
	plan, err := Build(t.Context(), api, f, l, Options{})
	if err != nil || !plan.Deletes() || len(api.writes) != 0 {
		t.Fatalf("a fresh template would delete managed history: %v %v", plan, err)
	}

	// Exercise the actual upgrade example, including its lack of stage dependencies.
	guide, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(guide), "```markdown\n")
	definition, _, ok := strings.Cut(rest, "```")
	if !ok {
		t.Fatal("missing retirement example")
	}
	for slug, name := range map[string]string{"remediate": "Autofix", "verify": "Verify"} {
		path := filepath.Join(dir, "automations", slug)
		if err := os.Mkdir(path, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "automation.md"), []byte(strings.Replace(definition, "Autofix", name, 1)), 0644); err != nil {
			t.Fatal(err)
		}
	}
	f, err = ofs.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Update the wiring while disabled, before enabling the four core automations.
	for slug, spec := range f.Automations {
		spec.Enabled = false
		f.Automations[slug] = spec
	}
	plan, err = Build(t.Context(), api, f, l, Options{})
	if err != nil || plan.Summary() != "Plan: 0 to create, 8 to update, 0 to delete." || len(api.writes) != 0 {
		t.Fatalf("expected only in-place updates: %v %v", plan, err)
	}
	if err := plan.Apply(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	f, err = ofs.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	plan, err = Build(t.Context(), api, f, l, Options{})
	want := []string{"update automation: implement", "update automation: review", "update automation: spec", "update automation: triage"}
	if err != nil || !slices.Equal(plan.Changes, want) {
		t.Fatalf("expected only core automations to start: %v %v", plan, err)
	}
	if err := plan.Apply(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	l, err = lockfile.Read(dir, f.Repo.String())
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(l.Automations, before) {
		t.Fatal("upgrade changed saved IDs", l.Automations)
	}
	for _, slug := range []string{"remediate", "verify"} {
		a, ok := api.autos[before[slug]]
		if !ok || a.Enabled || len(a.Triggers) != 0 || len(a.Tools) != 0 {
			t.Fatalf("%s: expected a disabled automation without event triggers or tools", slug)
		}
	}
	if got := api.autos[before["review"]].Triggers["automation_completed"]; !reflect.DeepEqual(got["automation_ids"], []any{before["implement"]}) || got["write_scope"] != "trigger" {
		t.Fatal("Review must follow the original Implementation ID with trigger scope", got)
	}
	plan, err = Build(t.Context(), api, f, l, Options{})
	if err != nil || len(plan.Changes) != 0 {
		t.Fatal("upgrade did not converge", plan, err)
	}
}

func TestCompiledBlueprintPlan(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../examples/starter-factory")); err != nil {
		t.Fatal(err)
	}
	f, err := ofs.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	l := lockfile.New(f.Repo.String())
	api := &server{autos: map[string]githubapi.Automation{}}
	plan, err := Build(t.Context(), api, f, l, Options{})
	if err != nil || plan.Summary() != "Plan: 6 to create, 0 to update, 0 to delete." || len(api.writes) != 0 {
		t.Fatalf("initial plan %v %v", plan, err)
	}
	if err := plan.Apply(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"observer", "pr-observer"} {
		actual := api.autos[l.Automations[slug]].Triggers["automation_failed"]["automation_ids"].([]any)
		for i, name := range f.Automations[slug].Triggers["automation_failed"]["automation_ids"].([]any) {
			if l.Automations[name.(string)] != actual[i] {
				t.Fatal("unresolved upstream", slug, actual)
			}
		}
	}
	api.writes = nil
	plan, err = Build(t.Context(), api, f, l, Options{})
	if err != nil || len(plan.Changes) != 0 {
		t.Fatal("expected convergence", plan, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "workers", "review", "worker.md"), []byte("---\nworkerRole: review\n---\nCheck the exact revision again."), 0644); err != nil {
		t.Fatal(err)
	}
	f, err = ofs.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	plan, err = Build(t.Context(), api, f, l, Options{})
	if err != nil || !slices.Equal(plan.Changes, []string{"update automation: review"}) || len(api.writes) != 0 {
		t.Fatal("missing source drift", plan, err)
	}
	if err := plan.Apply(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	if got := api.autos[l.Automations["review"]].Prompt; got != f.Automations["review"].Prompt {
		t.Fatal("applied prompt differs from plan")
	}
	api.writes = nil
	if err := os.WriteFile(filepath.Join(dir, "stages", "pr.md"), []byte("Check the issue and approval again."), 0644); err != nil {
		t.Fatal(err)
	}
	f, err = ofs.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	plan, err = Build(t.Context(), api, f, l, Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"update automation: implement", "update automation: review"}
	if !slices.Equal(plan.Changes, want) || len(api.writes) != 0 {
		t.Fatalf("shared PR procedure: got %v, want %v", plan.Changes, want)
	}
	if err := plan.Apply(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	importDir := filepath.Join(t.TempDir(), "imported")
	if err := Import(t.Context(), api, f.Repo, ImportOptions{}, importDir); err != nil {
		t.Fatal(err)
	}
	imported, err := ofs.Load(importDir)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := lockfile.Read(importDir, f.Repo.String())
	if err != nil {
		t.Fatal(err)
	}
	plan, err = Build(t.Context(), api, imported, ids, Options{})
	if err != nil || len(plan.Changes) > 0 {
		t.Fatal("import drift", plan, err)
	}
}
