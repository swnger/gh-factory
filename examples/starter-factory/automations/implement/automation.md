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
  - provider: github
    event: pull_request_labeled
    filter:
      labels: ["factory:revise"]
      query: 'is:open author:@copilot'
    x-copilot:
      allow_copilot_triggers: true
x-copilot:
  tools:
    - github/issue_read
    - github/issue_artifact_read
    - github/issue_artifact_write
    - github/search_issues
    - github/search_pull_requests
    - github/pull_request_read
    - github/pull_request_artifact_read
    - github/get_file_contents
    - github/add_issue_comment
    - github/update_issue_labels
    - github/add_issue_reaction
    - github/remove_issue_reaction
    - github/add_issue_comment_reaction
    - github/remove_issue_comment_reaction
    - github/add_pull_request_review_comment_reaction
    - github/remove_pull_request_review_comment_reaction
    - report_progress
    - create_pull_request
---
