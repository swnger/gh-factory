package githubapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"
)

type Catalog struct {
	Policy struct {
		Enabled           bool `json:"is_automations_enabled"`
		RequireActorWrite bool `json:"require_write_access_for_automation_triggers"`
	}
	Effective struct {
		Enabled      bool `json:"automations_enabled"`
		Manage       bool `json:"can_manage_automations"`
		AllowRead    bool `json:"allow_read_access_triggers"`
		TriggerScope bool `json:"require_trigger_scoped_writes"`
	}
	Tools, WildcardServers, Events map[string]bool
}

func NewForSetup(ctx context.Context, repo Repo) (*Client, error) {
	c, err := New(repo)
	if err != nil {
		return nil, err
	}
	var meta struct{ Visibility string }
	if err := c.do(ctx, "GET", "repos/"+repo.FullName(), nil, &meta); err != nil {
		return nil, fmt.Errorf("cannot check visibility for %s; check repository access: %w", repo, err)
	}
	switch meta.Visibility {
	case "private", "internal":
		return c, nil
	case "public":
		return nil, fmt.Errorf("warning: %s is public. Copilot automations require a private or internal repository. Choose one in factory.yaml or run gh factory validate without --live to check locally", repo)
	default:
		return nil, fmt.Errorf("cannot check visibility for %s: GitHub returned %q", repo, meta.Visibility)
	}
}

func (c *Client) Catalog(ctx context.Context) (*Catalog, error) {
	catalog := &Catalog{
		Tools:           map[string]bool{},
		WildcardServers: map[string]bool{},
		Events:          map[string]bool{},
	}
	policyPath := "repos/" + c.repo.FullName() + "/copilot/cloud-agent/configuration"
	if err := c.do(ctx, "GET", policyPath, nil, &catalog.Policy); err != nil {
		var httpErr *api.HTTPError
		if errors.As(err, &httpErr) && (httpErr.StatusCode == http.StatusForbidden || httpErr.StatusCode == http.StatusNotFound) {
			return nil, fmt.Errorf("cannot read repository automation policy; check repository access and the token's 'Copilot agent settings' read permission: %w", err)
		}
		return nil, err
	}
	// The cloud-agent switch can be on while rollout or policy still
	// prevents automation use. Read both catalogs even in that case.
	var problems []error
	if !catalog.Policy.Enabled {
		problems = append(problems, fmt.Errorf("repository cloud-agent settings disable automations"))
	}
	if err := c.request(ctx, "GET", "automations/configuration", nil, &catalog.Effective); err != nil {
		problems = append(problems, fmt.Errorf("cannot read effective automation policy: %w", err))
	} else if !catalog.Effective.Enabled {
		problems = append(problems, fmt.Errorf("effective repository policy reports automations_enabled=false and can_manage_automations=%t. Check rollout, repository visibility and administrator policy", catalog.Effective.Manage))
	}
	var events []struct{ ID string }
	if err := c.request(ctx, "GET", "automations/available-triggers", nil, &events); err != nil {
		problems = append(problems, fmt.Errorf("cannot verify triggers. Check automation availability and Agent tasks read access: %w", err))
		catalog.Events = nil
	}
	for _, e := range events {
		if catalog.Events != nil {
			catalog.Events[e.ID] = true
		}
	}
	type group struct {
		Name     string `json:"name"`
		Wildcard bool   `json:"supports_wildcard"`
		Tools    []struct {
			ID string `json:"id"`
		} `json:"tools"`
	}
	var tools struct {
		Groups  []group `json:"tool_groups"`
		Servers []group `json:"mcp_servers"`
	}
	if err := c.request(ctx, "GET", "automations/available-tools", nil, &tools); err != nil {
		problems = append(problems, fmt.Errorf("cannot verify tools. Check automation availability and Agent tasks read access: %w", err))
		catalog.Tools = nil
	}
	for _, g := range append(tools.Groups, tools.Servers...) {
		for _, t := range g.Tools {
			if catalog.Tools != nil {
				catalog.Tools[t.ID] = true
			}
		}
	}
	for _, g := range tools.Servers {
		if g.Wildcard {
			catalog.WildcardServers[g.Name] = true
		}
	}
	return catalog, errors.Join(problems...)
}

func (c *Catalog) Check(a Spec) error {
	var problems []error
	if (c.Policy.RequireActorWrite || c.Effective.Enabled && !c.Effective.AllowRead) && !a.ActorWrite {
		problems = append(problems, fmt.Errorf("repository policy requires require_actor_write_permission: true"))
	}
	for _, event := range slices.Sorted(maps.Keys(a.Triggers)) {
		if c.Effective.TriggerScope && event != "interval" && a.Triggers[event]["write_scope"] == "repository" {
			problems = append(problems, fmt.Errorf("%s: policy requires trigger write_scope", event))
		}
		if c.Events != nil && !c.Events[event] {
			problems = append(problems, fmt.Errorf("trigger %q is unavailable", event))
		}
	}
	for _, t := range a.Tools {
		if c.Tools == nil || c.Tools[t] {
			continue
		}
		server, tool, ok := strings.Cut(t, "/")
		if !ok || tool == "" || strings.Contains(tool, "/") || !c.WildcardServers[server] {
			problems = append(problems, fmt.Errorf("tool %q is not in the repository's tool catalog or MCP allowlist", t))
		}
	}
	return errors.Join(problems...)
}
