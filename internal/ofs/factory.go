package ofs

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/swnger/gh-factory/internal/githubapi"
)

type Factory struct {
	Repo        githubapi.Repo
	Type        string
	Group       *githubapi.GroupSpec
	Automations map[string]githubapi.Spec
	source      *source
	runs        map[string]*run
}

func (f *Factory) Slugs() []string { return slices.Sorted(maps.Keys(f.Automations)) }

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

func ValidSlug(s string) bool { return slugPattern.MatchString(s) && filepath.IsLocal(s) }

var lineEndings = strings.NewReplacer("\r\n", "\n", "\r", "\n")

func NormalizeLineEndings(text string) string { return lineEndings.Replace(text) }

// Frontmatter splits a Markdown source from disk or a Git revision. The
// closing fence may end the file. Preserve all newlines in the prompt body.
func Frontmatter(text string) (header, body string, err error) {
	text = NormalizeLineEndings(strings.TrimPrefix(text, "\uFEFF"))
	if !strings.HasPrefix(text, "---\n") {
		return "", "", errors.New("missing frontmatter")
	}
	header, body, ok := strings.Cut(text[3:]+"\n", "\n---\n")
	if !ok {
		return "", "", errors.New("missing closing frontmatter fence")
	}
	return header, strings.TrimSuffix(body, "\n"), nil
}

func readText(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(b) {
		return "", fmt.Errorf("%s: expected UTF-8", path)
	}
	return NormalizeLineEndings(strings.TrimPrefix(string(b), "\uFEFF")), nil
}

func readDoc(path, kind string, dst any) (string, error) {
	text, err := readText(path)
	if err != nil {
		return "", err
	}
	return parseDoc(path, text, kind, dst)
}

func parseDoc(path, text, kind string, dst any) (string, error) {
	header, body := text, ""
	if strings.HasSuffix(path, ".md") {
		var err error
		header, body, err = Frontmatter(text)
		if err != nil {
			return "", fmt.Errorf("%s: %w", path, err)
		}
		if strings.TrimSpace(header) == "" {
			header = "{}"
		}
	}
	if err := decode([]byte(header), kind, dst); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return body, nil
}

func checkTree(dir string) error {
	return filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s: symlinks are not supported", path)
		}
		if !d.IsDir() && !d.Type().IsRegular() {
			return fmt.Errorf("%s: expected a regular file", path)
		}
		return nil
	})
}

type repository struct {
	githubapi.Repo `yaml:",inline"`
	Forge          string `yaml:"codeForge,omitempty"`
	Deferred       bool   `yaml:"deferred,omitempty"`
}
type manifest struct {
	Version        string `yaml:"schemaVersion"`
	Name           string
	Description    string         `yaml:"description,omitempty"`
	Repos          []repository   `yaml:"repositories"`
	Forges         []string       `yaml:"codeForges,omitempty"`
	Defaults       layer          `yaml:"workerDefaults"`
	Blueprint      *scope         `yaml:"blueprint,omitempty"`
	Hooks          []hookSource   `yaml:"hooks,omitempty"`
	MissionControl MissionControl `yaml:"x-mission-control,omitempty"`
	Copilot        struct {
		Host  string               `yaml:"host,omitempty"`
		Type  string               `yaml:"type"`
		Group *githubapi.GroupSpec `yaml:"group,omitempty"`
		Actor *bool                `yaml:"require_actor_write_permission,omitempty"`
		Scope string               `yaml:"write_scope,omitempty"`
	} `yaml:"x-copilot"`
	Secrets        []string       `yaml:"secrets,omitempty"`
	Servers        map[string]any `yaml:"mcpServers,omitempty"`
	Network        map[string]any `yaml:"networkPolicy,omitempty"`
	Cloud          map[string]any `yaml:"cloudProviders,omitempty"`
	Integrations   []any          `yaml:"integrations,omitempty"`
	ScorerDefaults map[string]any `yaml:"scorerDefaults,omitempty"`
}

type hookSource struct {
	Format     string
	Path       string
	Repository *repository
	Strict     bool
	OnAsk      string `yaml:"onAsk"`
}

type worker struct {
	layer       `yaml:",inline"`
	Description string   `yaml:"description,omitempty"`
	Role        string   `yaml:"workerRole,omitempty"`
	Spawn       []string `yaml:"spawnableBy,omitempty"`
	Body        string   `yaml:"-"`
}
type automation struct {
	layer    `yaml:",inline"`
	Name     string `yaml:"displayName,omitempty"`
	Enabled  *bool  `yaml:"enabled,omitempty"`
	Worker   string `yaml:"worker,omitempty"`
	Stage    string `yaml:"stage,omitempty"`
	Triggers []trigger
	Body     string `yaml:"-"`
}
type source struct {
	manifest
	skills      map[string]map[string]string
	workers     map[string]*worker
	foreman     string
	stages      map[string]*stage
	automations map[string]*automation
	unsupported string
	dir         string
	hookEvents  hookEvents
	hookDirs    []string
}

type targetError struct{ error }

func Load(dir string) (*Factory, error) {
	s, err := readSource(filepath.Clean(dir))
	if err != nil {
		var target *targetError
		if errors.As(err, &target) {
			return nil, fmt.Errorf("target support: %w", err)
		}
		return nil, fmt.Errorf("OFS validity: %w", err)
	}
	f, err := s.compile()
	if err != nil {
		return nil, fmt.Errorf("OFS valid; target support: %w", err)
	}
	return f, nil
}

func workerPath(name string) string     { return "workers/" + name + "/worker.md" }
func automationPath(name string) string { return "automations/" + name + "/automation.md" }
func directories(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "@") {
			return nil, &targetError{fmt.Errorf("%s: remove it; gh-factory does not resolve shared Factory components, so it has nothing to override", filepath.Join(dir, entry.Name()))}
		}
		if !entry.IsDir() || !filepath.IsLocal(entry.Name()) {
			return nil, fmt.Errorf("%s: expected a resource directory for %q", dir, entry.Name())
		}
		names = append(names, entry.Name())
	}
	return names, nil
}

// readSkills reads each shared skill folder whole. Copilot loads repository
// skills by description in every session, so the compiler publishes them
// instead of adding them to prompts.
func readSkills(dir string) (map[string]map[string]string, error) {
	root := filepath.Join(dir, "skills")
	names, err := directories(root)
	if err != nil {
		return nil, err
	}
	result := map[string]map[string]string{}
	for _, name := range names {
		skill := filepath.Join(root, name)
		path := filepath.Join(skill, "SKILL.md")
		text, err := readText(path)
		if err != nil {
			return nil, err
		}
		var header struct{ Name, Description string }
		body, err := parseDoc(path, text, "skill", &header)
		if err != nil {
			return nil, err
		}
		if header.Name != name || strings.TrimSpace(header.Description) == "" || strings.TrimSpace(body) == "" {
			return nil, fmt.Errorf("%s: supply a matching name, description and instructions", path)
		}
		if name == orchestrationSkill {
			return nil, fmt.Errorf("%s: choose another name; the generated orchestration skill uses %s", path, orchestrationSkill)
		}
		files := map[string]string{"SKILL.md": text}
		err = filepath.WalkDir(skill, func(file string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || file == path {
				return err
			}
			rel, err := filepath.Rel(skill, file)
			if err != nil {
				return err
			}
			data, err := os.ReadFile(file)
			files[filepath.ToSlash(rel)] = string(data)
			return err
		})
		if err != nil {
			return nil, err
		}
		result[name] = files
	}
	return result, nil
}

func readSource(dir string) (*source, error) {
	if err := safeParents(dir); err != nil {
		return nil, err
	}
	if err := checkTree(dir); err != nil {
		return nil, err
	}
	s := &source{dir: dir, workers: map[string]*worker{}, stages: map[string]*stage{}, automations: map[string]*automation{}}
	if _, err := readDoc(filepath.Join(dir, "factory.yaml"), "factory", &s.manifest); err != nil {
		return nil, err
	}
	for i, r := range s.Repos {
		if len(s.Forges) > 1 && r.Forge == "" {
			return nil, fmt.Errorf("factory.yaml repositories[%d]: specify codeForge", i)
		}
		if len(s.Forges) == 1 && r.Forge == "" {
			s.Repos[i].Forge = s.Forges[0]
		}
	}
	for _, shared := range []string{"imports", "routers"} {
		if _, err := os.Lstat(filepath.Join(dir, shared)); err == nil {
			return nil, &targetError{fmt.Errorf("%s/: remove it; gh-factory does not resolve shared Factory components, so define the components locally", shared)}
		}
	}
	for _, kind := range []string{"runners", "scorers"} {
		entries, _ := os.ReadDir(filepath.Join(dir, kind))
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), "@") {
				return nil, &targetError{fmt.Errorf("%s/%s: remove it; gh-factory does not resolve shared Factory components, so it has nothing to override", kind, entry.Name())}
			}
		}
	}
	if err := s.readHooks(dir); err != nil {
		return nil, err
	}
	var err error
	if s.skills, err = readSkills(dir); err != nil {
		return nil, err
	}
	names, err := directories(filepath.Join(dir, "workers"))
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		w := &worker{}
		w.Body, err = readDoc(filepath.Join(dir, workerPath(name)), "worker", w)
		if err != nil {
			return nil, err
		}
		if w.Role == "foreman" {
			if s.foreman != "" {
				return nil, fmt.Errorf("%s workerRole: keep exactly one foreman (already in %s)", workerPath(name), workerPath(s.foreman))
			}
			s.foreman = name
		}
		if w.Role == "" {
			w.Role = "custom"
		}
		if _, err := os.Lstat(filepath.Join(dir, "workers", name, "skills")); err == nil {
			return nil, &targetError{fmt.Errorf("workers/%s/skills: Copilot cannot limit a skill to one worker. Put the text in %s, or move the skill to skills/ to offer it to every session", name, workerPath(name))}
		}
		s.workers[name] = w
	}
	if s.foreman == "" {
		return nil, fmt.Errorf("workers/: declare exactly one foreman with workerRole")
	}
	// OFS lets workerDefaults omit both only when every worker selects its own.
	// A selection names a model or a harness type; other harness fields only tune it.
	selects := func(l layer) bool { t, _ := l.Harness["type"].(string); return l.Model != "" || t != "" }
	if !selects(s.Defaults) {
		for _, name := range names {
			if w := s.workers[name]; !selects(w.layer) {
				return nil, fmt.Errorf("%s: set model or harness.type, because factory.yaml workerDefaults selects neither", workerPath(name))
			}
		}
	}
	if err := s.checkLayer(dir, "factory.yaml workerDefaults", s.Defaults); err != nil {
		return nil, err
	}
	for _, name := range names {
		w := s.workers[name]
		if err := s.checkLayer(dir, workerPath(name), w.layer); err != nil {
			return nil, err
		}
		if w.Spawn != nil && s.Blueprint != nil {
			return nil, fmt.Errorf("%s: remove spawnableBy when using a blueprint", workerPath(name))
		}
		for _, ref := range w.Spawn {
			if s.workers[ref] == nil {
				return nil, fmt.Errorf("%s spawnableBy: define worker %q", workerPath(name), ref)
			}
		}
	}
	if b := s.Blueprint; b != nil {
		if b.Worker != s.foreman {
			return nil, fmt.Errorf("factory.yaml blueprint.worker: use the foreman %q", s.foreman)
		}
		if err := s.checkScope(dir, "factory.yaml blueprint", b, nil); err != nil {
			return nil, err
		}
	}
	slugs, err := directories(filepath.Join(dir, "automations"))
	if err != nil {
		return nil, err
	}
	for _, slug := range slugs {
		path := automationPath(slug)
		a := &automation{}
		a.Body, err = readDoc(filepath.Join(dir, path), "automation", a)
		if err != nil {
			return nil, err
		}
		if a.Stage != "" {
			st := s.stages[a.Stage]
			if st == nil {
				return nil, fmt.Errorf("%s stage: declare %q in factory.yaml blueprint.stages", path, a.Stage)
			}
			a.Worker = st.Worker
		} else if a.Worker == "" {
			a.Worker = s.foreman
		}
		if s.workers[a.Worker] == nil {
			return nil, fmt.Errorf("%s worker: define %q", path, a.Worker)
		}
		if err := s.checkLayer(dir, path, a.layer); err != nil {
			return nil, err
		}
		unnamed := false
		for _, t := range a.Triggers {
			if t.Schedule != nil && t.Schedule.Name == "" {
				if unnamed {
					return nil, fmt.Errorf("%s triggers: set schedule.name on additional schedules", path)
				}
				unnamed = true
			}
		}
		s.automations[slug] = a
	}
	// Check the upstream document format even for resources this profile cannot run.
	for _, resource := range []struct{ pattern, kind string }{
		{"runners/*.yaml", "runner"}, {"webhooks/*.yaml", "webhook"}, {"scorers/*/scorer.md", "scorer"},
		{"benchmarks/*/suite.yaml", "benchmark-suite"}, {"benchmarks/*/tasks/*.yaml", "benchmark-task"},
	} {
		files, err := fs.Glob(os.DirFS(dir), resource.pattern)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			if _, err := readDoc(filepath.Join(dir, file), resource.kind, nil); err != nil {
				return nil, err
			}
			s.unsupported = file
		}
	}
	return s, nil
}

func (s *source) checkLayer(dir, path string, l layer) error {
	if l.Runner != "" {
		if !ValidSlug(l.Runner) {
			return fmt.Errorf("%s runner: use a local runner name", path)
		}
		if _, err := os.Stat(filepath.Join(dir, "runners", l.Runner+".yaml")); err != nil {
			return fmt.Errorf("%s runner: %w", path, err)
		}
	}
	for _, ref := range l.Required {
		if err := s.checkRepository(path+" requiredRepos", ref); err != nil {
			return err
		}
	}
	return nil
}

func (s *source) checkRepository(path string, ref repository) error {
	matches := 0
	for _, r := range s.Repos {
		if r.Repo == ref.Repo && (ref.Forge == "" || ref.Forge == r.Forge) {
			matches++
		}
	}
	if matches != 1 {
		return fmt.Errorf("%s: declare %s once in factory.yaml or specify codeForge", path, ref.Repo)
	}
	return nil
}
