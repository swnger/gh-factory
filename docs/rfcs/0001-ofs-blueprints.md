# RFC 0001: Compile Open Factory Spec Blueprints for GitHub Copilot

The [Copilot profile](../copilot-profile.md) describes what the compiler
supports today. The [original proposal and test matrix](https://github.com/swnger/gh-factory/blob/289fd67a89fda0d92628f7bea998ffbb2408d6d9/docs/rfcs/0001-ofs-blueprints.md)
and [handwritten Foreman](https://github.com/swnger/gh-factory/tree/289fd67a89fda0d92628f7bea998ffbb2408d6d9/docs/handwritten-foreman)
describe earlier designs. Use the [starter factory](../../examples/starter-factory/)
for the workflow that `init` installs.

## Decision

Use the Open Factory Spec (OFS) as the only source for a workflow. An offline
compiler turns the supported subset into GitHub Copilot automations and
repository skills. People keep two decisions: they approve a proposal before
code is written, and they merge.

GitHub already stores the requests, decisions and evidence, so the factory
adds no hosted coordinator, database, MCP service or second workflow language.

## What the target cannot promise

OFS lets a Foreman run stages inline or as child runs. GitHub starts a fresh
session for each event. The sessions share no conversation. GitHub offers no
parent session, no agent that waits for a reply and no atomic handoff.

The profile maps automations to separate sessions. The starter factory passes
context through issues and PRs and uses labels and completion events. This
execution profile does not claim full OFS runtime conformance.

## Rules for the compiler

1. **Use OFS first.** Add an `x-copilot` key only for a GitHub setting that a
   user controls and OFS cannot express. A proposal for a new key needs a
   failing example, the standard alternatives, the exact scope and a test.
2. **Add no text to a prompt.** The source files show everything a session
   reads. The compiler does not check prompt wording.
3. **Report target limits.** Reject fields that cannot be translated into a
   valid automation. Document that gates are not enforced and transitions are
   not executed.
4. **Never widen authority.** The compiler grants no tool, raises no write
   scope and enables no Copilot event on its own.
5. **Report checks separately.** File structure and automation settings work
   offline. Live availability needs GitHub. Warnings identify workflow limits.
6. **Use one compiled result everywhere.** `validate`, `plan` and `apply`
   share it. Equal inputs produce equal bytes, so a review of the generated
   files is a review of what GitHub receives.

A workflow may revisit a stage if it can still finish. Automation ID
dependencies cannot form a cycle: GitHub needs each upstream ID before it
can create the downstream automation. Keep local names in source and IDs in
the [lockfile](../operations.md#keep-the-automation-ids). `import` can recover
the final settings and prompts, but cannot reconstruct the Blueprint.

## Choices in the starter workflow

**The gate belongs to the stage that writes the proposal.** A gate at the end
of implementation would allow code changes too early. GitHub checks who adds
the approval label and excludes Copilot, so the label event is the approval.
The [issue handoff](../../examples/starter-factory/stages/implement.md)
links the issue to the draft PR. Removing the label after publication
doesn't erase the approval from the issue history.

**The reviewer is a separate session from the writer.** Implementation
handles both approved issues and revisions. Its completion wakes Review,
which must match a published handoff to that run and the current PR head.
A person can request review after manual changes. Review publishes one
comment explaining any blockers and whether verification passed. It tests
the change even if it finds a blocker.

**Only a review on the same PR can request an automatic fix.** A label filter
cannot verify identity or scope, so the writer checks the request, the
evidence and the history before one push. A verified human request can
authorize a revision even after the two automatic rounds. It never resets
the count.

**Two optional observers report failures and never advance work.** GitHub permits at
most three upstream automations for each failure trigger, and the factory has
four that need one.

## Alternatives we rejected

- A separate route table or generated label names would state each handoff
  twice. The Blueprint and the triggers already define it.
- A syntax for parallel stages would promise a join that GitHub cannot
  guarantee.
- A custom approval language would replace a check that GitHub already makes.
- A Foreman skill with copies of the workflow would become outdated. The
  skill reads the factory files instead.

## Limits that remain

The compiler cannot prove that the conditions in the prose are complete. A
session that finds no matching condition stops and asks. Concurrent events
can race. Prompts guide a session but do not enforce identity or limits, so
keep required reviews and CI checks in branch protection.

## References

- [OFS 0.2.0](https://github.com/warpdotdev/open-factory-spec/blob/131a6e04ef01c287967a0470a55a9cf48b05b907/SPEC.md), sections 4 and 5
- [GitHub automation REST API](https://docs.github.com/en/rest/agent-automations/agent-automations)
- [Repository agent skills](https://docs.github.com/en/copilot/how-tos/copilot-on-github/customize-copilot/customize-cloud-agent/add-skills)
