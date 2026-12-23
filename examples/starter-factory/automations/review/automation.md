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
## Decide who acts next, in order

1. NO BLOCKERS and PASS: hand off to a maintainer to check CI and conversations before merge. This is not approval.
2. CHANGES REQUESTED or NO BLOCKERS + FAIL, with history confirming all rounds are spent: summarize attempts and remaining work for a maintainer. Add "factory:needs-human" if absent. Never request another automatic fix.
3. Either verdict INCOMPLETE, uncertain evidence, a recurring defect, or an existing "factory:autofix" or "factory:needs-human": explain what a maintainer must decide. Preserve existing requests.
4. Otherwise request Autofix only under the shared automatic request rules below. Refer all other cases to a maintainer.

Read back the report and verify both verdicts and findings. Before labeling, repeat the PR and history checks. Only for an unchanged, eligible automatic request with no active writer, add "factory:autofix" once. Your own `copilot` check alone does not indicate a writer. Verify any label you add.
