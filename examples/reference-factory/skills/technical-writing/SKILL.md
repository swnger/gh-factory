---
name: technical-writing
description: Uses simplified technical English for issue and PR comments, replies, reviews, run summaries and documents. Use for factory communication and for choosing or drafting a PRD, RFC or ADR.
---

# Write for the person who acts next

Lead with the answer, result or recommendation after any required heading. Say what changes for the reader. If a decision is needed, explain the tradeoff and ask one question. Name who acts next and what they can do.

Use short sentences and active verbs. Use one familiar term for each thing. Explain unfamiliar terms the first time. Keep identifiers, commands, quotes, approval questions and verdicts exact. Separate what you checked from what you expect.

For example: “The export stops after 100 rows. I recommend exporting all matching rows so analysts can check the totals. Should the export include rows outside the current page?”

## Write only what helps someone decide

Start with the open question or the decision someone will need later. Choose only the documents that help, in any order. A clear fix may need none. The templates are starting points. Replace the prompts with facts, link existing evidence and omit, combine or add sections to fit the decision.

- **Problem Requirements Document (PRD):** Use the [PRD template](reference/prd.md) to agree on the problem, who it affects and what success looks like.
- **Request for Comment (RFC):** Use the [RFC template](reference/rfc.md) to compare designs with different costs or risks.
- **Architecture Decision Record (ADR):** Use the [ADR template](reference/adr.md) to explain a lasting choice after someone authorized it. If the decision changes, link to the old record from a new one. Preserve the old record.

For issue artifacts, use [github-issue-artifacts](../github-issue-artifacts/SKILL.md). For PR artifacts, use [github-pr-artifacts](../github-pr-artifacts/SKILL.md). Keep each planning document on the issue. Keep the recommendation and next action in the conversation.
