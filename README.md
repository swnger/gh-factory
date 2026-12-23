# <img src="internal/evals/icon.svg" alt="" width="32" height="32"> gh-factory

`gh factory` turns a workflow in your Git repository into GitHub Copilot
automations. You write the workflow in YAML and Markdown. Copilot does the
work on GitHub. People approve the work and merge it.

This repository includes a complete example, the **starter factory**. Adapt
it or build your own workflow. The starter takes an issue to a reviewed pull
request (PR):

1. **You** open an issue.
2. **Copilot** proposes a change.
3. **You** approve the proposal.
4. **Copilot** writes the code and opens a draft PR.
5. **Copilot** reviews and tests the PR in a separate session.
6. **You** merge the PR.

You can install the tool and read everything it would send to Copilot at no
cost. Agents run only after you deploy to a private or internal repository.

This project is a proof of concept.

## Install

You need Git, [Go](https://go.dev/dl/) 1.25 or later and the
[GitHub CLI](https://cli.github.com/) (`gh`).

```sh
git clone https://github.com/swnger/gh-factory.git
cd gh-factory
go build .
gh extension install .
```

`gh` runs the program from this folder. Keep the folder and its name.
To update, run `git pull` and `go build .` in it.

## Try it without starting an agent

Stay in the `gh-factory` folder. Check the starter factory:

```sh
gh factory validate examples/starter-factory
```

You see this result:

```text
File structure — passed
Automation settings — passed for swnger/gh-factory (7 automations)
Generated files — current
Live availability — unchecked
```

OFS gates describe approval but do not pause Copilot automations. Configure
approval separately. The starter factory restricts its approval trigger to
people with write access and asks the worker to check the proposal.

The command changes no files and needs no GitHub login or Copilot plan. You
have nothing to clean up. Now read what the factory contains:

- [`factory.yaml`](examples/starter-factory/factory.yaml) defines the
  stages, the approvals and the AI model.
- [`rendered/triage.md`](examples/starter-factory/rendered/triage.md) shows
  the automation that starts when an issue opens: its model, tools and
  triggers, then the exact prompt. Each automation has one such file.
- [`.github/skills/`](.github/skills/) contains instructions that Copilot
  loads when it needs them.

## How the starter factory works

Seven automations do the work. Each one starts a separate Copilot session,
called a **run**. Runs share no memory. They read and write their decisions
on the issue and the PR.

| Automation | Trigger | Expected result |
| --- | --- | --- |
| Triage | An issue opens or gets `factory:triage` | An answer, a question, a proposed change or a planning request |
| Specification | Someone adds `factory:needs-spec` to the issue | A plan for a change that needs more thought |
| Implementation | A person adds `factory:ready` to the issue | A draft PR |
| Review | Copilot opens a PR, or its PR gets a new commit | Review and test results |
| Autofix | Someone adds `factory:autofix` to the PR | One authorized push to the same PR or a reason to stop |
| Observer | Each day at 07:15 UTC, or when one of the first three fails | A report on stopped or failed work |
| PR failures | Review or Autofix fails | A report with the next safe step |

These automations ignore events from people who do not have write access.

While Triage or Specification waits for input, a writer can reply on the
issue in their own words. The waiting stage listens for that reply. Triage
can request Specification if the requester authorized planning.

Review can request two automatic rounds per PR. Autofix reserves each round
before pushing. Even a failed push spends the round. Once Review confirms
that all rounds are spent, it adds `factory:needs-human` for
`CHANGES REQUESTED` or `NO BLOCKERS + FAIL`.

You can also ask Copilot for help. The **factory-orchestration** skill tells it how to file
work, check progress and find the decisions that wait for you.

### What people decide

**The factory does not let Copilot approve its own proposal. No automation has a
tool to merge.**

1. **Approve the proposal.** Read the latest proposal on the issue. Then add
   `factory:ready`. This label approves that proposal and the document
   versions it lists. The automation accepts the label from any person with
   write access and ignores it from Copilot. Agree who in your team can add it.
2. **Request a change, if necessary.** Wait until no writer or request is
   active. Describe the change on the PR, then add `factory:autofix` once.
   A verified human request takes priority even after the automatic limit.
3. **Merge the PR.** Check for `NO BLOCKERS` and `PASS` in one review of the
   current proposal, base and head. Then check CI and open conversations.
   The PR stays a draft until you mark it as ready. By default, GitHub runs CI
   on a Copilot PR only
   [after a person with write access approves it](https://docs.github.com/en/copilot/concepts/agent-capabilities/agent-powered-workflows-and-operations/about-automations#security-and-safety).

**Do not merge a commit that has no review.** An automatic fix does not always
start a new review. In our tests on GitHub in December 2026, a review started
after three of five automatic fixes. We do not know why. To start a missing
review, open the Review automation on GitHub, select **Run** with the
**Manual** trigger, and give the PR URL and its full head SHA as context.

Prompts guide Copilot, but they do not enforce rules. Use branch protection
to require reviews and CI checks.

### What we have not tested on GitHub

Try these in a test repository before you depend on them:

- The current prompts. The live tests above used earlier wording.
- Requests from Teams or Slack.
- A manual `factory:autofix` request after both automatic fixes.
- Two requests at the same time, or a repeated or outdated request.
- An approval that someone withdrew, or a missing implementation handoff.
- The reports of Observer and PR failures after a run fails.
- The display of images and videos on the artifact pages. The uploads work.

## Before you go live

### Requirements

- **A private or internal repository.** GitHub does not run Copilot
  automations in public repositories.
- **Write access** to that repository.
- **A paid Copilot plan:** Pro, Pro+, Max, Business or Enterprise.
- **Permission to run.** The repository must allow Copilot cloud agent and
  automations. For Business and Enterprise, an administrator must enable
  Copilot cloud agent. An organization must also allow cloud agent use that
  is billed to the organization.

Personal repositories of
[managed user accounts](https://docs.github.com/en/enterprise-cloud@latest/admin/managing-iam/understanding-iam-for-enterprises/abilities-and-restrictions-of-managed-user-accounts#github-copilot)
cannot run Copilot cloud agent. GitHub Enterprise Server is not supported.
For GitHub Enterprise Cloud with data residency, see
[Choose a GitHub host](docs/operations.md#choose-a-github-host).

### Costs

**Each run uses GitHub AI Credits and GitHub Actions minutes.** The starter
factory uses *shared* automations, so the repository owner pays for both.

- A small change uses at least three runs: Triage, Implementation and Review.
- The Observer runs each day, even when there is no work.
- Review also starts for Copilot PRs that the factory did not create.

One live test used 153 AI Credits for 14 runs at low reasoning effort. The
starter factory uses high effort, so your cost can be different.

`gh factory` cannot set a spending limit, because GitHub's API for automations
has no field for it. Set
[AI credit limits](https://docs.github.com/en/copilot/how-tos/use-copilot-agents/cloud-agent/create-automations#setting-ai-credits-limits)
for each automation on GitHub. See also
[GitHub's rules for access and billing](https://docs.github.com/en/copilot/concepts/agent-capabilities/agent-powered-workflows-and-operations/about-automations).

## Go live

Use a private test repository first. Repeat these steps in your real
repository when the test is successful. Runs in the test repository also
cost money.

**Of these commands, only `gh factory apply` can enable paid runs.** Steps 1 to 5
start no agents.

### 1. Create the factory

Go to the checkout of your target repository. Then run:

```sh
gh factory init
```

This command creates the source in `.github/factory/`. It renders the
automations to `.github/automations/` and adds five skills to
`.github/skills/`. It does not replace your files. If the checkout has no
GitHub remote, add `-R OWNER/REPO`.

To undo this step, delete `.github/factory/` and the automation files and
skill folders that `init` added. `git status --short -uall` shows the new files.

### 2. Adapt it to your repository

Check the repository and the model in `.github/factory/factory.yaml`. Edit
the instructions in `workers/` and `stages/`. Check the tools that each file
in `automations/` allows. For the first deployment, also set
`enabled: false` in each `automation.md`.

Sign in. Then update the generated files:

```sh
gh auth login
gh factory plan
```

`plan` updates the generated files, then compares the factory with GitHub. It
never changes GitHub. To update only the files, without a login or network, add
`--offline`.

Read the changes in `.github/automations/`. Each file shows the settings and
the exact prompt that `apply` sends. GitHub does not read these files, so a
merge alone changes nothing there.

### 3. Prepare GitHub

1. Create the labels with the commands in the
   [setup guide](examples/starter-factory/README.md#prepare-the-repository).
   `init` also puts this guide in `.github/factory/README.md`.
2. Protect the default branch. Require reviews and CI checks.
3. Commit `.github/factory/`, `.github/automations/` and `.github/skills/`.
   Merge them into the default branch so that Copilot can find the skills.

### 4. Check the live repository

Run two checks that read from GitHub and change nothing there:

```sh
gh factory validate --live
gh factory plan
```

`validate --live` checks the repository policy, the events and the tools.
It cannot check your Copilot plan or your access to the model. `plan` lists
each change that `apply` will make.

### 5. Deploy with all automations off

Make sure that `enabled: false` is set in each `automation.md`. `apply` shows
the plan and changes nothing until you type `yes`.

```sh
gh factory apply
```

`apply` creates the automations on GitHub. It also updates local files:

- For a factory with a Blueprint, `plan` previews a factory map for the root
  `AGENTS.md`. `apply` creates the file if needed or updates only its marked
  section, preserving the rest. The map uses this factory's description, stages
  and triggers. There is no opt-out; factories without a Blueprint skip it.
- `.github/factory/.copilot-factory.lock.json` records the ID of each
  automation. **If you lose these IDs, the next `apply` creates duplicates.**

Commit the changed files and merge them into the default branch. Then open
**Agents → Automations** in the repository on GitHub. Set an AI credit limit
for each automation.

### 6. Turn the automations on

Get approval from the person who pays for the runs. Then set `enabled: true`
in each `automation.md` and run:

```sh
gh factory plan
gh factory apply
```

**Runs can now start and cost money.** Commit the changed files. Open a small
issue and follow it to the merge.

### Stop the factory

To stop new runs immediately, disable the automations in
**Agents → Automations**. Also set `enabled: false` in your files. If you
do not, the next `apply` enables them again.

## See what the factory did

```sh
gh factory control
```

Run this command in a checkout that has a committed factory. Then open the
URL that it prints. **Mission Control** shows the runs, their logs and the
work that needs attention. It runs on your computer, reads GitHub with your
`gh` login and starts no agents.

You can also save runs and grade them, for example to compare two versions
of a prompt. See [Browse and evaluate factory runs](docs/evals.md).

## Find more information

| Task | Document |
| --- | --- |
| Set up labels, handle a request or recover failed work | [Starter factory guide](examples/starter-factory/README.md) |
| Select a host, manage generated files or IDs, import automations | [Operate a factory](docs/operations.md) |
| Write your own factory, or see what is not supported | [Copilot profile](docs/copilot-profile.md) |
| Start from a smaller example | [Repo triage](examples/repo-triage) |
| Understand the design | [RFC 0001](docs/rfcs/0001-ofs-blueprints.md) |

`gh factory` supports a part of the
[Open Factory Spec (OFS) 0.2.0](https://github.com/warpdotdev/open-factory-spec/blob/131a6e04ef01c287967a0470a55a9cf48b05b907/SPEC.md).

## Develop and test

Run these commands in the `gh-factory` folder before pushing. Use Node.js 24.
The Go suite skips browser and offline grading tests if their tools are missing.

```sh
npm ci && npx playwright install chromium  # once, for the browser tests
npm install -g @microsoft/vally-cli@0.23.0 # once, for the grading tests
go vet ./...
go test ./...
node --test internal/evals/testdata/compare.test.cjs
go build .
gh factory validate examples/starter-factory
gh factory validate examples/repo-triage
```

The last command also prints a note, because the starter factory provides
the skills in this repository.

After you edit an example, run `gh factory plan --offline` with its folder to
update the generated files.

`init` copies `examples/starter-factory`. Run `go build .` after you change
that folder. Both examples target this repository, so tell the skill which
folder to use.

## Where everything runs

`gh factory` and Mission Control run on your computer. GitHub stores the
automations outside Git. Each run is a GitHub Actions job, by default on a
virtual machine that GitHub hosts in Azure.

```mermaid
flowchart TB
  subgraph local["Your computer"]
    source["<b>Git checkout</b><br/>factory · skills · lockfile"]
    cli["<b>gh factory</b><br/>validate · plan · apply"]
    control["<b>Mission Control</b><br/>local UI · SQLite"]
  end

  subgraph github["GitHub"]
    repo["<b>Repository</b><br/>issues · PRs · labels · skills"]
    auto["<b>Copilot automations</b><br/>prompts · triggers · run records"]
  end

  subgraph env["GitHub Actions"]
    runtime["<b>Copilot cloud agent</b><br/>Ubuntu VM · agent firewall"]
  end

  models["<b>Copilot model API</b>"]

  source -- "you push" --> repo
  source --> cli
  cli -- "apply" --> auto
  auto -- "runs and logs" --> control
  repo -- "events" --> auto
  auto -- "starts a run" --> runtime
  runtime -- "comments · labels · draft PRs" --> repo
  runtime -- "prompts" --> models
```

### Why we want ACA sandboxes

Runs and CI jobs use the same runners, and each new PR adds more CI jobs. We
want to move the runs to
[Azure Container Apps (ACA) Sandboxes](https://learn.microsoft.com/en-us/azure/container-apps/sandboxes-overview).
Microsoft says that Copilot's cloud sandboxes
[already use them](https://techcommunity.microsoft.com/blog/appsonazureblog/whats-new-in-azure-container-apps-at-ignite26/4573042),
but we found no setting that selects them for automations.

- Runs would not wait for CI runners.
- A sandbox can pause while the agent waits for the model. A runner stays
  busy for the full run.
- Each sandbox is isolated and has its own network rules. It can connect to
  a private network without a separate pool of runners.
