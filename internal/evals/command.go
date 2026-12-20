package evals

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/swnger/gh-factory/internal/githubapi"
)

func Command(target func(string) (githubapi.Repo, error)) *cobra.Command {
	var repo, dir string
	var issue, pr, port int
	var logs bool
	var refs []string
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
		case "evals", "ui":
			dir, err = filepath.Abs(dir)
			if err != nil {
				return err
			}
			return serve(ctx, out, db, targetRepo, dir, port, refs)
		case "capture":
			r, err := capture(ctx, targetRepo, issue, pr, logs)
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
		case "sets":
			return json.NewEncoder(out).Encode(l.Sets)
		case "grade", "import":
			var b Batch
			if cmd.Name() == "import" {
				f, err := os.Open(args[0])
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
	root := &cobra.Command{
		Use: "evals", Aliases: []string{"eval"}, Short: "Start the local evals UI or manage recorded factory runs",
		Args: cobra.NoArgs, RunE: run,
	}
	root.PersistentFlags().StringVarP(&repo, "repo", "R", "", "History repository ([HOST/]OWNER/REPO)")
	root.PersistentFlags().StringVar(&dir, "data-dir", "", "Private directory for history.sqlite")
	root.Flags().IntVar(&port, "port", 0, "Loopback port (default: automatic)")
	root.Flags().StringArrayVar(&refs, "ref", nil, "Local blueprint commit, reference first (repeatable)")
	ui := &cobra.Command{Use: "ui", Short: "Start the local evals UI (default)", Args: cobra.NoArgs, RunE: run}
	ui.Flags().AddFlagSet(root.Flags())
	c := &cobra.Command{Use: "capture", Short: "Read issue and PR history from GitHub", Args: cobra.NoArgs, RunE: run}
	c.PreRunE = func(cmd *cobra.Command, _ []string) error {
		if issue <= 0 || cmd.Flags().Changed("pr") && (pr <= 0 || pr == issue) {
			return errors.New("supply a positive --issue number and, optionally, a different positive --pr number")
		}
		return nil
	}
	c.Flags().IntVar(&issue, "issue", 0, "Issue number")
	c.Flags().IntVar(&pr, "pr", 0, "Associated pull request number")
	c.Flags().BoolVar(&logs, "logs", false, "Also save private rendered session logs")
	root.AddCommand(c, ui, &cobra.Command{Use: "sets", Short: "Print frozen set manifests as JSON", Args: cobra.NoArgs, RunE: run}, &cobra.Command{Use: "grade SET-ID", Short: "Grade frozen reports offline with Vally", Args: cobra.ExactArgs(1), RunE: run}, &cobra.Command{Use: "import FILE", Short: "Grade recorded revision outputs from JSON", Args: cobra.ExactArgs(1), RunE: run})
	return root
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

func serve(ctx context.Context, out io.Writer, db *sql.DB, repo githubapi.Repo, dir string, port int, refs []string) error {
	auto := len(refs) == 0
	if auto {
		refs = []string{"HEAD"}
		history, _ := exec.CommandContext(ctx, "git", "log", "-4", "--format=%H", "--", ":/"+installedDir, ":/"+referenceDir).Output()
		refs = append(refs, strings.Fields(string(history))...)
	}
	var revisions []Revision
	seen := map[string]bool{}
	for _, ref := range refs {
		r, err := revision(ctx, ref)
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
	srv := http.Server{Handler: handler(db, repo, dir, addr, revisions), ReadHeaderTimeout: 5 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	stop := context.AfterFunc(ctx, func() { srv.Close() })
	defer stop()
	fmt.Fprintf(out, "Factory evals: http://%s/\n", addr)
	if err = srv.Serve(ln); errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func handler(db *sql.DB, repo githubapi.Repo, dir, addr string, revs []Revision) http.Handler {
	files := http.FileServerFS(uiFiles)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Host != addr || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+addr {
			http.Error(w, "local access only", 403)
			return
		}
		if r.URL.Path != "/api" {
			files.ServeHTTP(w, r)
			return
		}
		if r.Header.Get("X-Factory") != "local" {
			http.Error(w, "local requests only", 403)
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
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			Library
			QualifiedRepo string
			Revisions     []Revision
			DataDir       string
			ID            string
		}{l, repo.Qualified(), revs, dir, id})
	})
}
