package githubapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"

	"github.com/cli/go-gh/v2/pkg/api"
)

const Version = "2026-03-10"

type Client struct {
	rest *api.RESTClient
	base string
}

func New(repo Repo) (*Client, error) {
	rest, err := api.NewRESTClient(api.ClientOptions{
		Host: "github.com", Headers: map[string]string{"X-GitHub-Api-Version": Version},
	})
	if err != nil {
		return nil, err
	}
	return &Client{rest, "agents/repos/" + repo.String() + "/"}, nil
}

func (c *Client) request(ctx context.Context, method, path string, input, result any) error {
	var body io.Reader
	if input != nil {
		b, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	if err := c.rest.DoWithContext(ctx, method, c.base+path, body, result); err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	return nil
}

func (c *Client) Automation(ctx context.Context, id string, membership bool) (Automation, error) {
	var a Automation
	path := "automations/" + url.PathEscape(id)
	if membership {
		path += "?is_tag_membership_included=true"
	}
	err := c.request(ctx, "GET", path, nil, &a)
	if err == nil && (a.ID != id || a.Prompt == "") {
		err = fmt.Errorf("incomplete automation detail for %s", id)
	}
	if err == nil && membership && a.MembershipVersion == "" {
		err = fmt.Errorf("GitHub omitted membership information for %s", id)
	}
	return a, err
}

func (c *Client) ListIDs(ctx context.Context, group string) ([]string, error) {
	var ids []string
	seen := map[string]bool{}
	for page := 1; ; page++ {
		var result struct {
			Automations []struct{ ID string }
			Total       *int `json:"total_count"`
		}
		path := fmt.Sprintf("automations?per_page=100&page=%d", page)
		if group != "" {
			path += "&tag_id=" + url.QueryEscape(group)
		}
		if err := c.request(ctx, "GET", path, nil, &result); err != nil {
			return nil, err
		}
		if result.Total == nil || result.Automations == nil {
			return nil, fmt.Errorf("incomplete automation listing on page %d", page)
		}
		for _, a := range result.Automations {
			if a.ID == "" || seen[a.ID] {
				return nil, fmt.Errorf("missing or duplicate ID on page %d; retry pull", page)
			}
			seen[a.ID] = true
			ids = append(ids, a.ID)
		}
		if len(ids) >= *result.Total {
			return ids, nil
		}
		if len(result.Automations) == 0 {
			return nil, fmt.Errorf("automation listing ended before total_count; retry pull")
		}
	}
}

func (c *Client) CreateAutomation(ctx context.Context, a Create) (string, error) {
	var result struct{ ID string }
	err := c.request(ctx, "POST", "automations", a, &result)
	if err == nil && result.ID == "" {
		err = fmt.Errorf("automation creation returned no ID")
	}
	return result.ID, err
}

func (c *Client) UpdateAutomation(ctx context.Context, id string, spec Spec) error {
	return c.request(ctx, "PATCH", "automations/"+url.PathEscape(id), spec, nil)
}

func (c *Client) Group(ctx context.Context, id string) (Group, error) {
	var g Group
	err := c.request(ctx, "GET", "automation-tags/"+url.PathEscape(id), nil, &g)
	if err == nil && (g.ID != id || g.Version == "") {
		err = fmt.Errorf("incomplete group detail for %s", id)
	}
	return g, err
}

func (c *Client) CreateGroup(ctx context.Context, spec GroupSpec, key string) (Group, error) {
	var g Group
	err := c.request(ctx, "POST", "automation-tags", struct {
		GroupSpec
		Key string `json:"idempotency_key"`
	}{spec, key}, &g)
	if err == nil && (g.ID == "" || g.Version == "") {
		err = fmt.Errorf("incomplete response creating group")
	}
	return g, err
}

func (c *Client) UpdateGroup(ctx context.Context, group Group, spec GroupSpec) error {
	return c.request(ctx, "PATCH", "automation-tags/"+url.PathEscape(group.ID), struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Version     string `json:"expected_tag_version"`
	}{spec.Name, spec.Description, group.Version}, nil)
}

func (c *Client) Membership(ctx context.Context, id, tag, version string, attach bool) (string, error) {
	if version == "" {
		return "", fmt.Errorf("missing membership version for %s", id)
	}
	path := "automations/" + url.PathEscape(id) + "/tags/" + url.PathEscape(tag)
	var result struct{ Version string }
	method := "PUT"
	var input any = map[string]string{"expected_tag_membership_version": version}
	if !attach {
		method, input = "DELETE", nil
		path += "?expected_tag_membership_version=" + url.QueryEscape(version)
	}
	err := c.request(ctx, method, path, input, &result)
	if err == nil && result.Version == "" {
		err = fmt.Errorf("missing membership version in %s response for %s", method, id)
	}
	return result.Version, err
}
