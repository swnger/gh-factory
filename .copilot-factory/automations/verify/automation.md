---
displayName: Factory / Verification
stage: verify
enabled: true
triggers:
  - provider: github
    event: pull_request_opened
    filter:
      query: 'is:open author:app/copilot-swe-agent head:copilot/task-'
    x-copilot:
      allow_copilot_triggers: true
  - provider: github
    event: pull_request_synchronize
    filter:
      query: 'is:open author:app/copilot-swe-agent head:copilot/task-'
    x-copilot:
      allow_copilot_triggers: true
x-copilot:
  tools:
    - github/pull_request_read
    - github/search_issues
    - github/issue_read
    - github/get_file_contents
    - github/add_issue_comment
---
Check the open or synchronize event against the current PR head.
