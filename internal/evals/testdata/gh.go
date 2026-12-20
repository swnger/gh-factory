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
	if len(args) == 6 && args[0] == "agent-task" && args[1] == "view" && strings.Join(args[3:], " ") == "--log -R "+host+"/a/b" {
		fmt.Print(host + ":" + args[2])
		return
	}
	if len(args) < 8 || strings.Join(args[:6], " ") != "api --hostname "+host+" --method GET -H" || !strings.HasPrefix(args[6], "X-GitHub-Api-Version: ") {
		os.Exit(1)
	}
	switch strings.Join(args[7:], " ") {
	case "repos/a/b/issues/7":
		fmt.Printf(`{"html_url":"https://%s/a/b/issues/7","title":"Check invoice totals","created_at":"2025-01-01T00:00:00Z"}`, host)
	case "repos/a/b/issues/8":
		fmt.Printf(`{"html_url":"https://%s/a/b/pull/8"}`, host)
	case "repos/a/b/issues/7/comments?per_page=100 --paginate --slurp":
		fmt.Printf(`[[],[{"id":22,"html_url":"https://%s/a/b/issues/7#issuecomment-22","user":{"login":"Copilot"},"created_at":"2025-01-01T00:01:00Z","updated_at":"2025-01-01T00:01:00Z","body":"bug: check rounding when adding invoice lines."}]]`, host)
	case "repos/a/b/pulls/8":
		fmt.Printf(`{"id":8000000008,"html_url":"https://%s/a/b/pull/8"}`, host)
	case "repos/a/b/pulls/8/commits?per_page=100 --paginate --slurp":
		fmt.Println(`[[{"sha":"0123456789abcdef0123456789abcdef01234567"}]]`)
	case "repos/a/b/issues/8/comments?per_page=100 --paginate --slurp":
		fmt.Printf(`[[],[{"id":23,"html_url":"https://%s/a/b/pull/8#issuecomment-23","user":{"login":"Copilot"},"created_at":"2025-01-01T00:04:00Z","updated_at":"2025-01-01T00:04:00Z","body":"## Factory verify 0123456789abcdef0123456789abcdef01234567\nPASS"}]]`, host)
	case "repos/a/b/issues/7/events?per_page=100 --paginate --slurp", "repos/a/b/issues/8/events?per_page=100 --paginate --slurp":
		fmt.Println(`[[]]`)
	case "agents/repos/a/b/tasks?per_page=100 --paginate --slurp":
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
