---
name: github-pr-artifacts
description: Reads and manages GitHub pull request artifacts. Use for PR reports, visual comparisons, recordings and test evidence, not comments, descriptions or Actions artifacts.
license: MIT
---

# Manage pull request artifacts

Identify an artifact by its `artifact_number` on the PR. Names can repeat across authors and tools don’t accept the global `id`. Link to `https://github.com/OWNER/REPO/pull/PR/artifacts/NUMBER`.

## Read with `pull_request_artifact_read`

`list` shows artifacts for the current head and those without a commit. Set `commit_oid` to a full commit ID for another revision or `all` for the latest retained version of each artifact across commits.

`get` takes `artifact_number`, not `commit_oid`. It returns versions newest first. Check the version’s `commit_oid` before relying on its evidence. A null value means the version has no associated commit. Both methods paginate with `next_page`.

## Write with `pull_request_artifact_write`

`publish` replaces your artifact of the same name, even across commits. Check `list` with `commit_oid: all` first. Other authors’ artifacts are unaffected.

- `name`: start and end with a letter or number. Spaces, periods, hyphens and underscores are allowed inside. Avoid all-digit names. To republish, use `name_key` instead of the sanitized display name.
- `body`: the complete, nonblank document. The `type` is fixed at creation: `generic` for Markdown (default) or `embedded_html` for HTML.
- `commit_oid`: the full ID of the commit the report covers. Abbreviated IDs fail.

`update` can change anyone’s artifact. Confirm the number with `get` first. Each edit saves a version. A supplied `body` replaces all content. The commit stays the same unless you supply a new `commit_oid`.

Artifacts can’t be renamed. `delete` is permanent and requires human confirmation in the client.

Before linking a report or retrying an uncertain write, check the saved body and commit.

## Attach media to Markdown

Check the report and media for secrets before publishing. Use `upload_attachment` and reuse the returned URL. Each upload creates a permanent copy.

- Images: `![Description](URL)` for PNG, GIF, JPEG or SVG up to 10 MB.
- Videos: the bare URL in its own paragraph for MP4, MOV or WebM up to 100 MB. Some plans allow less.

Mention missing uploads rather than linking local files.

Adapted for GitHub MCP tools from the [gh-pr-artifact skill](https://github.com/github/gh-pr-artifact/blob/4d2c0cffbbb75bebfdbffcadb982317dca84adf9/skills/gh-pr-artifact/SKILL.md). See [LICENSE](LICENSE).
