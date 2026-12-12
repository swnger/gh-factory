---
displayName: Factory / Triage
stage: triage
enabled: true
triggers:
  - provider: github
    event: issue_opened
    filter:
      query: "is:open"
    x-copilot:
      allow_copilot_triggers: true
  - provider: github
    event: issue_labeled
    filter:
      labels: ["factory:triage"]
      query: "is:open"
    x-copilot:
      allow_copilot_triggers: true
x-copilot:
  tools:
    - github/issue_read
    - github/search_issues
    - github/search_pull_requests
    - github/get_file_contents
    - github/add_issue_comment
    - github/update_issue_labels
---
Investigate a new issue once. For an existing issue, require a new investigation request.
