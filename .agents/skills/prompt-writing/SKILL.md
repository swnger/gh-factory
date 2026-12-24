---
name: prompt-writing
description: Writes and reviews gh-factory worker, stage and automation prompts. Use when drafting a prompt, simplifying a handoff or deciding whether a workflow failure needs a new instruction.
---

# Write a brief for a capable colleague

State the goal in plain language. Add only the context the agent needs and can't readily find, plus the constraints that affect its decisions. Leave the approach to the agent.

**What would the agent do differently without this sentence?** Cut it if the answer is nothing. Keep strong wording as written. When a rule sounds awkward, question the rule before rephrasing it.

When several triggers lead to the same job, describe it once: “Update the PR linked to the issue, or open a draft if there isn't one.” Name a label when the agent must act on it. Trust it to follow a link.

Check what GitHub actually enforces. State any remaining approval or safety limits once. Give the agent missing context before adding a rule for an observed failure. Leave hypothetical edge cases out.

Separate what the agent must verify from what a person needs to read. “Test the current head locally” doesn't mean the reviewer should repeat the commit ID. Ask for findings and gaps in plain words. Reserve exact formats for handoffs that depend on them.

Edit the source and read the whole rendered prompt after `gh factory plan --offline`. Worker, automation and stage text appear together. Use evals for workflow decisions and handoffs. Test the CLI with fixtures, independent of prompt wording and starter policy.
