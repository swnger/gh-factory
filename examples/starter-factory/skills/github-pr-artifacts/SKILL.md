---
name: github-pr-artifacts
description: Publishes, edits, views, lists or deletes Markdown and embedded HTML pull request artifacts, including Markdown with uploaded screenshots, images or videos. Use for PR reports, visual comparisons, recordings and test evidence, not for issue artifacts, Actions workflow artifacts, PR comments or PR descriptions.
license: MIT
---

# Manage pull request artifacts

Adapted for GitHub MCP tools from the [gh-pr-artifact skill](https://github.com/github/gh-pr-artifact/blob/4d2c0cffbbb75bebfdbffcadb982317dca84adf9/skills/gh-pr-artifact/SKILL.md). See [LICENSE](LICENSE).

Use `pull_request_artifact_read` to `list` or `get` artifacts. Use `pull_request_artifact_write` to `publish` a complete document under a stable name, `update` an artifact by number, or `delete` one. Use only the tools this session provides. These tools do not edit the PR description or post a comment. Pull request artifacts are in preview and subject to change.

Each artifact has a number on its PR. The `id` field is a global ID that no method accepts. The artifact's page is `https://github.com/OWNER/REPO/pull/PR/artifacts/NUMBER`.

## List existing artifacts

`list` returns the artifacts for the current PR head plus those with no commit association. Set `commit_oid` to a full commit OID to select that commit instead, or to `all` for the newest retained version of each artifact across commits. Request `next_page` until it is absent.

Names can repeat across creators, so keep artifact numbers to distinguish entries. A failed listing does not mean the PR has no artifacts.

## View an artifact

`get` returns the current version and its edit history, newest first, by `artifact_number`. It rejects `commit_oid`, which is only for `list`. Request `next_page` for older versions. Each version has its own `body` and `commit_oid`. Check the `commit_oid` of the version you rely on. A null value means the version is not tied to a commit.

## Publish a Markdown or HTML report

1. List existing artifacts with `commit_oid` set to `all`. `publish` replaces the content of your artifact with the same name, even if it describes another commit. Other users' artifacts with that name are never touched.
2. Prepare the complete body. Check it and any media for secrets or unintended content.
3. Call `publish` with `name`, `body` and, when the report describes a commit, `commit_oid`.

Names must start and end with a letter or number. They may contain letters, numbers, spaces, periods, hyphens and underscores. Avoid names made up only of digits. The `name` in read results is sanitized for display. To republish an existing artifact, pass its `name_key` instead of `name`.

`type` is `generic` for Markdown, the default, or `embedded_html` for HTML. The type can't change later, and publishing a different type under an existing name fails. The body must not be blank.

Set `commit_oid` to the full OID of the commit you tested. Abbreviated SHAs are invalid.

## Edit an existing artifact

`update` replaces the body, changes the commit association, or both, and saves a new version. It works on any artifact on the PR, including other users' artifacts, so confirm the number with `get` first. A supplied `body` replaces the whole document. Without `commit_oid`, the new version keeps the previous association, so set it when the new content describes a different commit.

Artifacts can't be renamed. Do not emulate a rename by creating and deleting artifacts.

## Delete artifacts

`delete` can't be undone and works on any artifact on the PR. It requires a person to confirm in the client, so it is not available in unattended sessions.

## Include images or videos

Local Markdown links do not upload files by themselves. Upload each file with `upload_attachment`, then put the returned URL in the body of a `generic` document:

- Image: `![Login form after the change](RETURNED_URL)`, with alt text that says what the image shows.
- Video: the bare returned URL in its own paragraph.

Images can be PNG, GIF, JPEG or SVG, up to 10 MB each. Videos can be MP4, MOV or WebM, up to 100 MB each, or less on some GitHub plans. Finish all uploads before you publish. If an upload fails, say which file is missing instead of leaving a broken reference.

## Verify the result and handle failures

Read the saved artifact back. Compare the body and `commit_oid` with what you sent before you link it. When you publish several artifacts, check each one and correct only those that failed.

If GitHub rejects a field, correct it and resubmit. If the outcome is unclear, inspect the saved artifact before you write again. Uploads can't be undone, and uploading a file again creates another copy, so reuse the URLs you already have.
