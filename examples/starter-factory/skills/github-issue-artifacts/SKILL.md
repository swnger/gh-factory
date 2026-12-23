---
name: github-issue-artifacts
description: Lists, reads, creates, edits or deletes GitHub issue artifacts, which are Markdown documents, plans, HTML documents and links attached to an issue, including Markdown with uploaded images or videos. Not for pull request artifacts, Actions workflow artifacts or issue comments.
license: MIT
---

# Manage issue artifacts

Adapted for GitHub MCP tools from the [GitHub CLI issue artifacts reference](https://github.com/cli/cli/blob/6fa5b58fbc9b54cb7fd57e63ad6315864467598b/skills/gh/references/issue-artifacts.md). See [LICENSE](LICENSE).

Use `issue_artifact_read` to `list` or `get` artifacts and `issue_artifact_write` to `create`, `update` or `delete` them. Use only the tools this session provides.

Each artifact has a number on its issue. Address artifacts by that number, since names aren't unique. The `id` field is a global ID that no method accepts. The artifact's page is `https://github.com/OWNER/REPO/issues/ISSUE/artifacts/NUMBER`.

## Types

- `generic`: a general-purpose Markdown document, such as research, investigation notes or a design document.
- `plan`: a Markdown implementation plan. It currently behaves the same as a generic document.
- `embedded_html`: a self-contained HTML document, such as a prototype, visualization or diagram.
- `link`: a named link. Its body is an `http(s)` URL.

The type can't change after creation.

## List and view

`list` returns names, types and complete bodies. Request successive pages until one has fewer than `perPage` artifacts. `type` filters the list. A failed listing does not mean the issue has no artifacts.

`get` returns one artifact by `artifact_number`. Both methods return the current content only. GitHub keeps the edit history on the artifact's page. An artifact number is not a version number.

## Create

List existing artifacts first, because `create` always adds a new artifact, even when the name is taken. Pass `type`, `name` and the complete `body`. Names can't contain some characters, such as parentheses. Check the content for secrets before publishing.

## Edit

`update` renames an artifact, replaces its content, or both, and saves a new version. It works on any artifact on the issue, including other users' artifacts, so confirm the number with `get` first. A supplied `body` replaces the whole document, and an empty `body` clears it. To append, send the current body with the addition.

## Delete

`delete` permanently removes an artifact and its version history. Obtain any required approval for the exact artifact first.

## Include images or videos

Local Markdown links do not upload files by themselves. Upload each file with `upload_attachment`, then put the returned URL in the body of a `generic` or `plan` document:

- Image: `![Login form after the change](RETURNED_URL)`, with alt text that says what the image shows.
- Video: the bare returned URL in its own paragraph.

Images can be PNG, GIF, JPEG or SVG, up to 10 MB each. Videos can be MP4, MOV or WebM, up to 100 MB each, or less on some GitHub plans. Inspect each file for secrets before uploading it. Finish all uploads before you save the document. If an upload fails, say which file is missing instead of leaving a broken reference.

## Verify the result and handle failures

Read the saved artifact back and compare it with what you sent before you link it. When you create several artifacts, check each one and retry only those that failed, since the others were created.

If GitHub rejects a field, correct it and resubmit. If the outcome is unclear, list the artifacts before you write again, because repeating `create` can add a duplicate. Uploading a file again creates another copy, so reuse the URLs you already have.
