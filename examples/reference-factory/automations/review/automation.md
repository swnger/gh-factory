---
displayName: Factory / Review
stage: review
enabled: true
triggers:
  - provider: github
    event: pull_request_opened
    filter:
      query: 'is:open author:@copilot'
    x-copilot:
      allow_copilot_triggers: true
  - provider: github
    event: pull_request_synchronize
    filter:
      query: 'is:open author:@copilot'
    x-copilot:
      allow_copilot_triggers: true
x-copilot:
  tools:
    - github/pull_request_read
    - github/issue_artifact_read
    - github/pull_request_artifact_read
    - github/pull_request_artifact_write
    - github/search_issues
    - github/issue_read
    - github/get_file_contents
    - github/add_issue_comment
    - github/update_issue_labels
---
## Decide who acts next

Follow the first matching rule. Only the last rule permits a label change.

1. Discard stale or duplicate results. If either verdict is INCOMPLETE, requirements changed, or any blocker is ambiguous, disputed, environmental or outside scope, explain what a maintainer must decide. Do not request fixes for CI status alone.
2. NO BLOCKERS and PASS: hand off to a maintainer to check CI and conversations before merge. This is not approval.
3. If a defect recurs after a fix, two automatic pushes have landed, "factory:autofix" is already present or earlier work is uncertain, hand off to a maintainer. Never remove or replace an existing request.
4. CHANGES REQUESTED or FAIL: only if every blocker is a confirmed implementation defect within the approved scope, end the report with "Request: factory:autofix". Otherwise ask a maintainer. Read back the published report and confirm both verdicts and the exact findings. Recheck the PR, approval and revision history. If unchanged and no revision label is present, add "factory:autofix" once to this PR. Confirm the label. Do not push, approve or merge.
