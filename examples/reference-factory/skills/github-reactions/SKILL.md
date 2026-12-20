---
name: github-reactions
description: Signals factory activity on a GitHub issue, PR or comment. Use when handling a current request with write access, including a writer's reply or a PR correction. Skip status checks and background scans.
---

# Show activity on the request

Use only 👀 (`eyes`) while working on a request. Report results, questions and blockers in words. Reactions never grant approval, start work, reserve a round or prove a result.

## Pick one target

- For a reply or a specific request in a conversation, use `github/add_issue_comment_reaction` with that comment's ID. This works for issue and PR conversations, including a reviewer's `Factory review` comment that requested a fix.
- For an inline code comment, use `github/add_pull_request_review_comment_reaction` with the inline comment ID. A review ID is different.
- For an opening, label or push without a specific comment to handle, use `github/add_issue_reaction` with the issue or PR number. Use the PR itself for a review summary without a comment ID.

Stay on the triggering item. Do not react to linked evidence, your own output or each item you read.

## Show activity only while working

Check that the request is current and yours to handle. Skip stale, duplicate or unrelated events. Add 👀 once and keep the returned reaction ID. For example, `github/add_issue_comment_reaction` takes `{"owner":"acme","repo":"demo","comment_id":42,"content":"eyes"}` for a conversation comment on an issue or PR.

When you finish, hand off, stop or wait for input, remove only the 👀 you added. Use the matching `github/remove_*_reaction` tool on the same target with the saved reaction ID. Do not replace it with another reaction.

Copilot sessions share an identity. GitHub can return an existing reaction ID. Leave a pre-existing or shared reaction alone. If ownership is unclear or a tool fails, skip the operation without retrying. Continue the actual task.
