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

type Label struct{ Name string }

type Document struct {
	ID          int64
	Title, Body string
	URL         string    `json:"html_url"`
	Created     time.Time `json:"created_at"`
	Updated     time.Time `json:"updated_at"`
	User        struct{ Login string }
	Labels      []Label `json:",omitempty"`
}

type Attempt struct {
	ID, Task, Automation, State, Model, Prompt string
	Slug                                       string `json:",omitempty"`
	Attribution                                string `json:",omitempty"`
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

var validID = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)
var triggered = regexp.MustCompile(`^Running automation "(.+)" for (?:new comment on |new |updated )?(issue|pull request) #([0-9]+)$`)
var taskName = regexp.MustCompile(`^Running automation "(.+?)"(?: |$)`)

func (r Run) match(t task) string {
	m := triggered.FindStringSubmatch(t.Name)
	if m == nil {
		return ""
	}
	if r.Issue > 0 && m[2] == "issue" && m[3] == strconv.Itoa(r.Issue) {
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
		if a.Start.IsZero() {
			continue
		}
		m := triggered.FindStringSubmatch(a.Trigger)
		if m == nil {
			continue
		}
		thread := r.Source.URL
		if m[2] == "pull request" {
			thread = r.Pull.URL
		}
		for j := range r.Comments {
			c := &r.Comments[j]
			if c.User.Login != "Copilot" || thread == "" || !strings.HasPrefix(c.URL, thread+"#issuecomment-") || strings.TrimSpace(c.Body) == "" {
				continue
			}
			if c.Created.Before(a.Start) || (!a.End.IsZero() && c.Created.After(a.End)) || !c.Updated.Equal(c.Created) {
				continue
			}
			// An ongoing session can make attribution ambiguous, but its
			// own comment window is not yet closed.
			if !a.End.IsZero() {
				candidates[i] = append(candidates[i], c)
			}
			uses[c.ID]++
		}
	}
	for i, cs := range candidates {
		if len(cs) == 1 && uses[cs[0].ID] == 1 {
			r.Attempts[i].Report = cs[0]
		}
	}
}

func record(ctx context.Context, repo githubapi.Repo, issue, pr int, ids []string) (Run, error) {
	r := Run{Repo: repo.String(), Issue: issue, PR: pr, ID: strconv.Itoa(issue), Captured: time.Now().UTC(), Attempts: []Attempt{}}
	host := repo.Hostname()
	rest := "repos/" + repo.FullName() + "/"
	web := "https://" + repo.Qualified()
	if issue > 0 {
		if err := get(ctx, host, rest+"issues/"+strconv.Itoa(issue), &r.Source, false); err != nil {
			return r, err
		}
		if !strings.EqualFold(r.Source.URL, web+"/issues/"+strconv.Itoa(issue)) {
			return r, fmt.Errorf("expected issue #%d in %s", issue, repo)
		}
	}
	if pr > 0 {
		path := rest + "pulls/" + strconv.Itoa(pr)
		if err := get(ctx, host, path, &r.Pull, false); err != nil {
			return r, err
		}
		if !strings.EqualFold(r.Pull.URL, web+"/pull/"+strconv.Itoa(pr)) {
			return r, fmt.Errorf("expected pull request #%d in %s", pr, repo)
		}
		if issue == 0 {
			r.ID, r.Source = "pr:"+strconv.Itoa(pr), r.Pull
		}
		var err error
		r.Commits, err = pages[json.RawMessage](ctx, host, path+"/commits")
		if rateLimited(err) {
			return r, err
		}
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
		if rateLimited(err) {
			return r, err
		}
		if err != nil {
			r.Warnings = append(r.Warnings, fmt.Sprintf("Events unavailable for #%d", n))
		}
		r.Events = append(r.Events, events...)
	}
	return r.readSessions(ctx, repo, ids)
}

func (r Run) readSessions(ctx context.Context, repo githubapi.Repo, ids []string) (Run, error) {
	path := "agents/repos/" + repo.FullName() + "/tasks"
	seen := map[string]bool{}
	for i, a := range r.Attempts {
		seen[a.ID] = true
		r.Attempts[i].Report = nil
	}
	for _, id := range ids {
		var detail task
		if err := get(ctx, repo.Hostname(), path+"/"+id, &detail, false); err != nil {
			return r, err
		}
		label := r.match(detail)
		if detail.ID != id || len(detail.Sessions) != detail.Count {
			return r, fmt.Errorf("incomplete task %s", id)
		}
		if label == "" {
			if (r.Issue > 0 || r.PR > 0) && triggered.MatchString(detail.Name) {
				return r, fmt.Errorf("task %s belongs to a different issue or pull request", id)
			}
			label = detail.Name
			if m := taskName.FindStringSubmatch(detail.Name); m != nil {
				label = m[1]
			}
		}
		for _, a := range detail.Sessions {
			if !validID.MatchString(a.ID) || seen[a.ID] {
				return r, fmt.Errorf("missing or repeated session ID")
			}
			seen[a.ID] = true
			a.Task, a.Trigger, a.Automation = id, detail.Name, label
			b, err := exec.CommandContext(ctx, "gh", "agent-task", "view", a.ID, "--log", "-R", repo.Qualified()).Output()
			if rateLimited(err) {
				return r, err
			}
			if err != nil {
				r.Warnings = append(r.Warnings, "No log for "+a.ID)
			} else {
				a.Log = string(b)
			}
			r.Attempts = append(r.Attempts, a)
		}
	}
	slices.SortFunc(r.Attempts, func(a, b Attempt) int {
		if d := a.Start.Compare(b.Start); d != 0 {
			return d
		}
		return strings.Compare(a.ID, b.ID)
	})
	if r.Issue == 0 && r.PR == 0 && len(r.Attempts) > 0 {
		r.ID = "task:" + ids[0]
		r.Source = Document{Title: r.Attempts[0].Trigger, Created: r.Attempts[0].Start}
	}
	r.linkReports()
	return r, ctx.Err()
}
