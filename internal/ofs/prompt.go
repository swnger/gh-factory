package ofs

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// The prompt joins the source files in a fixed order and adds no text, so the
// files show everything a session reads.
func (f *Factory) prompt(r *run) (string, error) {
	var parts []string
	texts := []string{strings.TrimSpace(f.source.workers[r.Worker].Body), r.Body}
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
