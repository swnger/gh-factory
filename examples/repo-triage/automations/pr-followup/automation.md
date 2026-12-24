---
worker: assistant
displayName: PR Follow-up
triggers:
  - provider: github
    event: automation_completed
    filter:
      automation_ids: [issue-triage]
x-copilot:
  tools:
    - github/issue_read
    - github/pull_request_read
---
In the run summary, explain how the linked PR addresses the issue and what the reviewer should check. If there’s no open PR linked to the issue, say so.
