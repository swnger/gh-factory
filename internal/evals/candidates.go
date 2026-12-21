package evals

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strings"

	"github.com/swnger/gh-factory/internal/githubapi"
)

type subject struct{ issue, pr int }

// Paginate each label connection separately. Two links suffice to rule out
// a one-to-one association, including when the other end isn't labeled.
const candidatesQuery = `query($owner:String!, $repo:String!, $label:String!, $endCursor:String) {
  repository(owner:$owner, name:$repo) {
    label(name:$label) {
      items: %s(first:100, after:$endCursor, states:%s) {
        pageInfo { hasNextPage endCursor }
        nodes {
          number
          links: %s {
            nodes {
              number repository { nameWithOwner }
              back: %s { nodes { number repository { nameWithOwner } } }
            }
          }
        }
      }
    }
  }
}`

type linkedItem struct {
	Number      int
	Title       string
	Repository  struct{ NameWithOwner string }
	Links, Back struct{ Nodes []linkedItem }
}

func (item linkedItem) partner(repo string) int {
	if len(item.Links.Nodes) != 1 {
		return 0
	}
	other := item.Links.Nodes[0]
	if !strings.EqualFold(other.Repository.NameWithOwner, repo) || len(other.Back.Nodes) != 1 {
		return 0
	}
	back := other.Back.Nodes[0]
	if back.Number != item.Number || !strings.EqualFold(back.Repository.NameWithOwner, repo) {
		return 0
	}
	return other.Number
}

const closingPRs = "closedByPullRequestsReferences(first:2, includeClosedPrs:true)"
const closingIssues = "closingIssuesReferences(first:2)"

func discover(ctx context.Context, repo githubapi.Repo, label string) (map[int]subject, error) {
	found := map[int]subject{}
	for _, kind := range []struct{ field, states, links, back string }{
		{"issues", "[OPEN,CLOSED]", closingPRs, closingIssues},
		{"pullRequests", "[OPEN,CLOSED,MERGED]", closingIssues, closingPRs},
	} {
		query := fmt.Sprintf(candidatesQuery, kind.field, kind.states, kind.links, kind.back)
		b, err := exec.CommandContext(ctx, "gh", "api", "--hostname", repo.Hostname(), "graphql", "--paginate", "--slurp",
			"-f", "owner="+repo.Owner, "-f", "repo="+repo.Name, "-f", "label="+label, "-f", "query="+query).Output()
		if err != nil {
			return nil, fmt.Errorf("could not read %q from %s (check gh login and repository access): %w", label, repo.Qualified(), err)
		}
		var pages []struct {
			Errors []json.RawMessage
			Data   struct {
				Repository *struct {
					Label *struct{ Items struct{ Nodes []linkedItem } }
				}
			}
		}
		if err := json.Unmarshal(b, &pages); err != nil || len(pages) == 0 {
			return nil, fmt.Errorf("invalid GitHub response for %s", kind.field)
		}
		for _, page := range pages {
			if len(page.Errors) != 0 || page.Data.Repository == nil {
				return nil, fmt.Errorf("could not read all %s for %s", kind.field, repo.Qualified())
			}
			if page.Data.Repository.Label == nil {
				continue
			}
			items := page.Data.Repository.Label.Items.Nodes
			if items == nil {
				return nil, fmt.Errorf("incomplete GitHub response for %s", kind.field)
			}
			for _, item := range items {
				if item.Number <= 0 {
					return nil, fmt.Errorf("missing number in GitHub response for %s", kind.field)
				}
				s := subject{item.Number, item.partner(repo.FullName())}
				if kind.field == "pullRequests" {
					s.issue, s.pr = s.pr, s.issue
				}
				found[item.Number] = s
			}
		}
	}
	return found, nil
}

// An existing issue/PR recording takes precedence over inferred grouping.
func (l Library) candidateGroups(found map[int]subject) []subject {
	paired := map[int]bool{}
	var groups []subject
	for _, key := range slices.Sorted(maps.Values(l.Current)) {
		r := l.Sources[key]
		if r.Issue != 0 && r.PR != 0 {
			paired[r.Issue], paired[r.PR] = true, true
			if found[r.Issue].issue != 0 || found[r.PR].pr != 0 {
				groups = append(groups, subject{r.Issue, r.PR})
			}
		}
	}
	for _, n := range slices.Sorted(maps.Keys(found)) {
		if paired[n] {
			continue
		}
		s := found[n]
		if paired[s.issue] {
			s.issue = 0
		}
		if paired[s.pr] {
			s.pr = 0
		}
		groups = append(groups, s)
		paired[s.issue], paired[s.pr] = true, true
	}
	return groups
}
