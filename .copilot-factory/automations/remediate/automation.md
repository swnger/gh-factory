---
displayName: Factory / Revision
stage: remediate
enabled: true
triggers:
  - provider: github
    event: pull_request_labeled
    filter:
      labels: ["factory:revise"]
      query: 'is:open author:app/copilot-swe-agent head:copilot/task-'
    x-copilot:
      allow_copilot_triggers: false
x-copilot:
  tools:
    - github/pull_request_read
    - github/search_issues
    - github/issue_read
    - github/get_file_contents
    - github/add_issue_comment
    - report_progress
---
Require the PR label event from the human maintainer who requested the revision. Reject a manual request.
