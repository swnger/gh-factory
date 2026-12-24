---
name: github-issue-artifacts
description: Reads and manages GitHub issue artifacts. Use for documents, plans, media and links attached to an issue, not comments, PRs or Actions artifacts.
license: MIT
---

# Manage issue artifacts

Use the issue’s `artifact_number`. Names can repeat and tools don’t accept the global `id`. Link to `https://github.com/OWNER/REPO/issues/ISSUE/artifacts/NUMBER`.

## Read with `issue_artifact_read`

`list` returns full bodies and accepts a `type` filter. Continue until a page has fewer than `perPage` results. `get` returns one artifact. Both show only the latest version. The number identifies the document, not a version. GitHub shows history on the artifact page.

## Write with `issue_artifact_write`

`create` always adds a document, even under an existing name. Check for duplicates first, especially after an uncertain write. Supply a `name` without parentheses, a complete `body` and a permanent `type`:

- `generic` or `plan` for Markdown documents or implementation plans.
- `embedded_html` for self-contained HTML.
- `link` for an HTTP or HTTPS URL.

Confirm the number with `get` before editing. `update` can rename or replace anyone’s document. A supplied `body` replaces all content, even when empty. Each edit creates a version.

`delete` permanently removes the document and its history. Obtain any required approval for that exact artifact first.

## Attach media to Markdown

Check the document and media for secrets before publishing. Use `upload_attachment` and reuse the returned URL. Each upload creates a copy.

- Images: `![Description](URL)` for PNG, GIF, JPEG or SVG up to 10 MB.
- Videos: the bare URL in its own paragraph for MP4, MOV or WebM up to 100 MB. Some plans allow less.

Check the saved content before linking it. Mention missing uploads rather than linking local files.

Adapted for GitHub MCP tools from the [GitHub CLI issue artifacts reference](https://github.com/cli/cli/blob/6fa5b58fbc9b54cb7fd57e63ad6315864467598b/skills/gh/references/issue-artifacts.md). See [LICENSE](LICENSE).
