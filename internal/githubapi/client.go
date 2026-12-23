package githubapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/cli/go-gh/v2/pkg/api"
)

const Version = "2026-03-10"

var ErrGroupDeleted = errors.New("the group previously created with this key was deleted")

type Client struct {
	http *http.Client
	repo Repo
}

func New(repo Repo) (*Client, error) {
	client, err := api.NewHTTPClient(api.ClientOptions{
		Host: repo.Hostname(), Headers: map[string]string{"X-GitHub-Api-Version": Version},
	})
	if err != nil {
		return nil, err
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || req.URL.Host != via[0].URL.Host || len(via) >= 10 {
			return http.ErrUseLastResponse
		}
		return nil
	}
	return &Client{http: client, repo: repo}, nil
}

func (c *Client) request(ctx context.Context, method, path string, input, result any) error {
	return c.do(ctx, method, "agents/repos/"+c.repo.FullName()+"/"+path, input, result)
}

func (c *Client) do(ctx context.Context, method, endpoint string, input, result any) error {
	var body io.Reader
	if input != nil {
		b, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api."+c.repo.Hostname()+"/"+endpoint, body)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, endpoint, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %w", method, endpoint, responseError(resp))
	}
	if method == http.MethodDelete && result == nil && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("%s %s: deletion not confirmed (expected HTTP 204, got %d)", method, endpoint, resp.StatusCode)
	}
	if result != nil && resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusResetContent {
		if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
			return fmt.Errorf("%s %s: %w", method, endpoint, err)
		}
	}
	return nil
}

// Status returns the status from a GitHub HTTP error, or 0 for other errors.
func Status(err error) int {
	var httpErr *api.HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.StatusCode
	}
	return 0
}

func responseError(resp *http.Response) error {
	if resp.StatusCode != http.StatusConflict {
		return api.HandleHTTPError(resp)
	}
	// go-gh preserves the HTTP status and validation errors but not the top-level conflict code.
	var body bytes.Buffer
	copy := *resp
	copy.Body = io.NopCloser(io.TeeReader(resp.Body, &body))
	err := api.HandleHTTPError(&copy)
	var conflict struct{ Code string }
	if json.Unmarshal(body.Bytes(), &conflict) == nil && conflict.Code == "automation_tag_deleted" {
		return fmt.Errorf("%w: %w", ErrGroupDeleted, err)
	}
	return err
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
				return nil, fmt.Errorf("missing or duplicate ID on page %d; run the command again", page)
			}
			seen[a.ID] = true
			ids = append(ids, a.ID)
		}
		if len(ids) >= *result.Total {
			return ids, nil
		}
		if len(result.Automations) == 0 {
			return nil, fmt.Errorf("automation listing ended before total_count; run the command again")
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

func (c *Client) DeleteAutomation(ctx context.Context, id string) error {
	httpClient := *c.http
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	client := *c
	client.http = &httpClient
	return client.request(ctx, "DELETE", "automations/"+url.PathEscape(id), nil, nil)
}

func (c *Client) CheckGroupAccess(ctx context.Context) error {
	var catalog struct {
		Tags  []Group `json:"tags"`
		Total *int    `json:"total_count"`
	}
	if err := c.request(ctx, "GET", "automation-tags?per_page=1", nil, &catalog); err != nil {
		if s := Status(err); s == http.StatusForbidden || s == http.StatusNotFound {
			return fmt.Errorf("cannot access automation groups for %s through GitHub's public REST API; check group API availability and token permissions (an empty-body 404 can indicate a public endpoint rollout gate, even when groups work in Copilot): %w", c.repo, err)
		}
		return err
	}
	if catalog.Tags == nil || catalog.Total == nil {
		return fmt.Errorf("incomplete automation group catalog for %s", c.repo)
	}
	return nil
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
