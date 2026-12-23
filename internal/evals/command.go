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
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/swnger/gh-factory/internal/githubapi"
	"github.com/swnger/gh-factory/internal/ofs"
)

// Commands returns control for browsing runs and evals for listing and grading frozen sets.
func Commands(target func(string) (githubapi.Repo, error)) []*cobra.Command {
	var name, dir string
	shared := func(c *cobra.Command) *cobra.Command {
		c.PersistentFlags().StringVarP(&name, "repo", "R", "", "History repository in the `[HOST/]OWNER/REPO` format")
		c.PersistentFlags().StringVar(&dir, "data-dir", "", "Private `directory` for history.sqlite")
		return c
	}
	type history struct {
		repo githubapi.Repo
		db   *sql.DB
		dir  string
	}
	withHistory := func(run func(*cobra.Command, []string, history) error) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			repo, err := target(name)
			if err != nil {
				return err
			}
			repo.Owner, repo.Name = strings.ToLower(repo.Owner), strings.ToLower(repo.Name)
			data := dir
			if data == "" {
				if data, err = defaultDataDir(repo); err != nil {
					return err
				}
			}
			db, err := open(data)
			if err != nil {
				return err
			}
			defer db.Close()
			return run(cmd, args, history{repo, db, data})
		}
	}

	var port int
	var refs []string
	control := shared(&cobra.Command{Use: "control [dir]", Short: "Open Mission Control, the local UI for factory runs and evals", Args: cobra.MaximumNArgs(1)})
	control.RunE = withHistory(func(cmd *cobra.Command, args []string, h history) error {
		factoryDir, err := fromRoot(cmd.Context(), args)
		if err != nil {
			return err
		}
		data, err := filepath.Abs(h.dir)
		if err != nil {
			return err
		}
		return serve(cmd.Context(), cmd.OutOrStdout(), h.db, h.repo, data, factoryDir, port, refs)
	})
	control.Flags().IntVar(&port, "port", 0, "Loopback port (default: automatic)")
	control.Flags().StringArrayVar(&refs, "ref", nil, "Local factory `commit`, reference first (repeatable)")

	var asJSON bool
	sets := shared(&cobra.Command{Use: "evals", Short: "List frozen eval sets", Args: cobra.NoArgs})
	sets.RunE = withHistory(func(cmd *cobra.Command, _ []string, h history) error {
		l, err := load(h.db, h.repo.String())
		if err != nil {
			return err
		}
		if asJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(l.Sets)
		}
		return listSets(cmd.OutOrStdout(), l.Sets)
	})
	sets.Flags().BoolVar(&asJSON, "json", false, "Print the set manifests as JSON")

	var outputs string
	grade := &cobra.Command{Use: "grade {<set-id> | --outputs file [dir]}", Short: "Grade a frozen set offline with Vally", Args: func(_ *cobra.Command, args []string) error {
		if len(args) > 1 || len(args) == 0 && outputs == "" {
			return errors.New("supply either a set-id, or --outputs and an optional factory directory")
		}
		return nil
	}}
	grade.RunE = withHistory(func(cmd *cobra.Command, args []string, h history) error {
		l, err := load(h.db, h.repo.String())
		if err != nil {
			return err
		}
		// A frozen set holds everything it needs. Only imported outputs take a folder.
		var b Batch
		if outputs == "" {
			b.Set = args[0]
		} else if b, err = readOutputs(cmd.Context(), outputs, args); err != nil {
			return err
		}
		id, err := l.grade(cmd.Context(), b, "")
		if err != nil {
			return err
		}
		if err = l.save(h.db); err != nil {
			return err
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(l.Experiments[id])
	})
	grade.Flags().StringVar(&outputs, "outputs", "", "Grade recorded revision outputs from a JSON `file` instead")
	sets.AddCommand(grade)
	return []*cobra.Command{control, sets}
}

func defaultDataDir(repo githubapi.Repo) (string, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "gh-factory", "evals", repo.String()), nil
}

// readOutputs reads recorded outputs and pins their revision to a local commit.
func readOutputs(ctx context.Context, file string, args []string) (Batch, error) {
	var b Batch
	factoryDir, err := fromRoot(ctx, args)
	if err != nil {
		return b, err
	}
	f, err := os.Open(file)
	if err != nil {
		return b, err
	}
	defer f.Close()
	if err = decode(f, &b); err != nil {
		return b, err
	}
	if b.Revision == "" {
		return b, errors.New("revision required")
	}
	if factoryDir != "" && b.FactoryDir != "" && path.Clean(factoryDir) != path.Clean(b.FactoryDir) {
		return b, errors.New("the factory directory disagrees with FactoryDir in the imported outputs")
	}
	rev, err := revision(ctx, b.Revision, cmp.Or(factoryDir, b.FactoryDir))
	if err != nil {
		return b, err
	}
	b.Revision, b.FactoryDir = rev.SHA, rev.Directory
	return b, nil
}

// fromRoot makes an optional folder argument relative to the Git root, because
// the factory comes from commits. The folder may be missing from the checkout.
func fromRoot(ctx context.Context, args []string) (string, error) {
	if len(args) == 0 {
		return "", nil
	}
	dir := args[0]
	out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel", "--show-prefix").Output()
	if err != nil {
		return "", errors.New("run inside the factory's Git checkout")
	}
	root, prefix, _ := strings.Cut(strings.TrimRight(string(out), "\r\n"), "\n")
	if filepath.IsAbs(dir) {
		if dir, err = filepath.Rel(root, dir); err != nil {
			return "", err
		}
		prefix = ""
	}
	return path.Join(strings.TrimSpace(prefix), filepath.ToSlash(dir)), nil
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
		paths := []string{":/" + ofs.DefaultDir, ":/" + legacyDir, ":/" + starterDir, ":/" + legacyReferenceDir, ":/factory.yaml", ":/automations", ":/workers", ":/stages", ":/skills"}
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
