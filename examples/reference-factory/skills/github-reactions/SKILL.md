---
name: github-reactions
description: Signals factory activity on a GitHub issue, PR or comment. Use when handling a current request with write access, including a writer's reply or a PR correction. Skip status checks and background scans.
---

# Show activity on the request

React only after checking that this run should act. Skip stale, duplicate or unrelated events. Reactions tell people what you are doing. They never grant approval, start work, reserve a round or prove a result.

## Pick one target

- For a reply or a specific request in a conversation, use `github/add_issue_comment_reaction` with that comment's ID. This works for issue and PR conversations, including a reviewer's `Factory review` comment that requested a fix.
- For an inline code comment, use `github/add_pull_request_review_comment_reaction` with the inline comment ID. A review ID is different.
- For an opening, label or push without a specific comment to handle, use `github/add_issue_reaction` with the issue or PR number. Use the PR itself for a review summary without a comment ID.

Stay on the triggering item. Do not react to linked evidence, your own output or each item you read.

## Show progress and outcome

Add 👀 (`eyes`) when work starts. When you finish, use one outcome on the same target:

- 🎉 (`hooray`) when you finish your part, including a handoff or a routine approval request. Say what you finished and who acts next. This does not mean the issue is resolved or the PR is approved.
- 😕 (`confused`) when you cannot finish your part without help. Explain what blocks you and ask for the input you need.

Copilot sessions share an identity. Remove 👀 with the matching `github/remove_*_reaction` tool only if you can confirm this run added it and no other run depends on it. Leave existing reactions alone. If the request became stale, skip the outcome. If a reaction tool is missing, fails or gives an uncertain result, skip that signal without retrying. Continue the actual task.
