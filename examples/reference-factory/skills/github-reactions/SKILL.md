---
name: github-reactions
description: Shows 👀 on a GitHub issue, PR or comment while work on it is in progress. Use when handling a request with write access, including a reply or a PR correction. Not for status checks or background scans.
---

# Show activity on the request

Add 👀 (`eyes`) to the item that made the request while you work on it. Remove it when you finish, hand off, stop or wait for input. Use no other reaction. Put results, questions and blockers in words, because a reaction never grants approval, starts work or proves a result.

## Pick one target

- A conversation comment on an issue or PR: `github/add_issue_comment_reaction` with its comment ID.
- An inline code comment: `github/add_pull_request_review_comment_reaction` with the inline comment ID. A review ID is different.
- An opening, label or push, or a review summary without a comment ID: `github/add_issue_reaction` with the issue or PR number.

For example, `github/add_issue_comment_reaction` takes `{"owner":"acme","repo":"demo","comment_id":42,"content":"eyes"}`.

React only to a current request that is yours to handle, never to linked evidence, your own output or items you only read.

## Remove only your own reaction

Keep the reaction ID that the add tool returns. Remove that ID with the matching `github/remove_*_reaction` tool. Copilot sessions share an identity, so GitHub can return a reaction that already existed. Leave it in place, because another session may own it.

If ownership is unclear or a tool fails, skip the reaction without retrying and continue the task.
