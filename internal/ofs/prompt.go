package ofs

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

func gateText(g named[gate]) string {
	when := g.Value.When
	if when == "" {
		when = "Always."
	}
	return fmt.Sprintf("Gate %s. %s\n\nAsk the maintainer. %s\n\nRequired answer. %s", g.Name, when, g.Value.Prompt, g.Value.Outputs)
}

const decisionRule = "Evaluate conditions in order. Use the first match only. If evidence is missing or no condition matches, stop and ask for clarification."
const entryRule = "On every entry, including a manual run, check the inputs and current authority. Read the issue or PR head again before each write. Reuse an existing handoff. Never toggle a label to retry. On failure, report the last confirmed write and the missing step."
const approvalRule = "Require a real label event from a human maintainer with write access. Verify that the same actor explicitly approved the current proposal in a linked comment. Match exactly one applicable decision below. A manual run or a label alone cannot authorize action. For missing, stale or rejected approval, changed requirements or open questions, stop and request a new decision. Check again before publication."

func (f *Factory) prompt(r *run) (string, error) {
	w := f.source.workers[r.Worker]
	var parts []string
	if text := w.instructions(); strings.TrimSpace(text) != "" {
		parts = append(parts, text)
	}
	if strings.TrimSpace(r.Body) != "" {
		parts = append(parts, r.Body)
	}
	if st := f.source.stages[r.Stage]; st != nil {
		parts = append(parts, "Stage "+r.Stage+" in "+f.Repo.String()+". "+entryRule)
		for _, e := range f.source.Blueprint.Start.To {
			if e.Stage == r.Stage {
				parts = append(parts, "For initial intake, follow these entry decisions. "+decisionRule+"\n"+startText(f.source.Blueprint))
				break
			}
		}
		if st.Inputs != "" {
			parts = append(parts, "Required inputs. "+st.Inputs)
		}
		if len(r.approvals) > 0 {
			parts = append(parts, approvalRule, strings.Join(r.approvals, "\n\n"))
		}
		for i, t := range r.Triggers {
			ent := entry{r, t, i}
			if ent.label() != "" {
				parts = append(parts, fmt.Sprintf("For %s, verify that %q is still present.", t.Event, ent.label()))
			}
		}
		parts = append(parts, st.Procedure)
		if st.Outputs != "" {
			parts = append(parts, "Required outputs. "+st.Outputs)
		}
		for _, g := range st.Gates {
			parts = append(parts, gateText(g), "When this gate opens, publish the question with the proposal. Stop for a human response. Do not advance on a missing, stale or rejected answer.")
		}
		parts = append(parts, decisionRule+"\n"+strings.Join(r.routes, "\n"))
	}
	text := strings.Join(parts, "\n\n")
	if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > 10000 {
		return "", fmt.Errorf("%s prompt (worker %s, stage %s): supply a nonblank composed prompt of at most 10000 characters", automationPath(r.slug), r.Worker, r.Stage)
	}
	return text, nil
}
func startText(b *scope) string {
	var lines []string
	for i, e := range b.Start.To {
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, strings.TrimSpace(e.When+" Enter "+e.Stage+".")))
	}
	return strings.Join(lines, "\n")
}
