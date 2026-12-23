---
displayName: Factory / Observer
worker: observer
enabled: false
triggers:
  - provider: schedule
    event: cron_fired
    schedule:
      cron: "15 7 * * *"
  - provider: github
    event: automation_failed
    filter:
      reasons: [reported, crashed, timed_out]
      automation_ids: [triage, spec, implement]
    x-copilot:
      allow_copilot_triggers: true
x-copilot:
  tools:
    - github/search_issues
    - github/search_pull_requests
    - github/issue_read
    - github/issue_artifact_read
    - github/pull_request_read
---
For a failed run, check what the worker actually published, including partial changes to a PR.

Daily, scan up to 20 open factory issues and 20 PRs (`is:open author:@copilot head:copilot/task-`), oldest update first. State this limit. Look for:

- Requests or answers waiting over 24 hours, changed approvals or duplicate drafts.
- PRs that can't be traced to an approved proposal or lack review and verification for the current base and head.
- Unfinished corrections or used rounds that don't match published commits.

Report up to three problems in order of impact with wait times, or say none need attention.
