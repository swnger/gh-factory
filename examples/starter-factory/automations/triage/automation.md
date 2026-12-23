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
  - provider: github
    event: issue_comment
    filter:
      query: 'is:open label:"factory:triage-input"'
    x-copilot:
      allow_copilot_triggers: false
x-copilot:
  tools:
    - github/issue_read
    - github/issue_artifact_read
    - github/issue_artifact_write
    - upload_attachment
    - github/search_issues
    - github/search_pull_requests
    - github/get_file_contents
    - github/add_issue_comment
    - github/update_issue_labels
    - github/add_issue_reaction
    - github/remove_issue_reaction
    - github/add_issue_comment_reaction
    - github/remove_issue_comment_reaction
---
