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

If the triaged issue links to an open pull request, summarize how the proposed
changes address the issue and note anything the reviewer should check. If there
is no linked pull request, say so. Report in the run summary without posting a
comment or changing the repository.
