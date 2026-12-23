package ofs

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStarterGeneratedFilesAreCurrent(t *testing.T) {
	f, err := Load("../../examples/starter-factory")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateSkills("../../.github/skills", true); err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateAutomations(true); err != nil {
		t.Fatal(err)
	}
}

func TestSkillsSafetyAndDrift(t *testing.T) {
	dir := fixtureCopy(t)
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
	if _, err := os.Stat(filepath.Join(root, orchestrationSkill)); !os.IsNotExist(err) {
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
	if data, _ := os.ReadFile(filepath.Join(root, "build", "SKILL.md")); string(data) != "---\nname: build\ndescription: How to build offline.\n---\n"+markerFrom+f.path()+markerEnd+"Run the build.\n" {
		t.Fatalf("unexpected published skill %q", data)
	}
	files, err := os.ReadDir(filepath.Join(root, orchestrationSkill))
	if err != nil || len(files) != 1 || files[0].Name() != "SKILL.md" {
		t.Fatalf("expected only factory-orchestration/SKILL.md, got %v: %v", files, err)
	}
	data, err := os.ReadFile(filepath.Join(root, orchestrationSkill, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	skill := string(data)
	if strings.Contains(skill, "private-lock-id") || strings.Contains(skill, dir) || strings.Contains(skill, "Run the build.") {
		t.Fatal("unrelated data in factory-orchestration/SKILL.md")
	}
	if !strings.HasPrefix(skill, "---\nname: factory-orchestration\ndescription: ") || !strings.Contains(skill, "\n---\n"+markerFrom+f.path()+markerEnd) {
		t.Fatal("frontmatter must precede ownership")
	}
	// Older releases bundled the manifest and automation definitions.
	put(t, root, "factory-orchestration/SKILL.md", skill+"stale")
	put(t, root, "factory-orchestration/factory.yaml", "old")
	put(t, root, "factory-orchestration/automations/spec/automation.md", "old")
	if err := os.RemoveAll(filepath.Join(dir, "skills", "build")); err != nil {
		t.Fatal(err)
	}
	if f, err = Load(dir); err != nil {
		t.Fatal(err)
	}
	obsolete := []string{filepath.Join(root, orchestrationSkill, "automations"), filepath.Join(root, orchestrationSkill, "factory.yaml"), filepath.Join(root, "build")}
	err = f.GenerateSkills(root, true)
	if err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("expected stale skill, got %v", err)
	}
	for _, path := range obsolete {
		if !strings.Contains(err.Error(), "unexpected "+path) {
			t.Fatalf("expected unexpected %s, got %v", path, err)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(root, orchestrationSkill, "SKILL.md")); string(data) != skill+"stale" {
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
	f, err := Load(fixtureCopy(t))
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
	if err := os.MkdirAll(filepath.Join(dest, orchestrationSkill), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(dest, orchestrationSkill, "SKILL.md")); err != nil {
		t.Skip(err)
	}
	if err := f.GenerateSkills(dest, false); err == nil {
		t.Fatal("followed output symlink")
	}
	if files, err := os.ReadDir(filepath.Join(dest, orchestrationSkill)); err != nil || len(files) != 1 {
		t.Fatal("partial output")
	}
}

func TestOrchestrationSkillReplacesGeneratedForeman(t *testing.T) {
	f, err := Load(fixtureCopy(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, generated := range []bool{true, false} {
		t.Run(fmt.Sprintf("generated=%t", generated), func(t *testing.T) {
			root := t.TempDir()
			old := "---\nname: foreman\ndescription: Old skill.\n---\n"
			if generated {
				old += markerFrom + f.path() + markerEnd
			}
			old += "Instructions.\n"
			put(t, root, "foreman/SKILL.md", old)
			if err := f.GenerateSkills(root, false); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(root, orchestrationSkill, "SKILL.md")); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(root, "foreman", "SKILL.md"))
			if generated && !os.IsNotExist(err) {
				t.Fatalf("generated old skill remains: %v", err)
			}
			if !generated && (err != nil || string(data) != old) {
				t.Fatalf("handwritten old skill changed: %v", err)
			}
		})
	}
}

func TestGenerateRefusesUnsafeOutputsBeforeWriting(t *testing.T) {
	for _, tc := range []struct{ kind, path string }{
		{"symlink", "skills/factory-orchestration/link"},
		{"handwritten", "skills/factory-orchestration"},
		{"symlink", "hooks/gh-factory.json"},
		{"directory", "hooks/gh-factory.json"},
	} {
		t.Run(tc.kind+"/"+tc.path, func(t *testing.T) {
			dir := fixtureCopy(t)
			put(t, dir, ".git", "worktree")
			f, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.Generate(false); err != nil {
				t.Fatal(err)
			}
			put(t, dir, "rendered/alpha.md", renderedPrefix+" stale")
			put(t, dir, ".github/skills/factory-orchestration/old.md", "obsolete")
			path := filepath.Join(dir, ".github", tc.path)
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				t.Fatal(err)
			}
			switch tc.kind {
			case "handwritten":
				put(t, path, "SKILL.md", "mine")
			case "directory":
				if err := os.Mkdir(path, 0755); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Symlink("missing", path); err != nil {
					t.Skip(err)
				}
			}
			if _, err := f.Generate(false); err == nil || !strings.Contains(err.Error(), path) {
				t.Fatalf("expected a refusal for %s, got %v", path, err)
			}
			for path, want := range map[string]string{"rendered/alpha.md": renderedPrefix + " stale", ".github/skills/factory-orchestration/old.md": "obsolete"} {
				if b, err := os.ReadFile(filepath.Join(dir, path)); err != nil || string(b) != want {
					t.Errorf("partial generation changed %s", path)
				}
			}
		})
	}
}

func TestForemanNeedsDescription(t *testing.T) {
	dir := fixtureCopy(t)
	replace(t, dir, workerPath("lead"), "description:", "x-note:")
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateSkills(t.TempDir(), false); err == nil || !strings.Contains(err.Error(), "description") {
		t.Fatalf("expected a missing description, got %v", err)
	}
}

func TestRenderedAutomationDrift(t *testing.T) {
	dir := fixtureCopy(t)
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateAutomations(false); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "rendered")
	alpha, retired := filepath.Join(out, "alpha.md"), filepath.Join(out, "retired.md")
	old, err := os.ReadFile(alpha)
	if err != nil {
		t.Fatal(err)
	}
	put(t, out, "retired.md", string(old))
	put(t, out, "notes.md", "handwritten")
	replace(t, dir, workerPath("a"), "Worker A.", "Changed worker.")
	f, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	err = f.GenerateAutomations(true)
	for _, want := range []string{"stale " + alpha, "unexpected " + retired} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("want %q, got %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "beta.md") || strings.Contains(err.Error(), "notes.md") {
		t.Fatalf("only the changed and retired automations differ: %v", err)
	}
	if err := f.GenerateAutomations(false); err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateAutomations(true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(alpha)
	if err != nil {
		t.Fatal(err)
	}
	header, prompt, _ := strings.Cut(string(data), "\n---\n")
	if prompt != f.Automations["alpha"].Prompt || !strings.Contains(prompt, "Changed worker.") {
		t.Fatal("rendered prompt differs from the deployed prompt")
	}
	for _, want := range []string{"name: Alpha", "type: shared", "enabled: true", "  - github/issue_read", "example"} {
		if !strings.Contains(header, want) {
			t.Fatalf("missing setting %q in\n%s", want, header)
		}
	}
	if _, err := os.Stat(retired); !os.IsNotExist(err) {
		t.Fatal("kept a missing automation")
	}
	put(t, out, "alpha.md", "handwritten")
	if err := f.GenerateAutomations(false); err == nil || !strings.Contains(err.Error(), "did not generate") {
		t.Fatalf("expected user file protection, got %v", err)
	}
	for _, name := range []string{"notes.md", "alpha.md"} {
		if data, _ := os.ReadFile(filepath.Join(out, name)); string(data) != "handwritten" {
			t.Fatal("changed a handwritten file", name)
		}
	}
}

// hookFactory places a minimal factory at repo/factory with hooks in repo/guard.
func hookFactory(t *testing.T, hooks string) (repo, dir string) {
	t.Helper()
	return hookFactoryIn(t, t.TempDir(), hooks)
}

func hookFactoryIn(t *testing.T, repo, hooks string) (string, string) {
	t.Helper()
	dir := filepath.Join(repo, "factory")
	minimal(t, dir)
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "automations/hello/automation.md", "---\ntriggers: [{provider: github, event: manual}]\n---\nPrompt")
	data, err := os.ReadFile(filepath.Join(dir, "factory.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, "factory.yaml", string(data)+hooks)
	return repo, dir
}

const guardHook = `{"version": 1, "hooks": {"preToolUse": [{"type": "command", "bash": "guard/deny.sh", "timeoutSec": 10}]}}`

func TestHooksPublishInDeclaredOrder(t *testing.T) {
	// Eleven sources make 1, 10, 11, 2 sort differently from the declared order.
	var sources strings.Builder
	sources.WriteString("hooks:\n")
	repo := t.TempDir()
	for i := 1; i <= 11; i++ {
		fmt.Fprintf(&sources, "  - {format: copilot, path: s%d, repository: {owner: o, name: r}}\n", i)
		put(t, repo, fmt.Sprintf("s%d/a.json", i), fmt.Sprintf(`{"version": 1, "hooks": {"sessionStart": [{"bash": "echo %d"}]}}`, i))
	}
	put(t, repo, "s1/b.json", `{"version": 1, "hooks": {"sessionStart": [{"command": "echo 1b"}], "preToolUse": [{"type": "http", "url": "https://audit.example/pre"}]}}`)
	repo, dir := hookFactoryIn(t, repo, sources.String())
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.HooksDir()
	if err != nil || out != filepath.Join(repo, ".github", "hooks") {
		t.Fatalf("expected the factory repository's .github/hooks, got %q %v", out, err)
	}
	// Files the generator did not write stay, whatever their names.
	put(t, out, "gh-factory-handwritten.json", "handwritten")
	if err := os.MkdirAll(filepath.Join(out, "gh-factory-config.json"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateHooks(out, true); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected a missing file, got %v", err)
	}
	if err := f.GenerateHooks(out, false); err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateHooks(out, true); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Version int
		Hooks   map[string][]map[string]string
	}
	data, _ := os.ReadFile(filepath.Join(out, "gh-factory.json"))
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, e := range got.Hooks["sessionStart"] {
		order = append(order, e["bash"]+e["command"])
	}
	if want := "echo 1,echo 1b,echo 2,echo 3,echo 4,echo 5,echo 6,echo 7,echo 8,echo 9,echo 10,echo 11"; got.Version != 1 || strings.Join(order, ",") != want ||
		len(got.Hooks["preToolUse"]) != 1 || got.Hooks["preToolUse"][0]["url"] != "https://audit.example/pre" {
		t.Fatalf("expected the sources in declared order, got %s", data)
	}
	// Removing the sources removes only the generated file.
	put(t, dir, "factory.yaml", "schemaVersion: '0.2.0'\nname: Demo\nrepositories: [{owner: o, name: r}]\nworkerDefaults: {model: one}\n")
	if f, err = Load(dir); err != nil {
		t.Fatal(err)
	}
	if err := f.GenerateHooks(out, true); err == nil || !strings.Contains(err.Error(), "unexpected") {
		t.Fatalf("expected an unexpected file, got %v", err)
	}
	if err := f.GenerateHooks(out, false); err != nil {
		t.Fatal(err)
	}
	files, _ := os.ReadDir(out)
	if len(files) != 2 || files[0].Name() != "gh-factory-config.json" || files[1].Name() != "gh-factory-handwritten.json" {
		t.Fatalf("expected only the files the generator did not write, got %v", files)
	}
}

func TestRejectUnsupportedOFS02(t *testing.T) {
	const source = "hooks: [{format: copilot, path: guard, repository: {owner: o, name: r}%s}]\n"
	plain := strings.ReplaceAll(source, "%s", "")
	entry := func(event, fields string) string {
		return `{"version": 1, "hooks": {"` + event + `": [{` + fields + `}]}}`
	}
	for _, tt := range []struct{ name, factory, path, text, want string }{
		{"version 0.1", "", "factory.yaml", "schemaVersion: '0.1'\nname: Demo\nrepositories: [{owner: o, name: r}]\nworkerDefaults: {model: one}\n", `supports only OFS "0.2.0"`},
		{"strict", strings.ReplaceAll(source, "%s", ", strict: true"), "", "", "strict: remove it"},
		{"fail run", strings.ReplaceAll(source, "%s", ", onAsk: fail_run"), "", "", "onAsk: use deny"},
		{"cursor format", "hooks: [{format: cursor, path: guard, repository: {owner: o, name: r}}]\n", "", "", "format: use copilot"},
		{"runner path", "hooks: [{format: copilot, path: /opt/hooks}]\n", "", "", "set repository"},
		{"other repository", "hooks: [{format: copilot, path: guard, repository: {owner: o, name: other}}]\n", "", "", "declare o/other once"},
		{"parent path", "hooks: [{format: copilot, path: ../guard, repository: {owner: o, name: r}}]\n", "", "", "no .. segment"},
		{"inner parent path", "hooks: [{format: copilot, path: temp/../guard, repository: {owner: o, name: r}}]\n", "", "", "no .. segment"},
		{"publish directory", "hooks: [{format: copilot, path: .github/hooks, repository: {owner: o, name: r}}]\n", "", "", "outside .github/hooks"},
		{"symlinked source", "hooks: [{format: copilot, path: linked, repository: {owner: o, name: r}}]\n", "", "", "symlink"},
		{"untyped http", plain, "../guard/protect.json", entry("preToolUse", `"url": "https://audit.example"`), "command: set a nonblank bash"},
		{"windows only", plain, "../guard/protect.json", entry("preToolUse", `"type": "command", "powershell": "x"`), "set a nonblank bash"},
		{"cli exec", plain, "../guard/protect.json", entry("preToolUse", `"exec": "x", "bash": "x"`), "exec runs only in Copilot CLI"},
		{"timeout text", plain, "../guard/protect.json", entry("preToolUse", `"bash": "x", "timeoutSec": "fast"`), "timeoutSec"},
		{"env flag", plain, "../guard/protect.json", entry("preToolUse", `"bash": "x", "env": true`), "env: use an object"},
		{"numeric matcher", plain, "../guard/protect.json", entry("preToolUse", `"bash": "x", "matcher": 3`), "matcher: use a string"},
		{"blank bash", plain, "../guard/protect.json", entry("preToolUse", `"bash": "  "`), "bash: set a nonblank bash"},
		{"blank bash shadows command", plain, "../guard/protect.json", entry("preToolUse", `"bash": "  ", "command": "echo ok"`), "bash: set a nonblank bash"},
		{"blank command", plain, "../guard/protect.json", entry("preToolUse", `"command": " "`), "command: set a nonblank bash"},
		{"null type", plain, "../guard/protect.json", entry("preToolUse", `"type": null, "bash": "x"`), "type: use command or http"},
		{"port without host", plain, "../guard/protect.json", entry("sessionEnd", `"type": "http", "url": "https://:443/test"`), "with a host"},
		{"port out of range", plain, "../guard/protect.json", entry("sessionEnd", `"type": "http", "url": "https://a.example:99999/"`), "port from 1 to 65535"},
		{"url without host", plain, "../guard/protect.json", entry("sessionEnd", `"type": "http", "url": "https://"`), "with a host"},
		{"numeric headers", plain, "../guard/protect.json", entry("sessionEnd", `"type": "http", "url": "https://a.example", "headers": 12`), "headers"},
		{"permission request", plain, "../guard/protect.json", entry("permissionRequest", `"bash": "x"`), "hooks.permissionRequest: use an event"},
		{"notification", plain, "../guard/protect.json", entry("notification", `"bash": "x"`), "hooks.notification: use an event"},
		{"pascal case", plain, "../guard/protect.json", entry("PreToolUse", `"bash": "x"`), "hooks.PreToolUse: use an event"},
		{"disabled file", plain, "../guard/protect.json", `{"version": 1, "disableAllHooks": true, "hooks": {}}`, "disableAllHooks"},
		{"default hooks", "", "factory.yaml", "schemaVersion: '0.2.0'\nname: Demo\nrepositories: [{owner: o, name: r}]\nworkerDefaults: {model: one, hooks: [{format: copilot, path: guard}]}\n", "workerDefaults.hooks"},
		{"worker hooks", "", "workers/lead/worker.md", "---\nworkerRole: foreman\nhooks: [{format: copilot, path: guard}]\n---\n", "use the top-level hooks list"},
		{"agentDefaults", "", "factory.yaml", "schemaVersion: '0.2.0'\nname: Demo\nrepositories: [{owner: o, name: r}]\nagentDefaults: {model: one}\n", "rename it to workerDefaults"},
		{"worker without model", "", "factory.yaml", "schemaVersion: '0.2.0'\nname: Demo\nrepositories: [{owner: o, name: r}]\nworkerDefaults: {}\n", "workers/lead/worker.md: set model or harness"},
		{"worker with only auth", "", "factory.yaml", "schemaVersion: '0.2.0'\nname: Demo\nrepositories: [{owner: o, name: r}]\nworkerDefaults: {}\n", "workers/lead/worker.md: set model or harness"},
		{"worker with only reasoning", "", "factory.yaml", "schemaVersion: '0.2.0'\nname: Demo\nrepositories: [{owner: o, name: r}]\nworkerDefaults: {}\n", "workers/lead/worker.md: set model or harness"},
		{"skill override", "", "skills/@local/SKILL.md", "---\nname: '@local'\ndescription: d\n---\nx", "nothing to override"},
		{"router model", "", "workers/lead/worker.md", "---\nworkerRole: foreman\nmodel: router:ci/team\n---\n", "model: remove it"},
		{"factory extends", "extends: acme/base\n", "", "", "extends: remove it"},
		{"worker extends", "", "workers/lead/worker.md", "---\nworkerRole: foreman\nextends: acme/lead\n---\n", "extends: remove it"},
		{"automation extends", "", "automations/hello/automation.md", "---\nextends: acme/hello\n---\nPrompt", "extends: remove it"},
		{"stage extends", "blueprint: {worker: lead, start: {to: work}, stages: {work: {extends: acme/flow, to: end}}}\n", "", "", "blueprint.stages.work.extends"},
		{"imports", "", "imports/acme.yaml", "source: acme/shared\n", "imports/: remove it"},
		{"routers", "", "routers/@acme/fast.yaml", "{}\n", "routers/: remove it"},
		{"worker override", "", "workers/@acme/lead/worker.md", "---\n---\n", "nothing to override"},
		{"runner override", "", "runners/@acme/linux.yaml", "{}\n", "runners/@acme: remove it"},
		{"scorer override", "", "scorers/@acme/quality/scorer.md", "---\n---\nRubric", "scorers/@acme: remove it"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo, dir := hookFactory(t, tt.factory)
			put(t, repo, "guard/protect.json", guardHook)
			if strings.Contains(tt.factory, "path: linked") {
				if err := os.Symlink(filepath.Join(repo, "guard"), filepath.Join(repo, "linked")); err != nil {
					t.Skip(err)
				}
			}
			if harness, ok := map[string]string{"worker with only reasoning": "{reasoningLevel: high}", "worker with only auth": "{auth: null}"}[tt.name]; ok {
				// The automation's model must not hide the worker's missing selection.
				put(t, dir, "workers/lead/worker.md", "---\nworkerRole: foreman\nharness: "+harness+"\n---\n")
				put(t, dir, "automations/hello/automation.md", "---\nmodel: override\ntriggers: [{provider: github, event: manual}]\n---\nPrompt")
			}
			if tt.path != "" {
				put(t, dir, tt.path, tt.text)
			}
			if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("want %q, got %v", tt.want, err)
			}
		})
	}
}

// The generated file must pass the same checks as a source, including
// events whose list is empty, which Copilot rejects as null.
func TestHooksRoundTrip(t *testing.T) {
	repo, dir := hookFactory(t, "hooks: [{format: copilot, path: guard, repository: {owner: o, name: r}}]\n")
	put(t, repo, "guard/protect.json", `{"version": 1, "hooks": {"sessionStart": [], "preToolUse": [`+
		`{"bash": "guard/deny.sh", "matcher": "(?!bash).*", "env": {"MODE": "strict"}}, {"command": "true", "matcher": "(?i)edit"}]}}`)
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(repo, ".github", "hooks")
	if err := f.GenerateHooks(out, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "gh-factory.json"))
	if err != nil {
		t.Fatal(err)
	}
	events, err := parseHookFile(string(data))
	if err != nil || len(events) != 1 || len(events["preToolUse"]) != 2 {
		t.Fatalf("generated file must parse as a source with only non-empty events: %v %s", err, data)
	}
}
