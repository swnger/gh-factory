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
For `automation_failed`, follow the run and item links. Check for partial publication, including a revision on an existing PR.

Daily, scan at most 20 open factory issues and 20 PRs, oldest update first. State this limit. Find PRs with `is:open author:@copilot head:copilot/task-`. Flag:

- Requests or writer replies unanswered for 24 hours, changed approved documents or duplicate drafts.
- Unresolved `Factory publication failed` or missing `Factory implementation` handoffs. Match URL, branch and original commit ancestry, not the PR description.
- Missing `Factory review` verdicts for the current head, base and proposal, stuck `factory:review` or `factory:revise`, or markers and pushes without matching `Factory revision` reports.

Report up to three actionable items with wait times, or say none need attention.
