package evals

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

type Library struct {
	Version     int
	Repo        string
	Current     map[string]string
	Sources     map[string]Run
	Sets        map[string]Set
	Studies     map[string]Study
	Experiments map[string]Experiment
}

type Case struct {
	Source, Session, Hash string
	Checks                []string
}
type Set struct {
	ID, Name, Parent, Grader string
	Cases                    []Case
}
type Study struct {
	ID, Name, Question string
	Sets, Experiments  []string
}

func digest(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	} // Only concrete JSON records from this package.
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func open(dir string) (*sql.DB, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "history.sqlite")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", OmitHost: true, Path: filepath.ToSlash(path), RawQuery: "_pragma=busy_timeout(5000)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS live(scope TEXT NOT NULL, id TEXT NOT NULL, data BLOB NOT NULL, PRIMARY KEY(scope,id));
	CREATE TABLE IF NOT EXISTS library(repo TEXT PRIMARY KEY, version INTEGER NOT NULL, data BLOB NOT NULL);
	CREATE TABLE IF NOT EXISTS snapshots(repo TEXT NOT NULL, kind TEXT NOT NULL, id TEXT NOT NULL, data BLOB NOT NULL, PRIMARY KEY(repo,kind,id))`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func load(db *sql.DB, repo string) (Library, error) {
	l := Library{Repo: repo, Current: map[string]string{}, Sources: map[string]Run{}, Sets: map[string]Set{}, Studies: map[string]Study{}, Experiments: map[string]Experiment{}}
	var data []byte
	tx, err := db.Begin()
	if err != nil {
		return l, err
	}
	defer tx.Rollback()
	err = tx.QueryRow(`SELECT data FROM library WHERE repo=?`, repo).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return l, nil
	}
	if err != nil {
		return l, err
	}
	if err = json.Unmarshal(data, &l); err != nil {
		return l, err
	}
	rows, err := tx.Query(`SELECT kind,id,data FROM snapshots WHERE repo=?`, repo)
	if err != nil {
		return l, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, id string
		if err = rows.Scan(&kind, &id, &data); err != nil {
			return l, err
		}
		switch kind {
		case "source":
			var r Run
			if err = json.Unmarshal(data, &r); err != nil {
				return l, err
			}
			l.Sources[id] = r
		case "experiment":
			var e Experiment
			if err = json.Unmarshal(data, &e); err != nil {
				return l, err
			}
			l.Experiments[id] = e
		}
	}
	return l, rows.Err()
}

var stale = errors.New("history changed; reload before saving")

// Compare and swap after slow captures or grading, never holding a write lock
// while waiting for GitHub, Vally or a second browser tab.
func (l Library) save(db *sql.DB) error {
	l.Version++
	// Only links and study edits change. Large evidence and Vally records are
	// immutable, so saving a study never rewrites an existing trajectory.
	data, err := json.Marshal(struct {
		Version int
		Current map[string]string
		Sets    map[string]Set
		Studies map[string]Study
	}{l.Version, l.Current, l.Sets, l.Studies})
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`INSERT INTO library VALUES(?,?,?) ON CONFLICT(repo) DO UPDATE SET version=excluded.version,data=excluded.data WHERE library.version=excluded.version-1`, l.Repo, l.Version, data)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return stale
	}
	if err := saveSnapshots(tx, l.Repo, "source", l.Sources); err != nil {
		return err
	}
	if err := saveSnapshots(tx, l.Repo, "experiment", l.Experiments); err != nil {
		return err
	}
	return tx.Commit()
}

func saveSnapshots[T any](tx *sql.Tx, repo, kind string, records map[string]T) error {
	rows, err := tx.Query(`SELECT id FROM snapshots WHERE repo=? AND kind=?`, repo, kind)
	if err != nil {
		return err
	}
	defer rows.Close()
	existing := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		existing[id] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for id := range existing {
		if _, ok := records[id]; !ok {
			if _, err := tx.Exec(`DELETE FROM snapshots WHERE repo=? AND kind=? AND id=?`, repo, kind, id); err != nil {
				return err
			}
		}
	}
	for id, record := range records {
		if existing[id] {
			continue
		}
		data, err := json.Marshal(record)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(`INSERT INTO snapshots VALUES(?,?,?,?)`, repo, kind, id, data); err != nil {
			return err
		}
	}
	return nil
}

func (l Library) capture(runs ...Run) {
	for _, r := range runs {
		key := digest(r)
		l.Current[r.ID] = key
		l.Sources[key] = r
	}
	keep := map[string]bool{}
	for _, id := range l.Current {
		keep[id] = true
	}
	for _, s := range l.Sets {
		for _, c := range s.Cases {
			keep[c.Source] = true
		}
	}
	for id := range l.Sources {
		if !keep[id] {
			delete(l.Sources, id)
		}
	}
}

func (l Library) freeze(s Set, study string) (string, error) {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" || len(s.Cases) == 0 {
		return "", errors.New("name and cases required")
	}
	if s.Parent != "" && l.Sets[s.Parent].ID == "" {
		return "", errors.New("unknown parent")
	}
	group := l.Studies[study]
	if study != "" && group.ID == "" {
		return "", errors.New("unknown study")
	}
	s.ID = uuid.NewString()
	s.Grader = "report-text-v1"
	seen := map[string]bool{}
	for i, c := range s.Cases {
		r, ok := l.Sources[c.Source]
		if !ok {
			return "", errors.New("unknown source")
		}
		found := false
		for _, a := range r.Attempts {
			if c.Session == "" || a.ID == c.Session {
				if seen[a.ID] {
					return "", errors.New("overlapping selections")
				}
				seen[a.ID] = true
				found = true
			}
		}
		if !found {
			return "", errors.New("unknown session")
		}
		for _, check := range c.Checks {
			if strings.TrimSpace(strings.TrimPrefix(check, "!")) == "" || strings.Contains(check, "${") {
				return "", errors.New("expected text must be literal and nonempty")
			}
		}
		c.Hash = ""
		s.Cases[i].Hash = digest(c)
	}
	l.Sets[s.ID] = s
	if study != "" {
		group.Sets = append(group.Sets, s.ID)
		l.Studies[study] = group
	}
	return s.ID, nil
}

func (l Library) organize(s Study) (string, error) {
	if strings.TrimSpace(s.Name) == "" {
		return "", errors.New("study name required")
	}
	if s.ID == "" {
		s.ID = uuid.NewString()
	} else if l.Studies[s.ID].ID == "" {
		return "", errors.New("unknown study")
	}
	for _, id := range s.Sets {
		if l.Sets[id].ID == "" {
			return "", errors.New("unknown set")
		}
	}
	for _, id := range s.Experiments {
		if l.Experiments[id].ID == "" {
			return "", errors.New("unknown experiment")
		}
	}
	l.Studies[s.ID] = s
	return s.ID, nil
}
