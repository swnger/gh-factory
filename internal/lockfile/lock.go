package lockfile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const Name = ".copilot-factory.lock.json"

type Lock struct {
	Version     int               `json:"version"`
	Repository  string            `json:"repository"`
	Group       string            `json:"group,omitempty"`
	GroupKey    string            `json:"group_create_key,omitempty"`
	Pending     string            `json:"pending_automation,omitempty"`
	Automations map[string]string `json:"automations"`
}

func New(repo string) *Lock {
	return &Lock{Version: 1, Repository: repo, Automations: map[string]string{}}
}

var safeID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func Read(dir, repo string) (*Lock, error) {
	path := filepath.Join(dir, Name)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return New(repo), nil
	}
	if err != nil {
		return nil, err
	}
	var l Lock
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&l); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if d.Decode(new(any)) != io.EOF || l.Version != 1 || !strings.EqualFold(l.Repository, repo) || l.Automations == nil {
		return nil, fmt.Errorf("%s: invalid lockfile, unsupported version, or repository mismatch (expected %s)", path, repo)
	}
	if l.Pending != "" {
		return nil, fmt.Errorf("%s: creation of %q is unconfirmed; inspect GitHub before clearing pending_automation and record its ID if created", path, l.Pending)
	}
	if l.Group != "" && !safeID.MatchString(l.Group) {
		return nil, fmt.Errorf("%s: invalid group ID", path)
	}
	seen := map[string]bool{}
	for slug, id := range l.Automations {
		if !safeID.MatchString(id) || seen[id] {
			return nil, fmt.Errorf("%s: invalid or duplicate ID for %q", path, slug)
		}
		seen[id] = true
	}
	return &l, nil
}

func (l *Lock) Save(dir string) error {
	tmp, err := os.CreateTemp(dir, ".factory-lock-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	err = enc.Encode(l)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, Name))
}
