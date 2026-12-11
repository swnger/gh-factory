package githubapi

import (
	"context"
	"fmt"
)

type Catalog struct {
	Policy struct {
		Enabled       bool `json:"automations_enabled"`
		Manage        bool `json:"can_manage_automations"`
		ReadActors    bool `json:"allow_read_access_triggers"`
		TriggerScoped bool `json:"require_trigger_scoped_writes"`
	}
	Tools, Events map[string]bool
}

func (c *Client) Catalog(ctx context.Context) (*Catalog, error) {
	catalog := &Catalog{Tools: map[string]bool{}, Events: map[string]bool{}}
	if err := c.request(ctx, "GET", "automations/configuration", nil, &catalog.Policy); err != nil {
		return nil, err
	}
	if !catalog.Policy.Enabled || !catalog.Policy.Manage {
		return nil, fmt.Errorf("automations are disabled or you cannot manage them")
	}
	var events []struct{ ID string }
	if err := c.request(ctx, "GET", "automations/available-triggers", nil, &events); err != nil {
		return nil, err
	}
	for _, e := range events {
		catalog.Events[e.ID] = true
	}
	type group struct {
		Name     string
		Tools    []struct{ ID string }
		Wildcard bool `json:"supports_wildcard"`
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
		if g.Wildcard {
			catalog.Tools[g.Name+"/*"] = true
		}
	}
	return catalog, nil
}

func (c *Catalog) Check(a Spec) error {
	if !c.Policy.ReadActors && !a.ActorWrite {
		return fmt.Errorf("repository policy requires require_actor_write_permission: true")
	}
	for event, o := range a.Triggers {
		if !c.Events[event] {
			return fmt.Errorf("trigger %q is unavailable", event)
		}
		if event != "interval" && c.Policy.TriggerScoped && o["write_scope"] == "repository" {
			return fmt.Errorf("repository policy requires trigger-scoped writes")
		}
	}
	for _, t := range a.Tools {
		if !c.Tools[t] {
			return fmt.Errorf("tool %q is unavailable", t)
		}
	}
	return nil
}
