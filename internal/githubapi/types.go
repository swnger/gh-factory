package githubapi

import (
	"fmt"
	"regexp"
	"strings"
)

type Repo struct {
	Owner string `json:"owner" yaml:"owner"`
	Name  string `json:"name" yaml:"name"`
}

func (r Repo) String() string { return r.Owner + "/" + r.Name }

var repoPart = regexp.MustCompile(`^\.?[A-Za-z0-9_-][A-Za-z0-9_.-]*$`)

func ParseRepo(s string) (Repo, error) {
	owner, name, ok := strings.Cut(s, "/")
	if !ok || !repoPart.MatchString(owner) || !repoPart.MatchString(name) {
		return Repo{}, fmt.Errorf("invalid repository %q: expected OWNER/REPO", s)
	}
	return Repo{owner, name}, nil
}

type Options = map[string]any
type Triggers map[string]Options

// Spec contains only fields accepted by automation PATCH. Type is create-only.
type Spec struct {
	Name       string   `json:"name"`
	Prompt     string   `json:"prompt"`
	Model      string   `json:"model"`
	Effort     string   `json:"reasoning_effort"`
	Tools      []string `json:"tools"`
	Enabled    bool     `json:"enabled"`
	ActorWrite bool     `json:"require_actor_write_permission"`
	History    bool     `json:"continuous_history"`
	Triggers   Triggers `json:"triggers"`
}

type Create struct {
	Spec
	Type string `json:"type"`
}

type Automation struct {
	Create
	ID                string   `json:"id"`
	Tags              []string `json:"tag_ids"`
	UnavailableTags   []string `json:"unavailable_tag_ids"`
	MembershipVersion string   `json:"tag_membership_version"`
}

type GroupSpec struct {
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description" yaml:"description,omitempty"`
}

type Group struct {
	GroupSpec
	ID      string `json:"id"`
	Version string `json:"version"`
}
