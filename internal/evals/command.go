package evals

import (
	"cmp"
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/swnger/gh-factory/internal/githubapi"
)

var validID = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)

// Commands returns the Mission Control commands: control serves the UI,
// capture records runs from GitHub, and evals lists and grades frozen sets.
func Commands(target func(string) (githubapi.Repo, error)) []*cobra.Command {
	var repo, dir, outputs, factoryDir string
	var issue, pr, port int
	var logs, asJSON, candidates bool
	var candidateRef string
	var refs, tasks []string
	run := func(cmd *cobra.Command, args []string) error {
		targetRepo, err := target(repo)
		if err != nil {
			return err
		}
		targetRepo.Owner = strings.ToLower(targetRepo.Owner)
		targetRepo.Name = strings.ToLower(targetRepo.Name)
		name := targetRepo.String()
		if dir == "" {
			base := os.Getenv("XDG_DATA_HOME")
			if base == "" {
				home, err := os.UserHomeDir()
				if err != nil {
					return err
				}
				base = filepath.Join(home, ".local", "share")
			}
			dir = filepath.Join(base, "gh-factory", "evals", name)
		}
		db, err := open(dir)
		if err != nil {
			return err
		}
		defer db.Close()
		l, err := load(db, name)
		if err != nil {
			return err
		}
		ctx := cmd.Context()
		out := cmd.OutOrStdout()
		switch cmd.Name() {
		case "control":
			dir, err = filepath.Abs(dir)
			if err != nil {
				return err
			}
			return serve(ctx, out, db, targetRepo, dir, factoryDir, port, refs)
		case "capture":
			if candidates {
				ref, err := revision(ctx, candidateRef, factoryDir)
				if err != nil {
					return err
				}
				summary, changed, err := l.syncCandidates(ctx, targetRepo, ref.MissionControl.CandidateLabel, logs)
				if err != nil {
					return err
				}
				if changed {
					if err := l.save(db); err != nil {
						return err
					}
				}
				fmt.Fprintln(out, summary)
				return nil
			}
			r, err := capture(ctx, targetRepo, issue, pr, logs, tasks...)
			if err != nil {
				return err
			}
			l.capture(r)
			if err = l.save(db); err != nil {
				return err
			}
			fmt.Fprintf(out, "Captured %d sessions in %s\n", len(r.Attempts), dir)
			for _, w := range r.Warnings {
				fmt.Fprintln(cmd.ErrOrStderr(), w)
			}
		case "evals":
			if asJSON {
				return json.NewEncoder(out).Encode(l.Sets)
			}
			return listSets(out, l.Sets)
		case "grade":
			var b Batch
			if outputs != "" {
				f, err := os.Open(outputs)
				if err != nil {
					return err
				}
				defer f.Close()
				if err = decode(f, &b); err != nil {
					return err
				}
				if b.Revision == "" {
					return errors.New("revision required")
				}
				if factoryDir != "" && b.FactoryDir != "" && path.Clean(factoryDir) != path.Clean(b.FactoryDir) {
					return errors.New("--factory-dir disagrees with FactoryDir in the imported outputs")
				}
				rev, err := revision(ctx, b.Revision, cmp.Or(factoryDir, b.FactoryDir))
				if err != nil {
					return err
				}
				b.Revision, b.FactoryDir = rev.SHA, rev.Directory
			} else {
				b.Set = args[0]
			}
			id, err := l.grade(ctx, b, "")
			if err != nil {
				return err
			}
			if err = l.save(db); err != nil {
				return err
			}
			return json.NewEncoder(out).Encode(l.Experiments[id])
		}
		return nil
	}
	shared := func(c *cobra.Command) *cobra.Command {
		c.PersistentFlags().StringVarP(&repo, "repo", "R", "", "History repository ([HOST/]OWNER/REPO)")
		c.PersistentFlags().StringVar(&dir, "data-dir", "", "Private directory for history.sqlite")
		return c
	}
	control := shared(&cobra.Command{Use: "control", Short: "Open Mission Control, the local UI for factory runs and evals", Args: cobra.NoArgs, RunE: run})
	control.Flags().IntVar(&port, "port", 0, "Loopback port (default: automatic)")
	control.Flags().StringArrayVar(&refs, "ref", nil, "Local factory commit, reference first (repeatable)")
	c := shared(&cobra.Command{Use: "capture", Short: "Record factory sessions or sync labeled eval candidates", Args: cobra.NoArgs, RunE: run})
	c.PreRunE = func(cmd *cobra.Command, _ []string) error {
		if candidates {
			if cmd.Flags().Changed("issue") || cmd.Flags().Changed("pr") || len(tasks) > 0 {
				return errors.New("use --candidates without --issue, --pr or --task")
			}
			return nil
		}
		if cmd.Flags().Changed("ref") || cmd.Flags().Changed("factory-dir") {
			return errors.New("--ref and --factory-dir require --candidates")
		}
		if cmd.Flags().Changed("issue") && issue <= 0 || cmd.Flags().Changed("pr") && (pr <= 0 || pr == issue) || issue == 0 && pr == 0 && len(tasks) == 0 {
			return errors.New("supply --candidates, --issue, --pr or --task; use different positive numbers for issue and PR")
		}
		for _, id := range tasks {
			if !validID.MatchString(id) {
				return errors.New("supply a task ID, not a URL, for --task")
			}
		}
		return nil
	}
	c.Flags().IntVar(&issue, "issue", 0, "Issue number")
	c.Flags().IntVar(&pr, "pr", 0, "Pull request number")
	c.Flags().StringArrayVar(&tasks, "task", nil, "Include a GitHub task by ID (repeatable)")
	c.Flags().BoolVar(&candidates, "candidates", false, "Sync issues and PRs with the factory's eval candidate label")
	c.Flags().StringVar(&candidateRef, "ref", "HEAD", "Local factory commit for --candidates")
	c.Flags().BoolVar(&logs, "logs", false, "Also save private rendered session logs")
	sets := shared(&cobra.Command{Use: "evals", Short: "List frozen eval sets", Args: cobra.NoArgs, RunE: run})
	sets.Flags().BoolVar(&asJSON, "json", false, "Print the set manifests as JSON")
	grade := &cobra.Command{Use: "grade [SET-ID]", Short: "Grade a frozen set offline with Vally", RunE: run, Args: func(_ *cobra.Command, args []string) error {
		if len(args) > 1 || (len(args) == 1) == (outputs != "") {
			return errors.New("supply either a SET-ID or --outputs FILE")
		}
		return nil
	}}
	grade.Flags().StringVar(&outputs, "outputs", "", "Grade recorded revision outputs from a JSON file instead")
	for _, cmd := range []*cobra.Command{control, c, grade} {
		cmd.Flags().StringVar(&factoryDir, "factory-dir", "", "Factory directory relative to the Git root")
	}
	sets.AddCommand(grade)
	return []*cobra.Command{control, c, sets}
}

func listSets(out io.Writer, sets map[string]Set) error {
	if len(sets) == 0 {
		_, err := fmt.Fprintln(out, "No eval sets yet. Freeze one in Mission Control: gh factory control")
		return err
	}
	ids := slices.SortedFunc(maps.Keys(sets), func(a, b string) int {
		return cmp.Or(strings.Compare(sets[a].Name, sets[b].Name), strings.Compare(a, b))
	})
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tNAME\tCASES")
	for _, id := range ids {
		fmt.Fprintf(w, "%s\t%s\t%d\n", id, sets[id].Name, len(sets[id].Cases))
	}
	return w.Flush()
}

func decode(r io.Reader, v any) error {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("expected a single JSON object")
	}
	return nil
}

//go:embed index.html icon.svg *.js fonts
var uiFiles embed.FS

func serve(ctx context.Context, out io.Writer, db *sql.DB, repo githubapi.Repo, dir, factoryDir string, port int, refs []string) error {
	auto := len(refs) == 0
	if auto {
		refs = []string{"HEAD"}
		paths := []string{":/" + installedDir, ":/" + referenceDir, ":/factory.yaml", ":/automations", ":/workers", ":/stages", ":/skills"}
		if factoryDir != "" {
			paths = []string{":(top,literal)" + path.Clean(factoryDir)}
			if path.Clean(factoryDir) == "." {
				paths = []string{":/"}
			}
		}
		history, _ := exec.CommandContext(ctx, "git", append([]string{"log", "-4", "--format=%H", "--"}, paths...)...).Output()
		refs = append(refs, strings.Fields(string(history))...)
	}
	var revisions []Revision
	seen := map[string]bool{}
	for _, ref := range refs {
		r, err := revision(ctx, ref, factoryDir)
		if err != nil {
			if auto && len(revisions) > 0 {
				continue
			}
			return err
		}
		if !seen[r.SHA] {
			revisions = append(revisions, r)
			seen[r.SHA] = true
		}
	}
	ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	defer ln.Close()
	addr := ln.Addr().String()
	srv := http.Server{Handler: handler(db, repo, dir, factoryDir, addr, revisions), ReadHeaderTimeout: 5 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	stop := context.AfterFunc(ctx, func() { srv.Close() })
	defer stop()
	fmt.Fprintf(out, "Mission Control: http://%s/\n", addr)
	if err = srv.Serve(ln); errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func handler(db *sql.DB, repo githubapi.Repo, dir, factoryDir, addr string, revs []Revision) http.Handler {
	files := http.FileServerFS(uiFiles)
	live := newLiveStore(db, repo, revs)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Host != addr || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+addr {
			http.Error(w, "local access only", 403)
			return
		}
		if r.URL.Path != "/api" && r.URL.Path != "/live" {
			files.ServeHTTP(w, r)
			return
		}
		if r.Header.Get("X-Factory") != "local" {
			http.Error(w, "local requests only", 403)
			return
		}
		if r.URL.Path == "/live" {
			live.serve(w, r)
			return
		}
		l, err := load(db, repo.String())
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		var id string
		if r.Method == "POST" {
			var req struct {
				Version                int
				Action, SetID, StudyID string
				Set                    Set
				Study                  Study
			}
			if err := decode(http.MaxBytesReader(w, r.Body, 1<<20), &req); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			if req.Version != l.Version {
				http.Error(w, stale.Error(), 409)
				return
			}
			switch req.Action {
			case "freeze":
				// Promote only the exact snapshots selected in this tab.
				for _, c := range req.Set.Cases {
					if _, ok := l.Sources[c.Source]; !ok {
						run, err := live.source(c.Source)
						if err != nil {
							http.Error(w, stale.Error(), 409)
							return
						}
						l.Sources[c.Source] = run
					}
				}
				id, err = l.freeze(req.Set, req.StudyID)
			case "study":
				id, err = l.organize(req.Study)
			case "grade":
				id, err = l.grade(r.Context(), Batch{Set: req.SetID}, req.StudyID)
			default:
				err = errors.New("unknown action")
			}
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			if err = l.save(db); err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
			l.Version++
		} else if r.Method != "GET" {
			http.Error(w, "method not allowed", 405)
			return
		}
		index, err := live.index()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		for _, row := range index.Feed.Rows {
			if row.Source == "" {
				continue
			}
			run, err := live.source(row.Source)
			if err != nil {
				row.Source = ""
				continue
			}
			l.Sources[row.Source] = run
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			Library
			QualifiedRepo string
			Revisions     []Revision
			DataDir       string
			FactoryDir    string
			ID            string
			Feed          feed
		}{l, repo.Qualified(), revs, dir, factoryDir, id, index.Feed})
	})
}
