---
displayName: Factory / Implementation
stage: implement
enabled: true
triggers:
  - provider: github
    event: issue_labeled
    filter:
      labels: ["factory:ready"]
      query: "is:open"
    x-copilot:
      allow_copilot_triggers: false
x-copilot:
  tools:
    - github/issue_read
    - github/search_pull_requests
    - github/pull_request_read
    - github/get_file_contents
    - github/add_issue_comment
    - report_progress
    - create_pull_request
---
Require the issue label event and a human decision. Reject a manual request.
