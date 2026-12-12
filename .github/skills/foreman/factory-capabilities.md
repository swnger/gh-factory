# Factory capabilities

Repository `swnger/gh-factory` · shared ownership · local desired configuration.
All eight definitions are enabled. All require actor write access, use trigger
write scope and disable continuous history. Model `gpt-6.2-sol`, high reasoning.
These settings do not confirm a live deployment.

| Slug | Display name | Event | Filter or input | Copilot events |
|---|---|---|---|---|
| implement | Factory / Implementation | issue_labeled | `factory:ready`, `is:open` | No |
| observer | Factory / Observer | automation_failed | triage, spec, implement | Yes |
| observer | Factory / Observer | cron_fired | `15 7 * * *` UTC | N/A |
| pr-observer | Factory / PR failures | automation_failed | review, verify, remediate | Yes |
| remediate | Factory / Revision | pull_request_labeled | `factory:revise`, `is:open in:body "Factory issue"` | No |
| review | Factory / Review | pull_request_opened | `is:open in:body "Factory issue"` | Yes |
| review | Factory / Review | pull_request_synchronize | `is:open in:body "Factory issue"` | Yes |
| spec | Factory / Specification | issue_labeled | `factory:needs-spec`, `is:open` | Yes |
| triage | Factory / Triage | issue_opened | `is:open` | Yes |
| triage | Factory / Triage | issue_labeled | `factory:triage`, `is:open` | Yes |
| verify | Factory / Verification | pull_request_opened | `is:open in:body "Factory issue"` | Yes |
| verify | Factory / Verification | pull_request_synchronize | `is:open in:body "Factory issue"` | Yes |

## Configured tools

| Slug | Tool IDs |
|---|---|
| implement | github/issue_read, github/search_pull_requests, github/pull_request_read, github/get_file_contents, github/add_issue_comment, report_progress, create_pull_request |
| observer | github/search_issues, github/search_pull_requests, github/issue_read, github/pull_request_read |
| pr-observer | github/pull_request_read, github/issue_read |
| remediate | github/pull_request_read, github/issue_read, github/get_file_contents, github/add_issue_comment, report_progress |
| review | github/pull_request_read, github/issue_read, github/get_file_contents, github/add_issue_comment |
| spec | github/issue_read, github/search_pull_requests, github/get_file_contents, github/add_issue_comment, github/update_issue_labels |
| triage | github/issue_read, github/search_issues, github/search_pull_requests, github/get_file_contents, github/add_issue_comment, github/update_issue_labels |
| verify | github/pull_request_read, github/issue_read, github/get_file_contents, github/add_issue_comment |
