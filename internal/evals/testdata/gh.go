// Stand-in for gh on both Windows and Unix. Paginated responses include
// unrelated activity before the matching task and its report.
package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	args := os.Args[1:]
	host := os.Getenv("TEST_GH_HOST")
	if len(args) == 10 && strings.Join(args[:9], " ") == "api --hostname "+host+" graphql -f owner=a -f repo=b -f" {
		if strings.Count(args[9], "{") != strings.Count(args[9], "}") || !strings.Contains(args[9], "links:") {
			os.Exit(1)
		}
		fmt.Println(`{"data":{"repository":{"n7":{"number":7,"title":"Check invoice totals","links":{"nodes":[{"number":8,"repository":{"nameWithOwner":"a/b"},"back":{"nodes":[{"number":7,"repository":{"nameWithOwner":"a/b"}}]}}]}},"n8":{"number":8,"title":"Fix invoice rounding"},"n9":{"number":9,"title":"Clarify the refund policy"}}}}`)
		return
	}
	if len(args) == 14 && strings.Join(args[:10], " ") == "api --hostname "+host+" graphql --paginate --slurp -f owner=a -f repo=b" {
		query := args[13]
		if !strings.HasPrefix(query, "query=query(") || !strings.Contains(query, "label(name:$label)") || !strings.Contains(query, "after:$endCursor") || !strings.Contains(query, "includeClosedPrs:true") {
			os.Exit(1)
		}
		const page = `{"data":{"repository":{"label":{"items":{"nodes":[%s]}}}}}`
		const pair = `{"number":%d,"links":{"nodes":[{"number":%d,"repository":{"nameWithOwner":"A/B"},"back":{"nodes":[{"number":%d,"repository":{"nameWithOwner":"a/b"}}]}}]}}`
		var rows []string
		if os.Getenv("TEST_SYNC") == "removed" {
			fmt.Println(`[{"data":{"repository":{"label":null}}}]`)
			return
		}
		switch {
		case strings.Contains(query, "items: issues(") && strings.Contains(query, "states:[OPEN,CLOSED]"):
			if args[11] == "label=eval: candidate" {
				rows = append(rows, fmt.Sprintf(page, fmt.Sprintf(pair, 7, 8, 7)))
				rows = append(rows, fmt.Sprintf(page, `{"number":9,"links":{"nodes":[{"number":8,"repository":{"nameWithOwner":"a/elsewhere"}}]}}`))
			}
		case strings.Contains(query, "items: pullRequests(") && strings.Contains(query, "states:[OPEN,CLOSED,MERGED]"):
			if args[11] == "label=save for review" || os.Getenv("TEST_SYNC") == "both" {
				rows = append(rows, fmt.Sprintf(page, fmt.Sprintf(pair, 8, 7, 8)))
			}
		default:
			os.Exit(1)
		}
		if len(rows) == 0 {
			rows = append(rows, fmt.Sprintf(page, ""))
		}
		fmt.Println("[" + strings.Join(rows, ",") + "]")
		return
	}
	if len(args) == 6 && args[0] == "agent-task" && args[1] == "view" && strings.Join(args[3:], " ") == "--log -R "+host+"/a/b" {
		if args[2] == "summary" && os.Getenv("TEST_LIVE") == "yes" {
			fmt.Println("Bash: Run tests\n$ npm test\n  <shellId: test completed with exit code 1>")
			return
		}
		fmt.Print(host + ":" + args[2])
		return
	}
	if len(args) < 8 || strings.Join(args[:6], " ") != "api --hostname "+host+" --method GET -H" || !strings.HasPrefix(args[6], "X-GitHub-Api-Version: ") {
		os.Exit(1)
	}
	if strings.Contains(args[7], "/tasks?per_page=100&sort=updated_at&direction=desc&is_archived=") {
		if os.Getenv("TEST_LIVE") == "limit" {
			fmt.Fprintln(os.Stderr, "HTTP 429: rate limit")
			os.Exit(1)
		}
		if strings.Contains(args[7], "is_archived=true") {
			fmt.Println(`{"tasks":[]}`)
			return
		}
		if os.Getenv("TEST_LIVE") == "pages" {
			var tasks []string
			switch {
			case strings.HasSuffix(args[7], "&page=1"):
				for i := range 100 {
					tasks = append(tasks, fmt.Sprintf(`{"id":"t%d","state":"completed","created_at":"2025-01-02T00:00:00Z"}`, i))
				}
			case strings.HasSuffix(args[7], "&page=2"):
				tasks = []string{`{"id":"t99","state":"completed"}`, `{"id":"pending","state":"queued","created_at":"2025-01-01T00:00:00Z"}`}
			default:
				os.Exit(1)
			}
			fmt.Println(`{"tasks":[` + strings.Join(tasks, ",") + `]}`)
			return
		}
		const triage = `{"id":"task","name":"Running automation \"Issue Triage\" for new issue #7","state":"completed","session_count":1,"updated_at":"2025-01-01T00:02:00Z"}`
		const follow = `{"id":"follow","name":"Running automation \"PR Follow-up\" after another automation","state":"completed","session_count":1,"updated_at":"2025-01-02T00:02:00Z"}`
		const verify = `{"id":"verify","name":"Running automation \"Factory / Verification\" for updated pull request #8","state":"completed","session_count":1,"updated_at":"2025-01-01T00:05:00Z"}`
		switch strings.Split(args[7], "?")[0] {
		case "agents/repos/a/b/automations/alpha/tasks":
			fmt.Println(`{"tasks":[` + triage + `]}`)
		case "agents/repos/a/b/automations/beta/tasks":
			fmt.Println(`{"tasks":[` + follow + `]}`)
		case "agents/repos/a/b/automations/gamma/tasks":
			fmt.Println(`{"tasks":[` + verify + `]}`)
		case "agents/repos/a/b/tasks":
			fmt.Println(`{"tasks":[` + triage + `,` + follow + `,` + verify + `,{"id":"duplicate","name":"Running automation \"Issue Triage\" for new issue #7","session_count":1,"state":"failed","created_at":"2025-01-03T00:00:00Z"},{"id":"manual","name":"Update the setup guide","state":"in_progress","session_count":1,"updated_at":"2025-01-04T00:00:00Z"}]}`)
		default:
			os.Exit(1)
		}
		return
	}
	switch strings.Join(args[7:], " ") {
	case "agents/repos/a/b/tasks/pending":
		fmt.Println(`{"id":"pending","state":"queued","session_count":0,"sessions":[]}`)
	case "agents/repos/a/b/tasks/manual":
		fmt.Println(`{"id":"manual","name":"Update the setup guide","session_count":1,"sessions":[{"id":"manual-1","state":"in_progress","created_at":"2025-01-04T00:00:00Z"}]}`)
	case "agents/repos/a/b/tasks/duplicate":
		fmt.Println(`{"id":"duplicate","name":"Running automation \"Issue Triage\" for new issue #7","session_count":1,"sessions":[{"id":"unrelated","state":"failed","created_at":"2025-01-03T00:00:00Z"}]}`)
	case "repos/a/b/issues/7":
		fmt.Printf(`{"html_url":"https://%s/a/b/issues/7","title":"Check invoice totals","created_at":"2025-01-01T00:00:00Z","labels":[{"name":"bug"},{"name":"eval: candidate"}]}`, host)
	case "repos/a/b/issues/8":
		fmt.Printf(`{"html_url":"https://%s/a/b/pull/8"}`, host)
	case "repos/a/b/issues/9":
		if os.Getenv("TEST_SYNC") == "fail" {
			os.Exit(1)
		}
		fmt.Printf(`{"html_url":"https://%s/a/b/issues/9","title":"Clarify the refund policy","created_at":"2025-01-03T00:00:00Z","labels":[{"name":"eval: candidate"}]}`, host)
	case "repos/a/b/issues/9/comments?per_page=100 --paginate --slurp", "repos/a/b/issues/9/events?per_page=100 --paginate --slurp":
		fmt.Println(`[[]]`)
	case "repos/a/b/issues/7/comments?per_page=100 --paginate --slurp":
		fmt.Printf(`[[],[{"id":22,"html_url":"https://%s/a/b/issues/7#issuecomment-22","user":{"login":"Copilot"},"created_at":"2025-01-01T00:01:00Z","updated_at":"2025-01-01T00:01:00Z","body":"bug: check rounding when adding invoice lines."}]]`, host)
	case "repos/a/b/pulls/8":
		extra := ""
		if os.Getenv("TEST_SYNC") == "both" {
			extra = `,{"name":"eval: candidate"}`
		}
		fmt.Printf(`{"id":8000000008,"html_url":"https://%s/a/b/pull/8","labels":[{"name":"save for review"}%s]}`, host, extra)
	case "repos/a/b/pulls/8/commits?per_page=100 --paginate --slurp":
		fmt.Println(`[[{"sha":"0123456789abcdef0123456789abcdef01234567"}]]`)
	case "repos/a/b/issues/8/comments?per_page=100 --paginate --slurp":
		fmt.Printf(`[[],[{"id":23,"html_url":"https://%s/a/b/pull/8#issuecomment-23","user":{"login":"Copilot"},"created_at":"2025-01-01T00:04:00Z","updated_at":"2025-01-01T00:04:00Z","body":"## Factory verify 0123456789abcdef0123456789abcdef01234567\nPASS"}]]`, host)
	case "repos/a/b/issues/7/events?per_page=100 --paginate --slurp", "repos/a/b/issues/8/events?per_page=100 --paginate --slurp":
		fmt.Println(`[[]]`)
	case "agents/repos/a/b/tasks?per_page=100 --paginate --slurp":
		if path := os.Getenv("TEST_TASK_LIST"); path != "" {
			f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				os.Exit(1)
			}
			f.Close()
		}
		fmt.Println(`[{"tasks":[
			{"id":"other","name":"Running automation \"Factory / Triage\" for issue #70"},
			{"id":"wrong-pull","name":"Running automation \"Factory / Verification\" for updated pull request #8","artifacts":[{"type":"pull","data":{"id":8}}]},
			{"id":"verify","name":"Running automation \"Factory / Verification\" for updated pull request #8","artifacts":[{"type":"pull","data":{"id":8000000008}}]}
		]},{"tasks":[{"id":"task","name":"Running automation \"Issue Triage\" for new issue #7"}]}]`)
	case "agents/repos/a/b/tasks/task":
		fmt.Println(`{"id":"task","name":"Running automation \"Issue Triage\" for new issue #7","session_count":1,"sessions":[{"id":"attempt","state":"completed","prompt":"original trigger","created_at":"2025-01-01T00:00:00Z","completed_at":"2025-01-01T00:02:00Z"}]}`)
	case "agents/repos/a/b/tasks/verify":
		fmt.Println(`{"id":"verify","name":"Running automation \"Factory / Verification\" for updated pull request #8","artifacts":[{"type":"pull","data":{"id":8000000008}}],"session_count":1,"sessions":[{"id":"pr-attempt","created_at":"2025-01-01T00:03:00Z","completed_at":"2025-01-01T00:05:00Z"}]}`)
	case "agents/repos/a/b/tasks/follow":
		fmt.Println(`{"id":"follow","name":"Running automation \"PR Follow-up\" after another automation","session_count":1,"sessions":[{"id":"summary","state":"completed","created_at":"2025-01-01T00:03:00Z","completed_at":"2025-01-01T00:05:00Z"}]}`)
	default:
		os.Exit(2)
	}
}
