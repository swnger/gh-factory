package evals

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/swnger/gh-factory/internal/githubapi"
	"github.com/swnger/gh-factory/internal/lockfile"
)

// Keep discovery separate from the versioned library. A poll must never
// invalidate a study edit or implicitly save new evidence in a frozen set.
type liveStore struct {
	db           *sql.DB
	repo         githubapi.Repo
	scope, label string
	ids, names   map[string]string
	lockErr      error
	mu           sync.Mutex
	retry        time.Time
}

type feed struct {
	Rows           map[string]*liveRow
	Checked        time.Time
	More, Archived bool
	Warning        string
}

type liveRow struct {
	ID, Title, Source   string
	Issue, PR           int
	IssueLabel, PRLabel bool
	Updated             time.Time
	Tasks               []activity
	Other, Dirty        bool
}

type activity struct {
	ID, Name, State, Slug, Attribution string
	Updated                            time.Time
	Count                              int
}

// Only retain listing metadata until a task is inspected.
type taskSummary struct {
	ID, Name, State string
	Created         time.Time `json:"created_at"`
	Updated         time.Time `json:"updated_at"`
	Count           int       `json:"session_count"`
}

type stream struct {
	Tasks []taskSummary
	Page  int
	More  bool
}

type liveIndex struct {
	Feed    feed
	Streams map[string]stream
}

func newLiveStore(db *sql.DB, repo githubapi.Repo, revs []Revision) *liveStore {
	s := &liveStore{db: db, repo: repo, names: map[string]string{}}
	if len(revs) == 0 {
		return s
	}
	ref := revs[0]
	s.label = ref.MissionControl.CandidateLabel
	// Deployment writes the lock in the checkout, even before it is committed.
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err == nil {
		var lock *lockfile.Lock
		lock, err = lockfile.Read(filepath.Join(strings.TrimSpace(string(root)), ref.Directory), repo.String())
		if err == nil {
			s.ids = lock.Automations
		}
	}
	s.lockErr = err
	for _, rev := range revs {
		for _, a := range rev.Automations {
			if old, ok := s.names[a.Name]; ok && old != a.Slug {
				s.names[a.Name] = ""
			} else {
				s.names[a.Name] = a.Slug
			}
		}
	}
	s.scope = digest([]any{repo.String(), ref.Directory}) + ":" + digest([]any{s.ids, s.names, s.label})
	return s
}

func (s *liveStore) index() (liveIndex, error) {
	var data []byte
	var index liveIndex
	err := s.db.QueryRow(`SELECT data FROM live WHERE scope=? AND id='index'`, s.scope).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return liveIndex{Streams: map[string]stream{}, Feed: feed{Rows: map[string]*liveRow{}}}, nil
	}
	if err != nil {
		return index, err
	}
	err = json.Unmarshal(data, &index)
	return index, err
}

func (s *liveStore) source(key string) (Run, error) {
	var data []byte
	var r Run
	if err := s.db.QueryRow(`SELECT data FROM live WHERE scope=? AND id=?`, s.scope, key).Scan(&data); err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return r, err
	}
	if digest(r) != key {
		return r, stale
	}
	return r, nil
}

func (s *liveStore) save(index liveIndex, sources map[string]Run, old map[string]*liveRow) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	put := func(id string, v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT OR REPLACE INTO live VALUES(?,?,?)`, s.scope, id, b)
		return err
	}
	if err = put("index", index); err != nil {
		return err
	}
	for id, row := range old {
		if next := index.Feed.Rows[id]; row.Source != "" && (next == nil || next.Source != row.Source) {
			if _, err = tx.Exec(`DELETE FROM live WHERE scope=? AND id=?`, s.scope, row.Source); err != nil {
				return err
			}
		}
	}
	for key, r := range sources {
		if err = put(key, r); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Each automation has its own pagination. Refresh the newest page, following
// bursts of new activity back to the cached window. Older pages are opt-in.
func (s *liveStore) page(ctx context.Context, id string, archived, older bool, prev stream) (stream, error) {
	path := "agents/repos/" + s.repo.FullName() + "/"
	if id != "" {
		path += "automations/" + id + "/"
	}
	path += "tasks?per_page=100&sort=updated_at&direction=desc&is_archived=" + strconv.FormatBool(archived)
	page := 1
	if older {
		if !prev.More {
			return prev, nil
		}
		page = prev.Page + 1
	}
	var result stream
	for {
		var batch struct{ Tasks []taskSummary }
		if err := get(ctx, s.repo.Hostname(), path+"&page="+strconv.Itoa(page), &batch, false); err != nil {
			return prev, err
		}
		if batch.Tasks == nil {
			return prev, errors.New("incomplete GitHub task list")
		}
		for i, t := range batch.Tasks {
			if !validID.MatchString(t.ID) {
				return prev, errors.New("invalid GitHub task ID")
			}
			if t.Updated.IsZero() {
				batch.Tasks[i].Updated = t.Created
			}
		}
		result.Tasks = append(result.Tasks, batch.Tasks...)
		result.More = len(batch.Tasks) == 100
		result.Page = page
		if older {
			result.Tasks = append(prev.Tasks, result.Tasks...)
			break
		}
		if !result.More || len(prev.Tasks) == 0 {
			break
		}
		last := batch.Tasks[len(batch.Tasks)-1].Updated
		if !last.After(prev.Tasks[0].Updated) {
			if prev.Page > 1 {
				for _, t := range prev.Tasks {
					if !t.Updated.After(last) {
						result.Tasks = append(result.Tasks, t)
					}
				}
				result.Page = max(page, prev.Page)
				result.More = prev.More
			}
			break
		}
		page++
	}
	seen := map[string]bool{}
	result.Tasks = slices.DeleteFunc(result.Tasks, func(t taskSummary) bool {
		dup := seen[t.ID]
		seen[t.ID] = true
		return dup
	})
	return result, nil
}

func taskSubject(name string) subject {
	m := triggered.FindStringSubmatch(name)
	if m == nil {
		return subject{}
	}
	n, _ := strconv.Atoi(m[3])
	if m[2] == "issue" {
		return subject{issue: n}
	}
	return subject{pr: n}
}

// Resolve ordinary (unlabeled) issue/PR pairs with the same reciprocal link
// rule as candidate sync. A task title alone never establishes a closing link.
func (s *liveStore) links(ctx context.Context, numbers map[int]subject) (map[int]string, error) {
	titles := map[int]string{}
	for batch := range slices.Chunk(slices.Sorted(maps.Keys(numbers)), 40) {
		var q strings.Builder
		q.WriteString(`query($owner:String!,$repo:String!){repository(owner:$owner,name:$repo){`)
		for _, n := range batch {
			kind, forward, back := "issue", closingPRs, closingIssues
			if numbers[n].pr == n {
				kind, forward, back = "pullRequest", back, forward
			}
			fmt.Fprintf(&q, `n%d:%s(number:%d){number title links:%s{nodes{number repository{nameWithOwner} back:%s{nodes{number repository{nameWithOwner}}}}}} `, n, kind, n, forward, back)
		}
		out, err := exec.CommandContext(ctx, "gh", "api", "--hostname", s.repo.Hostname(), "graphql", "-f", "owner="+s.repo.Owner, "-f", "repo="+s.repo.Name, "-f", "query="+q.String()+"}}").Output()
		if err != nil {
			return titles, err
		}
		var result struct {
			Data   struct{ Repository map[string]linkedItem }
			Errors []json.RawMessage
		}
		if err = json.Unmarshal(out, &result); err != nil {
			return titles, err
		}
		if result.Data.Repository == nil || len(result.Errors) > 0 {
			return titles, errors.New("incomplete GitHub links")
		}
		for _, n := range batch {
			item := result.Data.Repository["n"+strconv.Itoa(n)]
			if item.Number != n {
				continue
			}
			titles[n] = item.Title
			if other := item.partner(s.repo.FullName()); other != 0 {
				if numbers[n].issue == n {
					numbers[n] = subject{n, other}
				} else {
					numbers[n] = subject{other, n}
				}
			}
		}
	}
	return titles, nil
}

func (s *liveStore) refresh(ctx context.Context, index *liveIndex, l Library, action string) error {
	if s.lockErr != nil {
		return fmt.Errorf("check the selected factory lockfile: %w", s.lockErr)
	}
	f := feed{Rows: map[string]*liveRow{}, Archived: index.Feed.Archived || action == "archive"}
	byID := map[string]activity{}
	// Prefer a direct automation listing over every repository-wide match.
	for _, slug := range append(slices.Sorted(maps.Keys(s.ids)), "") {
		for _, archived := range []bool{false, true} {
			if archived && !f.Archived {
				continue
			}
			key := strconv.FormatBool(archived) + ":" + slug
			stream := index.Streams[key]
			if action != "archive" || archived {
				var err error
				stream, err = s.page(ctx, s.ids[slug], archived, action == "older", stream)
				if err != nil {
					if slug == "" || rateLimited(err) {
						return err
					}
					f.Warning = "Some automation histories are unavailable. Showing the last known matches."
				}
				index.Streams[key] = stream
			}
			f.More = f.More || stream.More
			for _, t := range stream.Tasks {
				if _, seen := byID[t.ID]; seen {
					continue
				}
				a := activity{ID: t.ID, Name: t.Name, State: t.State, Updated: t.Updated, Count: t.Count, Slug: slug}
				if slug != "" {
					a.Attribution = "id"
				} else if m := taskName.FindStringSubmatch(t.Name); m != nil {
					if candidate := s.names[m[1]]; candidate != "" && s.ids[candidate] == "" {
						a.Slug = candidate
						a.Attribution = "name"
					}
				}
				byID[t.ID] = a
			}
		}
	}
	nominated, err := discover(ctx, s.repo, s.label)
	if err != nil {
		if rateLimited(err) {
			return err
		}
		f.Warning += " Candidate labels unavailable."
		nominated = map[int]subject{}
		for _, r := range index.Feed.Rows {
			if r.IssueLabel {
				nominated[r.Issue] = subject{r.Issue, r.PR}
			}
			if r.PRLabel {
				nominated[r.PR] = subject{r.Issue, r.PR}
			}
		}
	}
	numbers := maps.Clone(nominated)
	for _, t := range byID {
		if t.Slug == "" {
			continue
		}
		v := taskSubject(t.Name)
		if n := cmp.Or(v.issue, v.pr); n != 0 && numbers[n] == (subject{}) {
			numbers[n] = v
		}
	}
	titles, err := s.links(ctx, numbers)
	if err != nil {
		if rateLimited(err) {
			return err
		}
		f.Warning += " Some issue titles and closing links are unavailable."
	}
	byNumber := map[int]*liveRow{}
	for _, pair := range l.candidateGroups(numbers) {
		id := strconv.Itoa(pair.issue)
		if pair.issue == 0 {
			id = "pr:" + strconv.Itoa(pair.pr)
		}
		row := &liveRow{ID: id, Issue: pair.issue, PR: pair.pr, Title: cmp.Or(titles[pair.issue], titles[pair.pr]), IssueLabel: nominated[pair.issue].issue != 0, PRLabel: nominated[pair.pr].pr != 0}
		if pair.issue != 0 {
			byNumber[pair.issue] = row
		}
		if pair.pr != 0 {
			byNumber[pair.pr] = row
		}
		f.Rows[id] = row
	}
	// Preserve explicit CLI associations for tasks without numbered triggers.
	assigned := map[string]*liveRow{}
	for _, key := range l.Current {
		r := l.Sources[key]
		for _, a := range r.Attempts {
			assigned[a.Task] = byNumber[cmp.Or(r.Issue, r.PR)]
		}
	}
	for _, id := range slices.Sorted(maps.Keys(byID)) {
		a := byID[id]
		var row *liveRow
		if a.Slug != "" {
			pair := taskSubject(a.Name)
			row = byNumber[cmp.Or(pair.issue, pair.pr)]
			if row == nil {
				row = assigned[id]
			}
		}
		if row == nil {
			row = &liveRow{ID: "task:" + a.ID, Other: a.Slug == ""}
			f.Rows[row.ID] = row
		}
		row.Tasks = append(row.Tasks, a)
		if a.Updated.After(row.Updated) {
			row.Updated = a.Updated
		}
		if row.Title == "" {
			row.Title = cmp.Or(a.Name, "Task "+a.ID)
		}
	}
	for id, row := range f.Rows {
		if prior := index.Feed.Rows[id]; prior != nil && prior.Source != "" && prior.Issue == row.Issue && prior.PR == row.PR {
			row.Source = prior.Source
			row.Dirty = prior.Dirty || !slices.Equal(prior.Tasks, row.Tasks)
		}
	}
	f.Checked = time.Now().UTC()
	index.Feed = f
	return nil
}

func rateLimited(err error) bool {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false
	}
	msg := strings.ToLower(string(exit.Stderr))
	return strings.Contains(msg, "rate limit") || strings.Contains(msg, "http 429")
}

func (s *liveStore) inspect(ctx context.Context, row *liveRow) (Run, error) {
	var ids []string
	byID := map[string]activity{}
	var running []string
	for _, t := range row.Tasks {
		ids = append(ids, t.ID)
		byID[t.ID] = t
		if t.State == "in_progress" || t.State == "queued" || t.State == "running" {
			running = append(running, t.ID)
		}
	}
	var r Run
	var err error
	if row.Source != "" && !row.Dirty {
		r, err = s.source(row.Source)
		if err == nil && len(running) == 0 {
			return r, nil
		}
	}
	if r.ID != "" && err == nil {
		// A running session can produce new log output between metadata
		// polls. Do not re-download the issue history or completed tasks.
		r.Attempts = slices.DeleteFunc(r.Attempts, func(a Attempt) bool { return slices.Contains(running, a.Task) })
		r.Warnings = slices.DeleteFunc(r.Warnings, func(w string) bool { return strings.HasPrefix(w, "No log for ") })
		r, err = r.readSessions(ctx, s.repo, running, nil, true)
	} else {
		r, err = record(ctx, s.repo, row.Issue, row.PR, true, nil, ids)
	}
	if err != nil {
		return r, err
	}
	if len(r.Attempts) == 0 && len(running) == 0 {
		return r, errors.New("no session details available yet")
	}
	if row.Issue == 0 && row.PR == 0 && r.Source.Title == "" {
		r.Source.Title = row.Title
	}
	for i, a := range r.Attempts {
		t := byID[a.Task]
		r.Attempts[i].Slug = t.Slug
		r.Attempts[i].Attribution = cmp.Or(t.Attribution, "other")
		if a.Automation == "" {
			r.Attempts[i].Automation = row.Title
		}
	}
	if row.Source != "" && digest(r) != row.Source {
		r.Captured = time.Now().UTC()
	}
	return r, nil
}

type liveRequest struct{ Action, ID string }
type liveResult struct {
	Feed    feed
	Sources map[string]Run
}

func (s *liveStore) update(ctx context.Context, req liveRequest) (liveResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var result liveResult
	if req.Action == "clear" {
		prefix, _, _ := strings.Cut(s.scope, ":")
		_, err := s.db.Exec(`DELETE FROM live WHERE scope LIKE ?`, prefix+":%")
		return result, err
	}
	if time.Now().Before(s.retry) {
		return result, errors.New("GitHub rate limit reached. Automatic refresh will resume later")
	}
	index, err := s.index()
	if err != nil {
		return result, err
	}
	old := index.Feed.Rows
	switch req.Action {
	case "refresh", "archive", "older":
		l, e := load(s.db, s.repo.String())
		if e != nil {
			return result, e
		}
		err = s.refresh(ctx, &index, l, req.Action)
	case "inspect":
		row := old[req.ID]
		if row == nil || len(row.Tasks) == 0 {
			return result, stale
		}
		var r Run
		r, err = s.inspect(ctx, row)
		if err == nil && len(r.Attempts) > 0 {
			old = maps.Clone(old)
			next := *row
			next.Dirty = false
			next.Source = digest(r)
			index.Feed.Rows[req.ID] = &next
			result.Sources = map[string]Run{next.Source: r}
		}
	default:
		return result, errors.New("unknown live action")
	}
	if rateLimited(err) {
		s.retry = time.Now().Add(5 * time.Minute)
		return result, errors.New("GitHub rate limit reached. Retrying in five minutes")
	}
	if err != nil {
		return result, err
	}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	result.Feed = index.Feed
	return result, s.save(index, result.Sources, old)
}

func (s *liveStore) serve(w http.ResponseWriter, r *http.Request) {
	var req liveRequest
	if r.Method != "POST" || decode(http.MaxBytesReader(w, r.Body, 4096), &req) != nil {
		http.Error(w, "expected a live request", 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	result, err := s.update(ctx, req)
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
