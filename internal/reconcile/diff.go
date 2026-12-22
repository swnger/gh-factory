package reconcile

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"github.com/swnger/gh-factory/internal/githubapi"
)

const paidRuns = " (can start paid runs)"

// fingerprint identifies a spec's content, ignoring differences that are not drift.
func fingerprint(s githubapi.Spec) string {
	sum := sha256.Sum256([]byte(show(normalize(s))))
	return hex.EncodeToString(sum[:])
}

// show renders a value as JSON, which also escapes terminal control characters.
func show(v any) string {
	if v == nil || v == "" {
		return "(default)"
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Sprintf("%q", fmt.Sprint(v))
	}
	return strings.TrimSpace(b.String())
}

func describeCreate(slug string, s githubapi.Spec) []string {
	enabled := "enabled: " + show(s.Enabled)
	if s.Enabled {
		enabled += paidRuns
	}
	return []string{
		"name: " + show(s.Name),
		enabled,
		"model: " + show(s.Model) + ", reasoning_effort: " + show(s.Effort),
		"tools: " + cmp.Or(strings.Join(slices.Sorted(slices.Values(s.Tools)), ", "), "(none)"),
		"triggers: " + cmp.Or(strings.Join(slices.Sorted(maps.Keys(s.Triggers)), ", "), "(none)"),
		fmt.Sprintf("prompt: %d lines, see the rendered %s.md", len(promptLines(s.Prompt)), slug),
	}
}

func describeUpdate(old, updated githubapi.Spec) []string {
	a, b := normalize(old), normalize(updated)
	var out []string
	field := func(label string, from, to any) {
		if !reflect.DeepEqual(from, to) {
			out = append(out, label+": "+show(from)+" → "+show(to))
		}
	}
	field("name", a.Name, b.Name)
	field("enabled", a.Enabled, b.Enabled)
	if b.Enabled && !a.Enabled {
		out[len(out)-1] += paidRuns
	}
	field("model", a.Model, b.Model)
	field("reasoning_effort", a.Effort, b.Effort)
	field("require_actor_write_permission", a.ActorWrite, b.ActorWrite)
	field("continuous_history", a.History, b.History)
	for _, tool := range a.Tools {
		if !slices.Contains(b.Tools, tool) {
			out = append(out, "tools: - "+show(tool))
		}
	}
	for _, tool := range b.Tools {
		if !slices.Contains(a.Tools, tool) {
			out = append(out, "tools: + "+show(tool))
		}
	}
	for _, event := range sortedKeys(a.Triggers, b.Triggers) {
		from, had := a.Triggers[event]
		to, has := b.Triggers[event]
		switch {
		case !has:
			out = append(out, "triggers: - "+show(event)+" "+show(from))
		case !had:
			out = append(out, "triggers: + "+show(event)+" "+show(to))
		default:
			for _, key := range sortedKeys(from, to) {
				field("triggers."+event+"."+key, from[key], to[key])
			}
		}
	}
	if a.Prompt != b.Prompt {
		lines, added, removed := lineDiff(promptLines(a.Prompt), promptLines(b.Prompt))
		out = append(out, fmt.Sprintf("prompt: %d lines added, %d removed", added, removed))
		out = append(out, lines...)
	}
	return out
}

func sortedKeys[V any](a, b map[string]V) []string {
	keys := slices.AppendSeq(slices.Collect(maps.Keys(a)), maps.Keys(b))
	slices.Sort(keys)
	return slices.Compact(keys)
}

func promptLines(s string) []string { return strings.Split(strings.TrimSuffix(s, "\n"), "\n") }

// lineDiff returns only the changed lines, from a longest common subsequence.
func lineDiff(a, b []string) (out []string, added, removed int) {
	common := make([][]int, len(a)+1)
	for i := range common {
		common[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	for i, j := 0, 0; i < len(a) || j < len(b); {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			i, j = i+1, j+1
		case j == len(b) || i < len(a) && common[i+1][j] >= common[i][j+1]:
			out, i, removed = append(out, "  - "+printable(a[i])), i+1, removed+1
		default:
			out, j, added = append(out, "  + "+printable(b[j])), j+1, added+1
		}
	}
	return out, added, removed
}

// Prompts edited on GitHub reach the terminal, so replace control characters.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\t' && unicode.IsControl(r) {
			return unicode.ReplacementChar
		}
		return r
	}, s)
}
