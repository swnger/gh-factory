package githubapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/cli/go-gh/v2/pkg/api"
)

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestCloudAPIHost(t *testing.T) {
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_TOKEN", "fixture")
	t.Setenv("GH_HOST", "other.ghe.com")
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	for host, visibility := range map[string]string{"github.com": "private", "octo.ghe.com": "internal"} {
		repo, err := ParseRepo(host + "/a/b")
		if err != nil {
			t.Fatal(err)
		}
		http.DefaultTransport = transport(func(req *http.Request) (*http.Response, error) {
			if req.URL.Scheme != "https" || req.URL.Host != "api."+host || req.Header.Get("Authorization") != "token fixture" || req.Header.Get("X-GitHub-Api-Version") != Version {
				t.Fatalf("wrong destination, auth or version for %s: %s", host, req.URL)
			}
			var body string
			res := &http.Response{StatusCode: 200, Request: req, Header: http.Header{}}
			switch req.Method + " " + req.URL.Path {
			case "GET /repos/a/b":
				body = `{"visibility":"` + visibility + `"}`
			case "GET /repos/a/b/copilot/cloud-agent/configuration":
				body = `{"is_automations_enabled":true}`
			case "GET /agents/repos/a/b/automations/configuration":
				body = `{"automations_enabled":true}`
			case "GET /agents/repos/a/b/automations/available-triggers":
				body = `[]`
			case "GET /agents/repos/a/b/automations/available-tools":
				body = `{}`
			case "POST /agents/repos/a/b/automations":
				res.StatusCode = http.StatusTemporaryRedirect
				res.Header.Set("Location", "https://api.other.ghe.com/agents/repos/a/b/automations")
			default:
				t.Fatalf("unexpected request %s", req.URL)
			}
			res.Body = io.NopCloser(strings.NewReader(body))
			return res, nil
		})
		client, err := NewForSetup(t.Context(), repo)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.Catalog(t.Context()); err != nil {
			t.Fatal(err)
		}
		var httpErr *api.HTTPError
		if _, err := client.CreateAutomation(t.Context(), Create{}); !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusTemporaryRedirect {
			t.Fatalf("expected a rejected cross-host redirect, got %v", err)
		}
	}
}

func testClient(t *testing.T, handle func(*http.Request) string) *Client {
	t.Helper()
	return testClientWithStatus(t, http.StatusOK, handle)
}

func testClientWithStatus(t *testing.T, status int, handle func(*http.Request) string) *Client {
	t.Helper()
	client, err := api.NewHTTPClient(api.ClientOptions{
		Host: "github.com", AuthToken: "test", Transport: transport(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(handle(req))), Request: req}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return &Client{http: client, repo: Repo{Owner: "test", Name: "repo"}}
}

func TestCatalogChecksRepositoryToolPolicy(t *testing.T) {
	c := testClient(t, func(req *http.Request) string {
		switch req.URL.Path {
		case "/repos/test/repo/copilot/cloud-agent/configuration":
			return `{"is_automations_enabled":true,"require_write_access_for_automation_triggers":true}`
		case "/agents/repos/test/repo/automations/configuration":
			return `{"automations_enabled":true,"can_manage_automations":true}`
		case "/agents/repos/test/repo/automations/available-triggers":
			return `[{"id":"issue_opened"}]`
		case "/agents/repos/test/repo/automations/available-tools":
			return `{"tool_groups":[{"id":"issues","tools":[{"id":"github/issue_read"}]}],"mcp_servers":[{"name":"sentry","tools":[],"supports_wildcard":true},{"name":"linear","tools":[{"id":"linear/list_issues"}],"supports_wildcard":false}]}`
		default:
			t.Fatalf("unexpected request %s", req.URL)
			return ""
		}
	})
	catalog, err := c.Catalog(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	valid := Spec{
		ActorWrite: true,
		Triggers:   Triggers{"issue_opened": {}},
		Tools:      []string{"github/issue_read", "sentry/not_discovered", "sentry/*", "linear/list_issues"},
	}
	if err := catalog.Check(valid); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"github/not_a_real_tool", "missing/list_issues", "sentry/", "sentry/a/b", "linear/not_allowlisted", "linear/*"} {
		valid.Tools = []string{tool}
		if err := catalog.Check(valid); err == nil {
			t.Errorf("expected %q to be rejected", tool)
		}
	}
	valid.Tools = nil
	valid.ActorWrite = false
	if err := catalog.Check(valid); err == nil {
		t.Fatal("expected the live actor write policy to be enforced")
	}
}

func TestPolicyAccessErrorNamesPermission(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound} {
		c := testClientWithStatus(t, status, func(*http.Request) string { return `{"message":"not accessible"}` })
		_, err := c.Catalog(t.Context())
		var httpErr *api.HTTPError
		if !errors.As(err, &httpErr) || httpErr.StatusCode != status || !strings.Contains(err.Error(), "Copilot agent settings") {
			t.Fatalf("expected permission guidance and original HTTP %d: %v", status, err)
		}
	}
}

func TestPaginatedGroupListing(t *testing.T) {
	c := testClient(t, func(req *http.Request) string {
		if req.URL.Query().Get("tag_id") != "group" {
			t.Fatalf("missing group filter: %s", req.URL)
		}
		switch req.URL.Query().Get("page") {
		case "1":
			return `{"total_count":2,"automations":[{"id":"a"}]}`
		case "2":
			return `{"total_count":2,"automations":[{"id":"b"}]}`
		default:
			t.Fatal("unexpected page")
			return ""
		}
	})
	ids, err := c.ListIDs(t.Context(), "group")
	if err != nil || !reflect.DeepEqual(ids, []string{"a", "b"}) {
		t.Fatalf("ids %v, err %v", ids, err)
	}
}

func TestGroupAccessPreflight(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"empty catalog", http.StatusOK, `{"tags":[],"total_count":0}`, ""},
		{"missing catalog", http.StatusOK, `{"total_count":0}`, "incomplete automation group catalog"},
		{"missing total", http.StatusOK, `{"tags":[]}`, "incomplete automation group catalog"},
		{"rollout gate", http.StatusNotFound, "", "public endpoint rollout gate"},
		{"permission denied", http.StatusForbidden, `{"message":"not accessible"}`, "token permissions"},
		{"storage unavailable", http.StatusServiceUnavailable, `{"message":"temporarily unavailable"}`, "temporarily unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testClientWithStatus(t, tc.status, func(req *http.Request) string {
				if req.Method != "GET" || req.URL.Path != "/agents/repos/test/repo/automation-tags" || req.URL.Query().Get("per_page") != "1" {
					t.Fatalf("unexpected preflight request: %s %s", req.Method, req.URL)
				}
				return tc.body
			})
			err := c.CheckGroupAccess(t.Context())
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
			if tc.status != http.StatusOK {
				var httpErr *api.HTTPError
				if !errors.As(err, &httpErr) || httpErr.StatusCode != tc.status {
					t.Fatalf("lost original HTTP %d: %v", tc.status, err)
				}
			}
		})
	}
}

func TestVersionedMembership(t *testing.T) {
	c := testClient(t, func(req *http.Request) string {
		switch req.Method {
		case "DELETE":
			if req.URL.Query().Get("expected_tag_membership_version") != "v+1" || !strings.HasSuffix(req.URL.Path, "/tags/old") {
				t.Fatal(req.URL)
			}
			return `{"version":"v+2"}`
		case "PUT":
			var body map[string]string
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body["expected_tag_membership_version"] != "v+2" || !strings.HasSuffix(req.URL.Path, "/tags/new") {
				t.Fatal(req.URL, body)
			}
			return `{"version":"v+3"}`
		default:
			t.Fatalf("unexpected method %s", req.Method)
			return ""
		}
	})
	v, err := c.Membership(t.Context(), "a", "old", "v+1", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Membership(t.Context(), "a", "new", v, true); err != nil {
		t.Fatal(err)
	}
}

func TestHTTPFailureRemainsDiscoverable(t *testing.T) {
	c := testClientWithStatus(t, 422, func(*http.Request) string { return `{"message":"unsupported trigger"}` })
	_, err := c.CreateAutomation(t.Context(), Create{})
	var httpErr *api.HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != 422 {
		t.Fatalf("expected definite rejection for create recovery, got %v", err)
	}
}

func TestDeleteAutomationResponse(t *testing.T) {
	for _, status := range []int{http.StatusNoContent, http.StatusAccepted, http.StatusNotFound} {
		c := testClientWithStatus(t, status, func(req *http.Request) string {
			if req.Method != "DELETE" || req.URL.Path != "/agents/repos/test/repo/automations/locked-id" || req.URL.RawQuery != "" || req.Body != nil {
				t.Fatalf("unexpected deletion request: %s %s", req.Method, req.URL)
			}
			return ""
		})
		err := c.DeleteAutomation(t.Context(), "locked-id")
		switch status {
		case http.StatusNoContent:
			if err != nil {
				t.Fatal(err)
			}
		case http.StatusAccepted:
			if err == nil || !strings.Contains(err.Error(), "deletion not confirmed") {
				t.Fatalf("accepted is not confirmed deletion: %v", err)
			}
		case http.StatusNotFound:
			var httpErr *api.HTTPError
			if !errors.As(err, &httpErr) || httpErr.StatusCode != status {
				t.Fatalf("missing or inaccessible automation must remain an error: %v", err)
			}
		}
	}
}

func TestDeleteAutomationRejectsRedirects(t *testing.T) {
	for _, status := range []int{http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var requests []string
			client, err := api.NewHTTPClient(api.ClientOptions{
				Host: "github.com", AuthToken: "test", Transport: transport(func(req *http.Request) (*http.Response, error) {
					requests = append(requests, req.Method+" "+req.URL.Path)
					response := &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("")), Request: req}
					if req.URL.Path == "/agents/repos/test/repo/automations/locked-id" {
						response.StatusCode = status
						response.Header.Set("Location", "/redirected")
					}
					return response, nil
				}),
			})
			if err != nil {
				t.Fatal(err)
			}
			c := &Client{http: client, repo: Repo{Owner: "test", Name: "repo"}}
			err = c.DeleteAutomation(t.Context(), "locked-id")
			var httpErr *api.HTTPError
			if !errors.As(err, &httpErr) || httpErr.StatusCode != status {
				t.Fatalf("redirect must not confirm deletion: err=%v requests=%v", err, requests)
			}
			if !reflect.DeepEqual(requests, []string{"DELETE /agents/repos/test/repo/automations/locked-id"}) {
				t.Fatalf("deletion followed a redirect: %v", requests)
			}

			requests = nil
			if err := c.request(t.Context(), http.MethodGet, "automations/locked-id", nil, nil); err != nil {
				t.Fatalf("ordinary request redirect behavior changed: %v", err)
			}
			if !reflect.DeepEqual(requests, []string{"GET /agents/repos/test/repo/automations/locked-id", "GET /redirected"}) {
				t.Fatalf("ordinary request did not follow its redirect: %v", requests)
			}
		})
	}
}

func TestGroupConflictUsesTopLevelCode(t *testing.T) {
	for _, tc := range []struct {
		body    string
		deleted bool
	}{
		{`{"message":"tag is gone","code":"automation_tag_deleted"}`, true},
		{`{"message":"conflicting state","code":"other_conflict"}`, false},
		{`{"message":"automation_tag_deleted"}`, false},
		{`{"message":"conflict","errors":[{"code":"automation_tag_deleted"}]}`, false},
	} {
		c := testClientWithStatus(t, http.StatusConflict, func(*http.Request) string { return tc.body })
		_, err := c.CreateGroup(t.Context(), GroupSpec{Name: "group"}, "saved-key")
		var httpErr *api.HTTPError
		if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusConflict || errors.Is(err, ErrGroupDeleted) != tc.deleted {
			t.Fatalf("conflict %s: %v", tc.body, err)
		}
	}
}

func TestEffectivePolicyAndCatalogFailures(t *testing.T) {
	c := testClient(t, func(r *http.Request) string {
		if r.Method != "GET" {
			t.Fatal("unexpected write", r)
		}
		switch r.URL.Path {
		case "/repos/test/repo/copilot/cloud-agent/configuration":
			return `{"is_automations_enabled":true}`
		case "/agents/repos/test/repo/automations/configuration":
			return `{"automations_enabled":false,"can_manage_automations":false}`
		default:
			return "unreadable"
		}
	})
	catalog, err := c.Catalog(t.Context())
	if err == nil || !strings.Contains(err.Error(), "automations_enabled=false") || !strings.Contains(err.Error(), "cannot verify triggers") || !strings.Contains(err.Error(), "cannot verify tools") {
		t.Fatalf("missing diagnostic %v", err)
	}
	if err := catalog.Check(Spec{Triggers: Triggers{"issue_opened": {}}, Tools: []string{"unknown"}}); err != nil {
		t.Fatalf("unreadable catalogs cannot reject individual capabilities: %v", err)
	}
}
