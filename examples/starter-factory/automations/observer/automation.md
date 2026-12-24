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
Flag partial results after a failed run. In the daily scan, report up to three approval, publication or review problems, including requests stalled for over 24 hours. Limit the scan to 20 open factory issues and 20 PRs, oldest update first.
