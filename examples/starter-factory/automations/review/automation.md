---
displayName: Factory / Review
stage: review
enabled: true
triggers:
  - provider: github
    event: automation_completed
    filter:
      automation_ids: [implement]
    x-copilot:
      allow_copilot_triggers: true
  - provider: github
    event: pull_request_labeled
    filter:
      labels: ["factory:review"]
      query: 'is:open author:@copilot'
    x-copilot:
      allow_copilot_triggers: false
x-copilot:
  tools:
    - github/pull_request_read
    - github/issue_artifact_read
    - github/pull_request_artifact_read
    - github/pull_request_artifact_write
    - upload_attachment
    - github/search_issues
    - github/search_pull_requests
    - github/issue_read
    - github/get_file_contents
    - github/add_issue_comment
    - github/update_issue_labels
    - github/add_issue_reaction
    - github/remove_issue_reaction
---
