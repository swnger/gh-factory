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
    - upload_attachment
    - github/search_issues
    - github/issue_read
    - github/get_file_contents
    - github/add_issue_comment
    - github/update_issue_labels
    - github/add_issue_reaction
    - github/remove_issue_reaction
---
## Decide who acts next

Discard stale or duplicate results. Never push, approve or merge. Your own review runs under a `copilot` check. That check alone does not indicate an active writer. Follow the first matching rule:

1. NO BLOCKERS and PASS: hand off to a maintainer to check CI and conversations before merge. This is not approval.
2. If all markers are used, summarize the attempts, remaining blockers and your recommendation. Ask a maintainer to take a look. After verifying the report, add "factory:needs-human" if absent. Do not request another fix.
3. If either verdict is INCOMPLETE, a defect recurs after a fix, the scope changed, "factory:autofix" or "factory:needs-human" is present, or evidence is uncertain, explain what a maintainer must decide. Never remove or replace a request.
4. CHANGES REQUESTED or FAIL: only if every blocker is a confirmed in-scope implementation defect, name the next unused marker in the report and end with "Request: factory:autofix". Otherwise ask a maintainer. Never request fixes for CI status alone.

Read back the published report and confirm both verdicts and the exact findings before changing labels. Recheck the PR, handoff, scope, markers and revision history. Only for an unchanged, eligible request with no active writer, add "factory:autofix" once. Confirm any label you add. Only the writer adds numbered markers.
