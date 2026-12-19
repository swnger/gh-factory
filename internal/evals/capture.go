package evals

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/swnger/gh-factory/internal/githubapi"
)

type Document struct {
	ID          int64
	Title, Body string
	URL         string    `json:"html_url"`
	Created     time.Time `json:"created_at"`
	Updated     time.Time `json:"updated_at"`
	User        struct{ Login string }
}

type Attempt struct {
	ID, Task, Automation, State, Model, Prompt string
	Trigger                                    string
	Start                                      time.Time `json:"created_at"`
	End                                        time.Time `json:"completed_at"`
	Usage                                      *struct {
		Amount int64
		Type   string
	}
	Report *Document
	Log    string
}

type Run struct {
	ID, Repo        string
	Issue, PR       int
	Source, Pull    Document
	Captured        time.Time
	Attempts        []Attempt
	Comments        []Document
	Events, Commits []json.RawMessage
	Warnings        []string
}

type task struct {
	ID, Name  string
	Sessions  []Attempt
	Count     int `json:"session_count"`
	Artifacts []struct {
		Type string
		Data struct{ ID int64 }
	}
}

func get(ctx context.Context, host, path string, dest any, pages bool) error {
	args := []string{"api", "--hostname", host, "--method", "GET", "-H", "X-GitHub-Api-Version: " + githubapi.Version, path}
	if pages {
		args = append(args, "--paginate", "--slurp")
	}
	b, err := exec.CommandContext(ctx, "gh", args...).Output()
	if err != nil {
		return fmt.Errorf("GET %s on %s: %w (check gh login and read access)", path, host, err)
	}
	return json.Unmarshal(b, dest)
}

func pages[T any](ctx context.Context, host, path string) ([]T, error) {
	var data [][]T
	if err := get(ctx, host, path+"?per_page=100", &data, true); err != nil {
		return nil, err
	}
	return slices.Concat(data...), nil
}

var triggered = regexp.MustCompile(`^Running automation "([^"]+)" for (?:new comment on |new |updated )?(issue|pull request) #([0-9]+)$`)
var reportSHA = regexp.MustCompile(` [0-9a-f]{40}$`)

func (r Run) match(t task) string {
	m := triggered.FindStringSubmatch(t.Name)
	if m == nil {
		return ""
	}
	if m[2] == "issue" && m[3] == strconv.Itoa(r.Issue) {
		return m[1]
	}
	if r.PR > 0 && m[2] == "pull request" && m[3] == strconv.Itoa(r.PR) {
		for _, a := range t.Artifacts {
			if a.Type == "pull" && a.Data.ID != r.Pull.ID {
				return ""
			}
		}
		return m[1]
	}
	return ""
}

// Never choose the nearest comment: overlapping sessions and edited reports
// do not establish which worker produced an answer.
func (r *Run) linkReports() {
	candidates := map[int][]*Document{}
	uses := map[int64]int{}
	for i, a := range r.Attempts {
		thread := r.Source.URL
		if strings.Contains(a.Trigger, "pull request #") {
			thread = r.Pull.URL
		}
		want := strings.Replace(a.Automation, " / ", " ", 1)
		switch want {
		case "Factory Autofix":
			want = "Factory revision"
		case "Factory Specification":
			want = "Factory spec"
		case "Factory Verification":
			want = "Factory verify"
		}
		for j := range r.Comments {
			c := &r.Comments[j]
			if c.User.Login != "Copilot" || !strings.HasPrefix(c.URL, thread+"#issuecomment-") {
				continue
			}
			if c.Created.Before(a.Start) || c.Created.After(a.End) || !c.Updated.Equal(c.Created) {
				continue
			}
			title, _, _ := strings.Cut(c.Body, "\n")
			title = reportSHA.ReplaceAllString(strings.TrimSpace(strings.TrimLeft(title, "#")), "")
			if strings.EqualFold(title, want) {
				candidates[i] = append(candidates[i], c)
				uses[c.ID]++
			}
		}
	}
	for i, cs := range candidates {
		if len(cs) == 1 && uses[cs[0].ID] == 1 {
			r.Attempts[i].Report = cs[0]
		}
	}
}

func capture(ctx context.Context, repo githubapi.Repo, issue, pr int, logs bool) (Run, error) {
	r := Run{Repo: repo.String(), Issue: issue, PR: pr, ID: strconv.Itoa(issue), Captured: time.Now().UTC()}
	host := repo.Hostname()
	rest := "repos/" + repo.FullName() + "/"
	web := "https://" + repo.Qualified()
	if err := get(ctx, host, rest+"issues/"+strconv.Itoa(issue), &r.Source, false); err != nil {
		return r, err
	}
	if !strings.EqualFold(r.Source.URL, web+"/issues/"+strconv.Itoa(issue)) {
		return r, fmt.Errorf("expected an issue in %s for --issue %d", repo, issue)
	}
	if pr > 0 {
		path := rest + "pulls/" + strconv.Itoa(pr)
		if err := get(ctx, host, path, &r.Pull, false); err != nil {
			return r, err
		}
		if !strings.EqualFold(r.Pull.URL, web+"/pull/"+strconv.Itoa(pr)) {
			return r, fmt.Errorf("expected a pull request in %s for --pr %d", repo, pr)
		}
		var err error
		r.Commits, err = pages[json.RawMessage](ctx, host, path+"/commits")
		if err != nil {
			r.Warnings = append(r.Warnings, "PR commits unavailable")
		}
	}
	for _, n := range []int{issue, pr} {
		if n == 0 {
			continue
		}
		path := rest + "issues/" + strconv.Itoa(n)
		comments, err := pages[Document](ctx, host, path+"/comments")
		if err != nil {
			return r, err
		}
		r.Comments = append(r.Comments, comments...)
		events, err := pages[json.RawMessage](ctx, host, path+"/events")
		if err != nil {
			r.Warnings = append(r.Warnings, fmt.Sprintf("Events unavailable for #%d", n))
		}
		r.Events = append(r.Events, events...)
	}
	path := "agents/" + rest + "tasks"
	var batches []struct{ Tasks []task }
	if err := get(ctx, host, path+"?per_page=100", &batches, true); err != nil {
		return r, err
	}
	seen := map[string]bool{}
	for _, batch := range batches {
		for _, t := range batch.Tasks {
			label := r.match(t)
			if label == "" {
				continue
			}
			var detail task
			if err := get(ctx, host, path+"/"+t.ID, &detail, false); err != nil {
				return r, err
			}
			if detail.ID != t.ID || len(detail.Sessions) != detail.Count || r.match(detail) != label {
				return r, fmt.Errorf("incomplete task %s", t.ID)
			}
			for _, a := range detail.Sessions {
				if a.ID == "" || seen[a.ID] {
					return r, fmt.Errorf("missing or repeated session ID")
				}
				seen[a.ID] = true
				a.Task = t.ID
				a.Trigger = t.Name
				a.Automation = label
				if logs {
					b, err := exec.CommandContext(ctx, "gh", "agent-task", "view", a.ID, "--log", "-R", repo.Qualified()).Output()
					if err != nil {
						r.Warnings = append(r.Warnings, "No log for "+a.ID)
					} else {
						a.Log = string(b)
					}
				}
				r.Attempts = append(r.Attempts, a)
			}
		}
	}
	if len(r.Attempts) == 0 {
		return r, fmt.Errorf("no matching numbered automation sessions; existing history unchanged")
	}
	r.Warnings = append(r.Warnings, "Only numbered automation tasks are included. Issue and PR association supplied at capture.")
	slices.SortFunc(r.Attempts, func(a, b Attempt) int { return a.Start.Compare(b.Start) })
	r.linkReports()
	return r, ctx.Err()
}
