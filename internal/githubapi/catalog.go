package githubapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"
)

type Catalog struct {
	Policy struct {
		Enabled           bool `json:"is_automations_enabled"`
		RequireActorWrite bool `json:"require_write_access_for_automation_triggers"`
	}
	Tools, WildcardServers, Events map[string]bool
}

func (c *Client) Catalog(ctx context.Context) (*Catalog, error) {
	catalog := &Catalog{
		Tools:           map[string]bool{},
		WildcardServers: map[string]bool{},
		Events:          map[string]bool{},
	}
	policyPath := "repos/" + c.repo.String() + "/copilot/cloud-agent/configuration"
	if err := c.do(ctx, "GET", policyPath, nil, &catalog.Policy); err != nil {
		var httpErr *api.HTTPError
		if errors.As(err, &httpErr) && (httpErr.StatusCode == http.StatusForbidden || httpErr.StatusCode == http.StatusNotFound) {
			return nil, fmt.Errorf("cannot read repository automation policy; check repository access and the token's 'Copilot agent settings' read permission: %w", err)
		}
		return nil, err
	}
	if !catalog.Policy.Enabled {
		return nil, fmt.Errorf("Copilot automations are disabled for this repository")
	}
	var events []struct{ ID string }
	if err := c.request(ctx, "GET", "automations/available-triggers", nil, &events); err != nil {
		return nil, err
	}
	for _, e := range events {
		catalog.Events[e.ID] = true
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
		return nil, err
	}
	for _, g := range append(tools.Groups, tools.Servers...) {
		for _, t := range g.Tools {
			catalog.Tools[t.ID] = true
		}
	}
	for _, g := range tools.Servers {
		if g.Wildcard {
			catalog.WildcardServers[g.Name] = true
		}
	}
	return catalog, nil
}

func (c *Catalog) Check(a Spec) error {
	if c.Policy.RequireActorWrite && !a.ActorWrite {
		return fmt.Errorf("repository policy requires require_actor_write_permission: true")
	}
	for event := range a.Triggers {
		if !c.Events[event] {
			return fmt.Errorf("trigger %q is unavailable", event)
		}
	}
	for _, t := range a.Tools {
		if c.Tools[t] {
			continue
		}
		server, tool, ok := strings.Cut(t, "/")
		if !ok || tool == "" || strings.Contains(tool, "/") || !c.WildcardServers[server] {
			return fmt.Errorf("tool %q is not in the repository's tool catalog or MCP allowlist", t)
		}
	}
	return nil
}
