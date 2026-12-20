---
name: github-artifacts
description: Reads, publishes, revises and links GitHub issue and pull request artifacts. Use for research, PRDs, RFCs, ADRs, demos and review evidence tied to a commit.
---

# GitHub issue and PR artifacts

Keep the decision or question in a comment. Link the artifact for the detail someone will need later. A short answer can stand on its own.

## Find and share the right document

List artifacts on the specific issue or PR before writing. Follow pagination. Read the relevant artifact and any available history. Use the artifact **number** scoped to that issue or PR, not the global ID. Never overwrite someone else's work.

Choose a short, stable name using letters, digits and spaces, such as `Retry analysis`. Put punctuation, status and version notes in the body. After writing, read the saved version back and check the content before linking it.

Use the direct artifact URL. If the tool returns only the number, append `/artifacts/<number>` to the issue or PR web URL. For example, the first artifact on issue 42 lives at `…/issues/42/artifacts/1`. A link can show a newer revision, so name the version you mean in the comment.

## Issue artifacts: intent and decisions

Use `issue_artifact_read` to find each document. With `issue_artifact_write`, create a separate Markdown artifact for each. Use type `plan` for proposals such as `PRD Export limits` or `RFC Export paging`. Use `generic` for research and records such as `ADR Export cursor`. PRD, RFC and ADR are names, not API types.

Revise the same factory proposal by number with `update`. Keep accepted records intact. Check each document in the approval comment against its own version or full text snapshot when history is missing. An artifact number is not a version.

## PR artifacts: evidence for a commit

Use `pull_request_artifact_read` to find evidence. Lists default to the current head. For an earlier revision, request its full SHA or list across commits. Check the version's `commit_oid` before citing results. A matching title alone proves nothing about the commit.

With `pull_request_artifact_write`, `publish` can replace an artifact with the same name. Check for collisions across commits first. To preserve separate reports, use a name like `Review evidence a1b2c3d4`. Supply the full tested head SHA as `commit_oid` and verify it on the saved version. Link it from the PR with the result and the tested SHA.

## Recover from a failed write

If GitHub explicitly rejects an invalid field, correct it before resubmitting. If the outcome is uncertain, read back the artifact and history before taking any further action. Never repeat an unconfirmed write. If publication is unavailable, explain the gap in the conversation and include the essential findings or question there.
