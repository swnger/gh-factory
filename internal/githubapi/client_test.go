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

func testClient(t *testing.T, handle func(*http.Request) string) *Client {
	t.Helper()
	rest, err := api.NewRESTClient(api.ClientOptions{
		Host: "github.com", AuthToken: "test", Transport: transport(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(handle(req))), Request: req}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return &Client{rest: rest, base: "agents/repos/test/repo/"}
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
	rest, err := api.NewRESTClient(api.ClientOptions{Host: "github.com", AuthToken: "test", Transport: transport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 422, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"message":"unsupported trigger"}`)), Request: req}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	c := Client{rest: rest, base: "agents/repos/test/repo/"}
	_, err = c.CreateAutomation(t.Context(), Create{})
	var httpErr *api.HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != 422 {
		t.Fatalf("expected definite rejection for create recovery, got %v", err)
	}
}
