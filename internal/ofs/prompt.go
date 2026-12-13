package ofs

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

func gateText(g named[gate]) string {
	text := "Approval " + g.Name
	if g.Value.When != "" {
		text += ", needed when: " + g.Value.When
	} else {
		text += "."
	}
	return fmt.Sprintf("%s Question for the maintainer: \"%s\" Expected answer: %s", text, g.Value.Prompt, g.Value.Outputs)
}

// foreman describes the same transition to the Foreman, which only watches it.
func (rt route) foreman(from string) string {
	switch {
	case rt.stage == "end":
		return "The path ends."
	case rt.approval != nil:
		return fmt.Sprintf("A maintainer answers %s and, if they approve, adds %q to start %s. Never add this label for them.", rt.approval.Name, rt.label, rt.stage)
	}
	return fmt.Sprintf("The %s session adds %q to start %s.", from, rt.label, rt.stage)
}

// nextText lists transitions in source order. One unconditional transition
// needs no ordering rule.
func nextText(routes []route, lead string, describe func(route) string) string {
	if len(routes) == 1 && routes[0].when == "" {
		return "Next: " + describe(routes[0])
	}
	lines := []string{lead}
	for i, rt := range routes {
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, strings.TrimSpace(rt.when+" "+describe(rt))))
	}
	return strings.Join(lines, "\n")
}

// The prompt joins the source files in a fixed order and adds no text, so the
// files show everything a session reads.
func (f *Factory) prompt(r *run) (string, error) {
	var parts []string
	texts := []string{f.source.workers[r.Worker].instructions(), r.Body}
	if st := f.source.stages[r.Stage]; st != nil {
		texts = append(texts, st.Procedure)
	}
	for _, text := range texts {
		if strings.TrimSpace(text) != "" {
			parts = append(parts, text)
		}
	}
	text := strings.Join(parts, "\n\n")
	if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > 10000 {
		return "", fmt.Errorf("%s prompt (worker %s, stage %s): supply a nonblank composed prompt of at most 10000 characters", automationPath(r.slug), r.Worker, r.Stage)
	}
	return text, nil
}

func startText(b *scope) string {
	if len(b.Start.To) == 1 && b.Start.To[0].When == "" {
		return "New work starts at " + b.Start.To[0].Stage + "."
	}
	lines := []string{"New work starts at the first stage whose condition matches:"}
	for i, e := range b.Start.To {
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, strings.TrimSpace(e.When+" Start at "+e.Stage+".")))
	}
	return strings.Join(lines, "\n")
}
