package ofs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// hookFile is the one file the generator owns in the output directory.
// Copilot runs the entries of one event list in order, but it documents no
// order across files, so every source goes into this file in declared order.
const hookFile = "gh-factory.json"

// cloudEvents are the hook events that Copilot cloud agent runs.
var cloudEvents = []string{
	"agentStop", "errorOccurred", "postToolUse", "postToolUseFailure", "preCompact", "preToolUse",
	"sessionEnd", "sessionStart", "subagentStart", "subagentStop", "userPromptSubmitted", "userPromptTransformed",
}

type hookEvent struct {
	name    string
	entries []json.RawMessage
}

// readHooks reads each factory-level hook source. Copilot cloud agent loads
// .github/hooks/*.json for every session in the repository, so the profile
// supports only sources in the factory repository, in Copilot's own format.
func (s *source) readHooks(dir string) error {
	if len(s.Hooks) == 0 {
		return nil
	}
	root, err := repositoryRoot(dir)
	if err != nil {
		return err
	}
	for i, h := range s.Hooks {
		path := fmt.Sprintf("factory.yaml hooks[%d]", i)
		if h.Repository == nil {
			return &targetError{fmt.Errorf("%s: set repository to the factory repository; Copilot reads hook files only from the repository", path)}
		}
		matches := 0
		for _, r := range s.Repos {
			if r.Repo == h.Repository.Repo && (h.Repository.Forge == "" || h.Repository.Forge == r.Forge) {
				matches++
			}
		}
		if matches != 1 {
			return fmt.Errorf("%s repository: declare %s once in factory.yaml or specify codeForge", path, h.Repository.Repo)
		}
		if h.Path == "" || strings.HasPrefix(h.Path, "/") || strings.Contains(h.Path, `\`) || slices.Contains(strings.Split(h.Path, "/"), "..") {
			return fmt.Errorf("%s path: use a path relative to the repository root, with / separators and no .. segment", path)
		}
		if h.Format != "copilot" {
			return &targetError{fmt.Errorf("%s format: use copilot; Copilot cloud agent reads only its own hook files", path)}
		}
		if h.Strict {
			return &targetError{fmt.Errorf("%s strict: remove it; Copilot lets a hook that times out allow the action", path)}
		}
		if h.OnAsk == "fail_run" {
			return &targetError{fmt.Errorf("%s onAsk: use deny; Copilot denies an unanswered request and continues the run", path)}
		}
		if filepath.Clean(filepath.FromSlash(h.Path)) == filepath.Join(".github", "hooks") {
			return &targetError{fmt.Errorf("%s path: keep the source outside .github/hooks, where gh factory build publishes it", path)}
		}
		hookDir := filepath.Join(root, filepath.FromSlash(h.Path))
		if err := safeParents(hookDir); err != nil {
			return fmt.Errorf("%s path: %w", path, err)
		}
		if err := s.readHookFiles(hookDir); err != nil {
			return fmt.Errorf("%s path: %w", path, err)
		}
		s.hookDirs = append(s.hookDirs, hookDir)
	}
	return nil
}

// repositoryRoot finds the Git work tree that holds the factory, because
// OFS hook paths are relative to the repository root.
func repositoryRoot(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for d := abs; ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			return d, nil
		}
		if filepath.Dir(d) == d {
			return "", fmt.Errorf("%s: keep the factory in a Git repository; generated repository files are relative to its root", dir)
		}
	}
}

// readHookFiles appends the events of the Copilot hook files directly in
// dir, in file name order. Commands run from the repository root, so scripts
// stay where the source refers to them.
func (s *source) readHookFiles(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	found := false
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%s: expected a regular file, refuse symlinks", path)
		}
		text, err := readText(path)
		if err != nil {
			return err
		}
		events, err := parseHookFile(text)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		for _, e := range events {
			i := slices.IndexFunc(s.hookEvents, func(have hookEvent) bool { return have.name == e.name })
			if i < 0 {
				s.hookEvents = append(s.hookEvents, hookEvent{name: e.name})
				i = len(s.hookEvents) - 1
			}
			s.hookEvents[i].entries = append(s.hookEvents[i].entries, e.entries...)
		}
		found = true
	}
	if !found {
		return fmt.Errorf("%s: add a Copilot hook file (*.json)", dir)
	}
	return nil
}

// parseHookFile rejects what Copilot cloud agent would drop, ignore or
// disable, since an entry that does not run fails silently.
func parseHookFile(text string) ([]hookEvent, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		return nil, fmt.Errorf("expected a JSON object: %w", err)
	}
	var version, disabled any
	json.Unmarshal(doc["version"], &version)
	if version != float64(1) {
		return nil, fmt.Errorf("version: set it to 1")
	}
	if json.Unmarshal(doc["disableAllHooks"], &disabled); disabled == true {
		return nil, fmt.Errorf("disableAllHooks: remove the hook source instead")
	}
	var hooks map[string]json.RawMessage
	if err := json.Unmarshal(doc["hooks"], &hooks); err != nil || hooks == nil {
		return nil, fmt.Errorf("hooks: add an object of hook events")
	}
	var events []hookEvent
	for _, name := range slices.Sorted(maps.Keys(hooks)) {
		if !slices.Contains(cloudEvents, name) {
			return nil, fmt.Errorf("hooks.%s: use an event that Copilot cloud agent runs: %s", name, strings.Join(cloudEvents, ", "))
		}
		var entries []json.RawMessage
		if err := json.Unmarshal(hooks[name], &entries); err != nil || entries == nil {
			return nil, fmt.Errorf("hooks.%s: use a list", name)
		}
		for i, raw := range entries {
			var entry map[string]any
			if json.Unmarshal(raw, &entry) != nil || entry == nil {
				return nil, fmt.Errorf("hooks.%s[%d]: use an object", name, i)
			}
			if err := checkHookEntry(entry); err != nil {
				return nil, fmt.Errorf("hooks.%s[%d].%w", name, i, err)
			}
		}
		events = append(events, hookEvent{name, entries})
	}
	return events, nil
}

// checkHookEntry checks the fields that Copilot cloud agent reads.
func checkHookEntry(m map[string]any) error {
	text := func(key string) (string, error) {
		v, ok := m[key]
		if !ok {
			return "", nil
		}
		s, ok := v.(string)
		if !ok {
			return "", fmt.Errorf("%s: use a string", key)
		}
		return s, nil
	}
	stringValues := func(key string, object bool) error {
		v, ok := m[key]
		if !ok {
			return nil
		}
		var values []any
		if o, ok := v.(map[string]any); ok && object {
			for _, x := range o {
				values = append(values, x)
			}
		} else if a, ok := v.([]any); ok && !object {
			values = a
		} else if object {
			return fmt.Errorf("%s: use an object of strings", key)
		} else {
			return fmt.Errorf("%s: use a list of strings", key)
		}
		for _, x := range values {
			if _, ok := x.(string); !ok {
				return fmt.Errorf("%s: use only strings", key)
			}
		}
		return nil
	}
	for _, key := range []string{"timeoutSec", "timeout"} {
		if v, ok := m[key]; ok {
			if n, ok := v.(float64); !ok || n <= 0 {
				return fmt.Errorf("%s: use a positive number of seconds", key)
			}
		}
	}
	// Copilot's regular expression dialect is undocumented, so check only the type.
	if _, err := text("matcher"); err != nil {
		return err
	}
	kind, present := m["type"]
	if !present {
		kind = "command"
	}
	switch kind {
	case "command":
		if _, ok := m["exec"]; ok {
			return fmt.Errorf("exec: use bash or command; exec runs only in Copilot CLI")
		}
		if _, ok := m["args"]; ok {
			return fmt.Errorf("args: use bash or command; args runs only in Copilot CLI")
		}
		values := map[string]string{}
		for _, key := range []string{"bash", "command", "powershell", "cwd"} {
			s, err := text(key)
			if err != nil {
				return err
			}
			values[key] = s
		}
		// On Linux, an explicit bash takes precedence over command.
		key := "command"
		if _, ok := m["bash"]; ok {
			key = "bash"
		}
		if strings.TrimSpace(values[key]) == "" {
			return fmt.Errorf("%s: set a nonblank bash, or command without bash; Copilot cloud agent runs only those on Linux", key)
		}
		return stringValues("env", true)
	case "http":
		raw, err := text("url")
		if err != nil {
			return err
		}
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" {
			return fmt.Errorf("url: use an https:// URL with a host")
		}
		if p := u.Port(); p != "" {
			if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
				return fmt.Errorf("url: use a port from 1 to 65535")
			}
		}
		if err := stringValues("headers", true); err != nil {
			return err
		}
		return stringValues("allowedEnvVars", false)
	default:
		return fmt.Errorf("type: use command or http")
	}
}

// HooksDir is the default output: .github/hooks in the factory's repository,
// wherever the command runs.
// HasHooks reports whether the factory declares any hook sources.
func (f *Factory) HasHooks() bool { return len(f.source.hookDirs) > 0 }

func (f *Factory) HooksDir() (string, error) {
	root, err := repositoryRoot(f.source.dir)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, ".github", "hooks"), nil
}

// GenerateHooks writes all hook sources into dir/gh-factory.json, which
// Copilot loads for every agent session in the repository. It removes that
// file when the factory declares no hooks and leaves other files unchanged.
func (f *Factory) GenerateHooks(dir string, check bool) error {
	dir = filepath.Clean(dir)
	if err := safeParents(dir); err != nil {
		return err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if slices.Contains(f.source.hookDirs, abs) {
		return fmt.Errorf("%s: choose an output directory other than a hook source", dir)
	}
	path := filepath.Join(dir, hookFile)
	var want []byte
	if len(f.source.hookDirs) > 0 {
		events := map[string][]json.RawMessage{}
		// Copilot rejects the whole file for a null event list, so omit empty events.
		for _, e := range f.source.hookEvents {
			if len(e.entries) > 0 {
				events[e.name] = e.entries
			}
		}
		if want, err = json.MarshalIndent(map[string]any{"version": 1, "hooks": events}, "", "  "); err != nil {
			return err
		}
		want = append(want, '\n')
	}
	info, err := os.Lstat(path)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if exists && !info.Mode().IsRegular() {
		return fmt.Errorf("%s: expected a regular file, refuse symlinks", path)
	}
	var old []byte
	if exists {
		if old, err = os.ReadFile(path); err != nil {
			return err
		}
	}
	switch {
	case want == nil && !exists, want != nil && exists && bytes.Equal(old, want):
		return nil
	case check && want == nil:
		return fmt.Errorf("unexpected %s", path)
	case check && !exists:
		return fmt.Errorf("missing %s", path)
	case check:
		return fmt.Errorf("stale %s", path)
	case want == nil:
		return os.Remove(path)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".gh-factory-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(want)
	err = errors.Join(err, tmp.Chmod(0644), tmp.Close())
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
