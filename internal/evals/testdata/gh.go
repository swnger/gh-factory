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
	if len(args) < 8 || strings.Join(args[:6], " ") != "api --hostname github.com --method GET -H" || !strings.HasPrefix(args[6], "X-GitHub-Api-Version: ") {
		os.Exit(1)
	}
	switch strings.Join(args[7:], " ") {
	case "repos/a/b/issues/7":
		fmt.Println(`{"html_url":"https://github.com/a/b/issues/7"}`)
	case "repos/a/b/issues/8":
		fmt.Println(`{"html_url":"https://github.com/a/b/pull/8"}`)
	case "repos/a/b/issues/7/comments?per_page=100 --paginate --slurp":
		fmt.Println(`[[],[{"id":22,"html_url":"https://github.com/a/b/issues/7#issuecomment-22","user":{"login":"Copilot"},"created_at":"2025-01-01T00:01:00Z","updated_at":"2025-01-01T00:01:00Z","body":"## Factory triage\nBOUNDED"}]]`)
	case "repos/a/b/pulls/8":
		fmt.Println(`{"id":8000000008,"html_url":"https://github.com/a/b/pull/8"}`)
	case "repos/a/b/pulls/8/commits?per_page=100 --paginate --slurp":
		fmt.Println(`[[{"sha":"0123456789abcdef0123456789abcdef01234567"}]]`)
	case "repos/a/b/issues/8/comments?per_page=100 --paginate --slurp":
		fmt.Println(`[[],[{"id":23,"html_url":"https://github.com/a/b/pull/8#issuecomment-23","user":{"login":"Copilot"},"created_at":"2025-01-01T00:04:00Z","updated_at":"2025-01-01T00:04:00Z","body":"## Factory verify 0123456789abcdef0123456789abcdef01234567\nPASS"}]]`)
	case "repos/a/b/issues/7/events?per_page=100 --paginate --slurp", "repos/a/b/issues/8/events?per_page=100 --paginate --slurp":
		fmt.Println(`[[]]`)
	case "agents/repos/a/b/tasks?per_page=100 --paginate --slurp":
		fmt.Println(`[{"tasks":[
			{"id":"other","name":"Running automation \"Factory / Triage\" for issue #70"},
			{"id":"wrong-pull","name":"Running automation \"Factory / Verification\" for updated pull request #8","artifacts":[{"type":"pull","data":{"id":8}}]},
			{"id":"verify","name":"Running automation \"Factory / Verification\" for updated pull request #8","artifacts":[{"type":"pull","data":{"id":8000000008}}]}
		]},{"tasks":[{"id":"task","name":"Running automation \"Factory / Triage\" for new issue #7"}]}]`)
	case "agents/repos/a/b/tasks/task":
		fmt.Println(`{"id":"task","name":"Running automation \"Factory / Triage\" for new issue #7","session_count":1,"sessions":[{"id":"attempt","prompt":"original trigger","created_at":"2025-01-01T00:00:00Z","completed_at":"2025-01-01T00:02:00Z"}]}`)
	case "agents/repos/a/b/tasks/verify":
		fmt.Println(`{"id":"verify","name":"Running automation \"Factory / Verification\" for updated pull request #8","artifacts":[{"type":"pull","data":{"id":8000000008}}],"session_count":1,"sessions":[{"id":"pr-attempt","created_at":"2025-01-01T00:03:00Z","completed_at":"2025-01-01T00:05:00Z"}]}`)
	default:
		os.Exit(2)
	}
}
