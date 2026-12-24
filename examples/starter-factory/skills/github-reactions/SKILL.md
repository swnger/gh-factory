---
name: github-reactions
description: Shows 👀 while handling a GitHub issue, PR or reply with write access. Skip status checks and background scans.
---

# Show activity on the request

Use 👀 (`eyes`) only on the request you’re handling. It signals work in progress, never approval or a result.

- Conversation comment: `github/add_issue_comment_reaction` with the comment ID.
- Inline code comment: `github/add_pull_request_review_comment_reaction` with the comment ID, not the review ID.
- Otherwise: `github/add_issue_reaction` with the issue or PR number.

When work ends or pauses, use the matching `github/remove_*_reaction` tool to remove only the reaction you created. Copilot sessions share an identity, so GitHub can return another session’s reaction ID.

If ownership is unclear or a reaction fails, continue the task without retrying.
