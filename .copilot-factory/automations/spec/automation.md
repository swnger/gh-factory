---
displayName: Factory / Specification
stage: spec
enabled: true
triggers:
  - provider: github
    event: issue_labeled
    filter:
      labels: ["factory:needs-spec"]
      query: "is:open"
    x-copilot:
      allow_copilot_triggers: true
x-copilot:
  tools:
    - github/issue_read
    - github/search_pull_requests
    - github/get_file_contents
    - github/add_issue_comment
    - github/update_issue_labels
---
Check that the planning request is current. A direct request must include the issue context.
