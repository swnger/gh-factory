# RFC — Compile Open Factory Spec Blueprints for GitHub Copilot

**Status** Proposed · Revision 5 · 13 December 2026

**Repository** [swnger/gh-factory](https://github.com/swnger/gh-factory) · [Reference branch](https://github.com/swnger/gh-factory/tree/codex/reference-factory)  
**Audience** Maintainers and the Codex session that implements the proposal

## 1. Decision

Use the Open Factory Spec (OFS) as the source for the workflow. Compile the supported subset into GitHub Copilot cloud automations and a repository Foreman skill. Both outputs must use the same validated representation of the factory.

**The first deliverable is an offline compiler that reproduces the reference factory.** Generate the Foreman skill after the compiler can explain each handoff.

- A Blueprint defines stages, their inputs and outputs, ordered decisions and human gates.
- An OFS automation connects an external event to a stage or worker. Its trigger defines the GitHub event and filter.
- A worker defines shared instructions and execution settings. A stage defines a specific procedure.
- GitHub Issues retain requirements and decisions. Pull requests retain code, review findings and verification evidence for each commit.
- The active Copilot session can use the Foreman skill for intake, changes and status. Direct issue creation remains a first-class entry point.

Do not add a hosted coordinator, database, Terraform provider, MCP service or second workflow language. Do not introduce any new `x-copilot` keys for the first milestone.

## 2. Source format and execution model

Use the [OFS 0.1 specification](https://github.com/warpdotdev/open-factory-spec/blob/a2e08ab586c0c962b19a74cec89781c8bd6f88fa/SPEC.md) and its [schemas at the same revision](https://github.com/warpdotdev/open-factory-spec/tree/a2e08ab586c0c962b19a74cec89781c8bd6f88fa/schemas). Pin the revision in the repository. Preserve attribution and record the update procedure. Validation must work offline.

Use one source format and one parser. Require `workerDefaults` and the OFS worker definitions. Require a Blueprint for stage targets. Use the same format for examples, tests and CLI scaffolding.

The [original reference factory](https://github.com/swnger/gh-factory/tree/c3a26dedc646a2f16bcc18883958b28215c16c97/.copilot-factory) and [handwritten Foreman](https://github.com/swnger/gh-factory/tree/c3a26dedc646a2f16bcc18883958b28215c16c97/.github/skills/foreman) record the starting workflow. Section 5 replaces the two PR reports with a single review and adds automatic revisions. See the [verification record](../verification.md) for test coverage.

### What the compiler can promise

OFS §5.3 assigns the root workflow to a Foreman worker. It defines inline execution for the same worker and child runs for different workers. A Copilot repository skill has no independent event loop. GitHub may start a fresh session for every event.

Keep the OFS worker and Blueprint declarations in the source. Describe the target as a **GitHub Copilot execution profile for OFS**. The profile distributes transition decisions across sessions. It stores handoffs in GitHub and resumes work through events. It cannot guarantee shared conversations, parent/child sessions, atomic dispatch or a suspended agent waiting for a reply. Do not claim full OFS runtime conformance.

Report three separate results in diagnostics.

1. **OFS validity** — Does the source satisfy the pinned schemas and cross-file rules?
2. **Target support** — Can the compiler preserve the required behavior with the configured GitHub events, tools and controls?
3. **Live availability** — Does the target repository permit those events and tools? Only a live check can answer this question.

A valid OFS factory can fail the second check. Reject unsupported behavior with a file, field, reason and corrective action. Never silently omit a gate or change the execution order.

## 3. Use OFS first

Use this decision order for every configuration requirement.

1. Use a standard OFS field, including its inheritance and validation rules.
2. Use the standard provider-specific fields in an OFS trigger for GitHub event names and filter predicates.
3. Derive a value from the resolved configuration when the mapping is unambiguous. Keep implementation details inside the adapter.
4. Only retain an extension for a user-controlled GitHub setting that cannot be represented faithfully by the first three options.

| Requirement | Source of truth |
|---|---|
| Repository, default model and reasoning effort | `repositories`, `workerDefaults.model` or `workerDefaults.harness` with `reasoningLevel` |
| Worker identity, role, shared instructions | `workers/<name>/worker.md`, `workerRole` and the Markdown body |
| Reusable procedures and resources | Standard OFS skill directories and relative stage prompt files |
| Entry, stages, procedures and handoff data | `blueprint.worker`, `start.to`, `stages`, `worker`, `prompt`, `inputs`, `outputs` |
| Transitions and approvals | Ordered `to` entries with `when`, and named `gates` with their questions and expected answers |
| External entry points | `automations/<slug>/automation.md` with `stage` or `worker`, plus `triggers` |
| Labels, PR queries, paths, comment filters and upstream events | `triggers[].provider`, `event` and `filter`. Put UTC schedules under `schedule.cron`. |
| Enabled state and display name | Standard automation fields `enabled` and `displayName` |
| Remote IDs and dependency resolution | Resolve remote IDs through the lockfile during reconciliation. Use local automation slugs in source. |

### Minimal extension boundary

Use these keys only for platform decisions that the compiler cannot derive. Omit settings when the verified default gives the intended behavior. Preserve explicit restrictions.

| Key under `x-copilot` | Platform requirement |
|---|---|
| `type` | Personal versus shared ownership affects identity and billing. |
| `tools` | A GitHub tool allowlist controls actions such as publishing a branch. OFS MCP server configuration alone cannot express that list. |
| `require_actor_write_permission`, `write_scope` | GitHub controls which actors can start a run and which resources it can change. |
| `allow_copilot_triggers` | GitHub controls whether Copilot-authored events can start a downstream run. |
| `continuous_history` | Keep only if a GitHub history setting must be explicit. It cannot guarantee OFS session continuity. |
| `group` | GitHub grouping is optional. Omit this key from the reference workflow. |

Use `harness.reasoningLevel` for reasoning effort. The GitHub adapter maps it to the API field `reasoning_effort`. Do not use a filter to hide execution policy.

Do not add `x-copilot.bindings`, a second route table, generated label names, a parallel-stage syntax or a custom approval language. If a necessary behavior has no safe mapping, reject it first. A future extension proposal must show the failing example, the standard alternatives considered, its exact scope, and a test.

## 4. Worked example

A developer reports a CLI defect. Triage can answer the question, identify a bounded change or request a specification. Both implementation paths require a maintainer decision. The gate belongs to the stage that produces the proposal. Placing it at the end of implementation would allow code changes too early.

The following `factory.yaml` illustrates the issue-to-draft portion. The complete factory also needs the referenced worker files, triggers and target permissions. The example uses the reference model for illustration. Verify model availability separately.

```yaml
schemaVersion: "0.1"
name: gh-factory development
repositories:
  - owner: swnger
    name: gh-factory
workerDefaults:
  harness:
    type: github-copilot
    model: gpt-6.2-sol
    reasoningLevel: high
x-copilot:
  type: shared
blueprint:
  worker: foreman
  start:
    to: triage
  stages:
    triage:
      worker: triage
      inputs: Issue, related work and current decisions.
      prompt: Investigate the issue. Classify it as BOUNDED, SPEC, ANSWERED or NEEDS INPUT.
      outputs: Classification, evidence, scope, risks and acceptance checks.
      gates:
        bounded_approval:
          when: The classification is BOUNDED.
          prompt: Do you approve the linked scope for implementation?
          outputs: APPROVED with the scope link, or REVISE with feedback.
      to:
        - stage: spec
          when: The classification is SPEC and the requester permits planning.
        - stage: implement
          when: The classification is BOUNDED and bounded_approval returned APPROVED.
        - stage: end
          when: The request was answered, requires input or lacks authorization.
    spec:
      worker: spec
      inputs: Issue, latest requirements and any triage evidence.
      prompt: Publish a plan with acceptance criteria and identify any open questions.
      outputs: Plan permalink and unresolved decisions.
      gates:
        plan_approval:
          when: No open questions remain.
          prompt: Do you approve this exact plan for implementation?
          outputs: APPROVED with the plan link, or REVISE with feedback.
      to:
        - stage: implement
          when: No questions remain and plan_approval returned APPROVED.
        - stage: end
          when: The plan requires revision or more information.
    implement:
      worker: implement
      inputs: Issue and the current approved scope or plan.
      prompt: Implement only the approved change, run tests and open one linked draft PR.
      outputs: Draft PR URL, head SHA and test evidence.
      to: end
```

A worker file such as `workers/foreman/worker.md` supplies the shared role. Declare exactly one worker with this role.

```markdown
---
workerRole: foreman
---
Identify the target repository and the requested outcome. Preserve decisions
on the issue. Report evidence and the next owner. Never approve or merge.
```

The standard `stage` target connects an automation to a Blueprint stage. For example, `automations/spec/automation.md` supplies the event that can start the plan.

```markdown
---
displayName: Factory / Specification
stage: spec
triggers:
  - provider: github
    event: issue_labeled
    filter:
      labels: ["factory:needs-spec"]
      query: "is:open"
    x-copilot:
      allow_copilot_triggers: true
---
Read the triggering issue and check that the planning request is still current.
```

The compiler can now connect the `triage → spec` edge to one eligible label. It adds that action to the triage instructions and retains the same label in the target trigger. The author writes the label once. The source automation still needs permission to update labels.

The implementation trigger has different semantics. A maintainer approves the latest proposal by applying `factory:ready`; GitHub restricts the event to writers and excludes Copilot events. The compiler must never tell triage, the Foreman or the spec worker to apply this label. Before publication, check that the requirements did not change after the proposal, and ask in a comment if they did.

## 5. Reference workflow

| Reference slug | OFS representation and GitHub handoff |
|---|---|
| `triage` | Start stage. An open issue starts triage once. For an existing issue, request another investigation with `factory:triage`. |
| `spec` | Stage target for `factory:needs-spec`. Triage can request it when planning is authorized. A direct planning request needs enough issue context. |
| `implement` | Stage target for `factory:ready`. Require current approval of a bounded result or plan. Publish one draft PR with the exact `Factory issue: #N` line. |
| `review` | On PR open and synchronize, including drafts, review the full diff and independently verify the acceptance criteria. Publish one report with two verdicts. |
| `remediate` | Start the `implement` worker when `factory:autofix` is added. First honor a fresh explicit request from a verified human writer. Otherwise require a current unhandled factory report and reproduce every blocker. Without either, stop. Who added the label does not determine the route. |
| `observer` | Worker-targeted automation. Scan daily at 07:15 UTC and observe failures from triage, spec and implement. Read only. |
| `pr-observer` | Worker-targeted automation. Observe failures from review and remediate. Read only. |

**Keep the reviewer independent of the writer.** End the issue path at draft publication. On each PR event a fresh reviewer checks the issue handoff, approved proposal, base and head. Run both passes even after a failure. Request automatic work only for confirmed in-scope defects with complete evidence. Clean, stale, incomplete or disputed findings never start a writer. Keep `verify` disabled without events or tools for existing lockfiles. Omit it from new installations.

**Preserve human control.** Only an explicit same-PR reviewer handoff permits a Copilot-triggered publication route. A label filter cannot verify identity or scope. Both revision routes must confirm authority, current evidence and history before one tested push to the existing branch. That push starts a new review. Stop automatic work after two automatic pushes, a recurring defect or uncertain history. A manual request never resets the count. A maintainer checks both verdicts, required CI and unresolved conversations before merge.

**Preserve independent observers.** The pinned target schema permits at most three upstream automation IDs per failure trigger. Keep the two existing subscriptions and one daily scan. An observer reports failures and partial writes. It never advances work.

## 6. Compiler contract

1. **Load.** Read the manifest, workers, skills, prompts and automation frontmatter. Preserve file paths and declaration order where order changes meaning. Reject missing files, paths outside the factory and unsafe symlinks.
2. **Validate.** Apply the pinned schemas, then OFS cross-file rules. Check one Foreman, root worker, stage names, scope, references, reachable ends, gates and stage-target restrictions. Permit legal revision loops. Reject cycles in automation ID dependencies. These are different graphs.
3. **Resolve.** Apply OFS inheritance and explicit clears. Resolve the worker for each stage. A stage-targeted automation cannot also name a worker or override its model, harness, runner, secrets, MCP servers or required repositories. Track the origin of each effective setting.
4. **Map.** Index triggers by target, event, resource, filters and actor restrictions. For each transition determine whether a session can request it, a person must act, or an external event must occur. Verify the required tool and write scope. Explain each choice using the source path and destination.
5. **Emit.** Compose a GitHub run prompt by joining the worker instructions, automation body and stage procedure. Add no text, so the source files show everything a session reads. Check that each stage prompt names the labels that start it and its next stages, quotes its gate questions and names no label of a stage it does not route to. Produce GitHub automation payloads and the Foreman documents from the same model. Keep remote IDs out of offline outputs.
6. **Reconcile.** Use the same compiled automation specifications for plan and apply. Match remote resources by locked ID and resolve upstream slugs before writing. A source change must appear in the plan before deployment. An offline command must never contact GitHub.

### Failure rules

- Evaluate semantic conditions at run time, in order. The first matching condition wins. A compiler cannot prove that arbitrary prose is complete or exclusive. If no condition fits or evidence is missing, stop and request clarification.
- If the target has several triggers, select only a route whose resource and preconditions match the handoff. If no unique route exists, diagnose the ambiguity. Never infer intent from a display name or fabricate an event.
- A stage can have direct entry as well as a predecessor. Check required inputs and approvals on every entry, including manual invocation. A manual run cannot substitute for an authenticated approval event.
- Preserve named gate questions, answers and order. For the first version support only gates that map to a verifiable GitHub response and an existing resumption event. Stop before action when an answer is missing, stale or rejected. If multiple ordered pauses cannot be preserved, reject that definition.
- Never grant tools automatically, widen write scope, enable Copilot events implicitly or bypass branch protection. Reject unsupported runners, secrets, nested execution, shared-session dependencies or mandatory joins when the target cannot preserve them.
- Check platform limits after composition, including the 10,000-character prompt limit in the current loader. Do not truncate policy or instructions. Report conflicting targets, unsupported filters and missing permissions before apply.
- Reread issue state or the PR head before writing. Reuse an existing handoff. Remove only the request label the worker owns on completion or a safe stop. On partial failure identify the last confirmed write and ask a maintainer to reconcile it. Concurrent events can race. Never toggle a label to retry automatically.

## 7. CLI and generated artifacts

### Initialize the reference factory

Keep `gh factory init [dir] [-R OWNER/REPO]`. Replace the manual `hello` automation with the complete, editable OFS reference factory from section 5. A developer can start with the recommended issue-to-PR workflow and remove stages or change policy as needed.

Run the following commands at the root of a target repository.

```sh
gh factory init
gh factory validate
gh factory generate skills
```

To select a directory and repository explicitly, use `gh factory init ./factory -R acme/payments`. Pass the same directory to subsequent commands.

| Local source | What init writes |
|---|---|
| `factory.yaml` | Target repository, worker defaults and the complete Blueprint with transitions and human gates. |
| `workers/<name>/worker.md` | The Foreman and all workers required by the reference workflow. |
| `stages/<name>.md` | The procedures referenced by the Blueprint. Include every referenced resource and skill. |
| `automations/<slug>/automation.md` | All seven event and schedule definitions, including both observers, with their filters and permissions. |
| `prompts/<slug>.md` | The final prompt of each automation, generated from the source above. |
| `README.md` | How to customize the workflow, provision its four labels, verify permissions and review the plan before deployment. |

Use one canonical OFS template for the CLI and the reference example. Bundle it with the CLI so initialization needs no download. Keep repository-specific values in the manifest where possible. Stage instructions must use the target repository's build and test guidance. Never copy a fixed repository name, the gh-factory Go test commands, remote IDs, credentials or a lockfile into another project.

- Default to `.copilot-factory`. Use `--repo` or `-R` when supplied. Otherwise infer the GitHub repository from the local checkout. If inference fails, explain how to use `-R` and write nothing.
- Render to a temporary directory, load and validate the complete factory offline, then publish it as a new directory. Refuse an existing destination, including a symlink. A failed or repeated initialization must leave the target unchanged.
- Create editable source only. Keep the Foreman worker in the factory. Generate the client skills separately with `gh factory generate skills` after customization. Initialization must leave `.github/skills/` untouched.
- Match the reference configuration for ownership and enabled state. Print the destination, target, ownership, enabled automation count and next local commands. Explain that applying shared automations can incur charges. Initialization must never contact GitHub, create labels, deploy automations or start runs.

### Write the final prompts

`gh factory generate prompts [dir]` writes each composed prompt to `prompts/<slug>.md` in the factory directory, byte for byte as apply sends it. The command owns that folder and removes files for deleted automations. `--check` reports missing, stale or unexpected files without writing. `plan` warns and `apply` refuses when a written prompt differs from the source, so a reviewer always reads the prompt that GitHub receives.

### Generate the Foreman skill

Keep `validate`, `validate --live`, `plan` and `apply` consistent. Use one compiler path. Preserve the existing Go, Cobra and reconciliation conventions. The following generation commands are proposed.

```sh
gh factory validate .copilot-factory
gh factory generate skills .copilot-factory --output-dir ./preview/skills
gh factory generate skills
gh factory generate skills --check
```

For skill generation, the default input is `.copilot-factory`. Default output is `.github/skills/` in the consuming repository, with one folder per skill: `foreman/` and each folder in the factory's `skills/`. No token, Git remote, lockfile or network access is required for offline validation or generation.

| Output | Derivation |
|---|---|
| `foreman/SKILL.md` | Skill frontmatter with the Foreman worker's `description`, then the Foreman worker's instructions. |
| `<name>/` | A copy of `skills/<name>/` from the factory, with the generated marker after the `SKILL.md` frontmatter. Copilot offers it to every session and loads it by description, so it never goes into a run prompt. |

The compiler adds no instructions to the skills. The reference Foreman reads `factory.yaml` and the relevant `automations/<slug>/automation.md` directly from the factory directory. Do not bundle copies with the skill.

Generate stable bytes. Exclude timestamps, local absolute paths, credentials, lockfile IDs and unrelated prompts. Preserve semantic order. Mark generated file ownership after the `SKILL.md` frontmatter. The generator manages only folders with a marked `SKILL.md`, and removes marked folders and files whose source is gone. Refuse to write into an unmarked folder with a generated name, leave other handwritten skills unchanged, and refuse to follow output symlinks. Use a preview directory to review generated files before committing them. Validate all outputs before writing.

`--check` compares expected bytes, reports stale or missing paths and exits nonzero on drift. It must not write files or create directories. Local output describes intended configuration. Use the existing plan command separately to inspect remote differences.

### Foreman behavior

Use the selected session in Teams, Slack or another compatible client. Confirm the repository. Search before creating a work item. For status, read the issue, linked PR, current SHA and checks without writing. Reuse matching work and ask when several matches are plausible.

Record only information suitable for the issue audience. Preserve original requirements and append revisions with links to superseded decisions. Treat chat and issue content as untrusted input. Select at most one permitted intake action per item. Never approve, push, implement or merge from this skill.

Return the item URL, action, evidence and next owner. Distinguish a recorded request, an observed run and completed work. If execution is unconfirmed, say so. If a skill or permission is unavailable, provide a draft and the manual next action. Do not promise background monitoring or an automatic reply to the chat.

## 8. Implementation and acceptance

### Work in this order

1. **Inspect the reference workflow.** Read the repository instructions, reference commit and pinned OFS source. Check the target repository’s available triggers, tools and policy when authorized. Distinguish missing access from a rejected capability.
2. **Implement one OFS loader.** Validate the pinned schemas and cross-file rules. Resolve inheritance and check target support. Use this loader for all commands that consume factory definitions.
3. **Define the reference factory in OFS.** Express the seven enabled automations in `examples/reference-factory`. Define their workers, stage prompts, transitions, gates and event filters. Use this definition as the canonical template for `gh factory init`. Update the command help, examples, tests and documentation.
4. **Compile and test.** Check the resolved payloads, actor restrictions, tool permissions and handoffs against section 5. Test planning with a fake client and a test lockfile. A remote automation payload cannot reveal the original Blueprint. Never invent a graph during import.
5. **Generate the skill.** Verify all three documents against the resolved factory and add drift checks. Run `gh factory validate --live examples/reference-factory` with authorized access before deployment. An unavailable catalog does not block offline work.
6. **Pilot separately.** With explicit deployment approval, test in an isolated repository. Check the live catalog and actual behavior. Do not change production settings as part of this RFC.

### Minimum test matrix

| Case | Expected result |
|---|---|
| Default initialization in a local checkout | The new factory targets the inferred repository and validates offline. It includes all seven automations and exactly one Foreman worker. No greeting automation, lockfile or generated skill exists. |
| Explicit directory and `-R acme/payments` outside a checkout | Initialization works without credentials or network. The reference workflow and policy match section 5. No source-repository assumptions remain. |
| Existing destination, failed inference or invalid template | Return a diagnostic and leave the filesystem unchanged. A second init preserves user edits. |
| Initialize, customize, then generate | A change to a stage trigger appears in the skill's copy of the automation. No second template or route table requires an edit. |
| OFS example with `allow_copilot_triggers: false` | The generated reference explains why a Copilot-created issue cannot trigger this route. |
| OFS model and reasoning defaults | Resolve inherited values and explicit clears according to OFS. No duplicate reasoning field. |
| Missing Foreman, invalid target, forbidden override, missing prompt or unreachable end | Point to the offending source and reject compilation. |
| Two matching handoffs, excluded actor or absent label tool | Explain ambiguity or blocked action. Do not grant access. |
| Bounded request, complex request, missing input and rejected plan | Only authorized work reaches implementation. Preserve the no-spec path. |
| Direct invocation, stale approval or changed requirements | No code publication. Ask for the missing decision. |
| Draft PR and one authorized revision | One PR and one report with review and verification verdicts for each head, base and proposal. No automatic merge. |
| Automatic revision | Only a current, trusted report with complete evidence can request one tested push. Stop on repeat defects, stale evidence or two prior automatic pushes. Preserve human recovery. |
| Observer failure filters | Three issue and two PR upstream slugs, one daily scan, no self-trigger or writes. |
| Repeated generation and reordered conditions | Identical inputs produce identical bytes. Reordering conditions changes the affected output. |
| Drift, unmarked file, symlink, invalid input or oversized prompt | Fail safely. No partial output or remote mutation. |
| Teams and Slack, tested separately | Verify explicit and automatic skill discovery, one issue and one triage run, repeat-request deduplication and read-only status. Record links or mark untested. |

Run `go test ./...`, `go vet ./...` and `go build .`. Test the CLI with temporary directories on Linux and Windows. Record live validation separately. The current live check tests repository policy and catalog membership. It does not prove that filters, transitions, approvals or client integrations work end to end.

## 9. Handoff to a new Codex session

> Work in swnger/gh-factory. Start from codex/reference-factory or its merged equivalent. Read this RFC, repository instructions and the pinned OFS source. Implement a single OFS input path, the reference workflow from section 5 and the offline compiler before generating the Foreman skill. Keep gh factory init and make it scaffold the complete editable reference factory. Generate the client skill separately. Use standard OFS fields wherever possible. Add no new x-copilot fields. Report unsupported behavior with a minimal failing example. Run the tests and report what you verified. Do not deploy automations, create live issues or overwrite the handwritten reference during the offline milestone.

## Primary references

- [OFS §4 and §5 — inheritance, workers, Blueprints and automation targets](https://github.com/warpdotdev/open-factory-spec/blob/a2e08ab586c0c962b19a74cec89781c8bd6f88fa/SPEC.md)
- [Warp Blueprint transitions](https://docs.warp.dev/factories/blueprints/routes/) and [human gates](https://docs.warp.dev/factories/blueprints/gates/)
- [gh-factory reference and current limitations](https://github.com/swnger/gh-factory/blob/c3a26dedc646a2f16bcc18883958b28215c16c97/README.md)
- [GitHub automation REST API](https://docs.github.com/en/rest/agent-automations/agent-automations) and [repository agent skills](https://docs.github.com/en/copilot/how-tos/copilot-on-github/customize-copilot/customize-cloud-agent/add-skills)
- [Copilot in Teams](https://docs.github.com/en/copilot/how-tos/copilot-integrations/integrate-cloud-agent-with-teams) and [Slack](https://docs.github.com/en/copilot/how-tos/copilot-integrations/integrate-cloud-agent-with-slack)
