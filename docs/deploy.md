# First deployment

Start in a private test repository. The steps below use the optional
[starter factory](../examples/starter-factory/README.md). If you already
have a [factory of your own](copilot-profile.md#define-a-factory), skip
`init` and use your own triggers and labels.

## Check access and billing

- Use a private or internal repository on GitHub.com or GitHub Enterprise
  Cloud. Public repositories and GitHub Enterprise Server don't support
  automations. For data residency, see [Choose a GitHub host](operations.md#choose-a-github-host).
- You need write access and a paid Copilot plan: Pro, Pro+, Max, Business
  or Enterprise. The repository must allow cloud agent and automations.
  On Business and Enterprise, an administrator enables cloud agent. Your
  organization must allow usage billed to it.
  [Managed users](https://docs.github.com/en/enterprise-cloud@latest/admin/managing-iam/understanding-iam-for-enterprises/abilities-and-restrictions-of-managed-user-accounts#github-copilot)
  can't use cloud agent in personal repositories.
- Each run uses AI Credits and Actions minutes on a GitHub-hosted VM,
  **including test runs**. GitHub bills the repository owner for shared
  automations. The CLI and Mission Control run locally.

## Prepare a disabled factory

After [installing the extension](../README.md#try-it-offline), run this
in the target checkout:

```sh
gh factory init
```

Without a GitHub remote, add `-R OWNER/REPO`. `init` writes source to
`.github/factory/`, rendered automations to `.github/automations/` and five
skills to `.github/skills/`. It won't replace existing files. To undo, use
`git status --short -uall` to identify and remove only the files it created.

1. Keep only the folders you want in `.github/factory/automations/`.
   For Triage alone, keep `triage/`. Review depends on `implement`. If you
   omit it, also omit Review or remove its completion trigger. Update any
   observer `automation_ids` to match. Missing stage destinations
   produce warnings but don't block deployment. For a previously deployed
   factory, [removing folders can delete live data](operations.md#delete-an-automation).
2. Set **`enabled: false` in every remaining `automation.md`**. Four core
   automations start enabled. The two read-only observers are opt-in.
   Review can start even when Implementation finishes without a push.
   In `factory.yaml`, verify the target repository, `model` and
   `reasoningLevel`. All three choices affect who pays or how much.
3. Adapt `workers/` and `stages/` to your build and test commands. Check
   each tool list and write scope. The starter restricts actors to writers,
   ignores Copilot's own approval labels and grants no merge tool. Event
   runs can write only to the triggering issue or PR. Scheduled runs ignore
   that scope, so keep the observers read-only. Prompts alone govern proposal
   scope, the two automatic fix rounds and the one-writer rule.

Run `gh factory plan --offline`, inspect `.github/automations/` and run
`gh factory validate`.

## Prepare GitHub

Create the [starter labels](../examples/starter-factory/README.md#create-the-labels)
and agree who can approve proposals. `init` copies the guide to
`.github/factory/README.md`. Use [branch protection](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches)
to require reviews and CI where available. It's optional and requires a
paid GitHub plan in private repositories.

Commit the source, rendered automations and skills. Merge them into the
default branch so Copilot can discover the skills. Then compare with GitHub:

```sh
gh auth login
gh factory validate --live
gh factory plan
```

These commands don't modify GitHub. Live validation checks repository
policy, events and tools. It can't verify your plan or model access.

## Deploy and set limits

Check that the plan enables nothing. Run `gh factory apply` and type `yes`
only after reviewing the plan. Commit both local changes:

- `.github/factory/.copilot-factory.lock.json` maps automation names to
  GitHub IDs. **Losing these IDs causes duplicate automations** on the next
  `apply`. [Recover missing IDs](operations.md#repair-the-saved-ids) first.
- The marked section in the root `AGENTS.md` describes the starter stages.
  `apply` preserves the rest of the file.

Under **Agents → Automations**, set an [AI credit limit](https://docs.github.com/en/copilot/how-tos/use-copilot-agents/cloud-agent/create-automations#setting-ai-credits-limits)
for each automation. The CLI sets no limit. With the payer's approval, set
`enabled: true` for the automations you want, then run `gh factory plan`
and `gh factory apply`. **Paid runs can now start.** Commit the changes.

## Verify the handoffs

Open a small issue and [follow the proposal through review](../examples/starter-factory/README.md#process-a-change).
By default, [CI on Copilot PRs needs a writer's approval](https://docs.github.com/en/copilot/concepts/agent-capabilities/agent-powered-workflows-and-operations/about-automations#security-and-safety).
If the head changes manually or Review cannot match the completion to one
publication, check for active sessions and partial writes. A person with
write access can then add `factory:review` to the factory PR. Don't merge
until the [current commit has a review](../examples/starter-factory/README.md#check-publication).

The [sandbox run](https://github.com/swnger/gh-factory-sandbox/pull/37)
demonstrated one automatic correction and a second Review with trigger-scoped
writes. The reviewer knew the issue number. It did not prove general PR
discovery or exactly-once delivery.

Test these paths before relying on them. They remain unverified on GitHub:

- Slack beyond Triage, and Teams requests at any stage.
- A completion without a known issue, a no-op completion and `factory:review`
  after a manual push.
- A second automatic round, escalation and manual `factory:revise` afterward.
- Concurrent, repeated or stale requests, withdrawn approvals and missing
  implementation handoffs.
- Observer and PR failure reports after a failed run.
- Image and video display on artifact pages. Uploads work.

## Stop new runs

Disable the automations in **Agents → Automations** immediately. Also set
`enabled: false` in the source and regenerate the files so the next `apply`
doesn't re-enable them.
