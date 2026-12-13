package githubapi

import (
	"cmp"
	"fmt"
	"os"
	"regexp"
	"strings"
)

type Repo struct {
	Host  string `json:"host,omitempty" yaml:"-"` // Empty for GitHub.com; OFS stores the host in x-copilot.
	Owner string `json:"owner" yaml:"owner"`
	Name  string `json:"name" yaml:"name"`
}

func (r Repo) Hostname() string  { return cmp.Or(r.Host, "github.com") }
func (r Repo) FullName() string  { return r.Owner + "/" + r.Name }
func (r Repo) Qualified() string { return r.Hostname() + "/" + r.FullName() }

// String preserves existing GitHub.com lockfile and history keys.
func (r Repo) String() string {
	if r.Host == "" {
		return r.FullName()
	}
	return r.Qualified()
}

var repoPart = regexp.MustCompile(`^\.?[A-Za-z0-9_-][A-Za-z0-9_.-]*$`)
var tenantHost = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.ghe\.com$`)

// ParseRepo resolves a CLI repository selector. A remote or manifest already
// identifies its host and uses NewRepo directly, independent of GH_HOST.
func ParseRepo(s string) (Repo, error) {
	parts := strings.Split(s, "/")
	if len(parts) == 2 {
		return NewRepo(os.Getenv("GH_HOST"), parts[0], parts[1])
	}
	if len(parts) == 3 && parts[0] != "" {
		return NewRepo(parts[0], parts[1], parts[2])
	}
	return Repo{}, fmt.Errorf("invalid repository %q: expected [HOST/]OWNER/REPO", s)
}

func NewRepo(host, owner, name string) (Repo, error) {
	host = strings.ToLower(host)
	if host == "github.com" {
		host = ""
	} else if host != "" && !tenantHost.MatchString(host) {
		return Repo{}, fmt.Errorf("invalid GitHub host %q: expected github.com or TENANT.ghe.com", host)
	}
	if !repoPart.MatchString(owner) || !repoPart.MatchString(name) {
		return Repo{}, fmt.Errorf("invalid repository %q: expected OWNER/REPO", owner+"/"+name)
	}
	return Repo{Host: host, Owner: owner, Name: name}, nil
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
