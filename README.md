# <img src="internal/evals/icon.svg" alt="" width="32" height="32"> gh-factory

**Run your team's development workflow as GitHub Copilot automations, and
keep the important decisions with people.**

You describe the workflow in files in your repository: which agent responds
to which event, what it must achieve and where a person decides.
`gh factory` translates these files into Copilot automations on GitHub.
Copilot then triages issues, writes code and reviews pull requests (PRs).
People approve the plan and merge the result.

- **Review the workflow like code.** Every prompt, trigger and tool that
  Copilot receives is a file. You read the diff in a PR before anything runs.
- **People make two decisions.** They approve a proposal before Copilot
  writes code, and they merge. GitHub ignores the approval label when Copilot
  adds it, and no automation has a tool to merge.
- **Start small.** Nothing costs money before you deploy, and most steps work
  offline. You can deploy one stage and add others later.

This project is a proof of concept. The files use a part of the
[Open Factory Spec (OFS) 0.2.0](https://github.com/warpdotdev/open-factory-spec/blob/131a6e04ef01c287967a0470a55a9cf48b05b907/SPEC.md).

## How people and agents work together

This repository includes one example workflow, the **starter factory**. It
takes an issue to a reviewed PR:

1. **You** open an issue, or ask Copilot to file one.
2. **Copilot** answers, asks a question or proposes a change.
3. **You** approve the proposal with the `factory:ready` label.
4. **Copilot** writes the code and opens a draft PR.
5. **Copilot** reviews and tests the PR in a separate session. It can fix
   confirmed problems up to two times.
6. **You** merge the PR.

Each Copilot step is a separate automation. Each run is a new Copilot
session that remembers nothing from earlier runs. The runs hand work to each other through
comments, labels and attachments on the issue and the PR. So the issue and
the PR always show what happened and what waits for a person.

In a test in December 2026, a maintainer asked Copilot in Slack to add a
short section to a README. Copilot filed an issue with the goal, the scope
and the approval that was needed. Two minutes later, Triage posted a
proposal on the issue and asked: "Do you approve this change without a
separate spec?" Nobody added the approval label, so the work stopped there.
No code was written without approval.

## Try it offline

After the install, this needs no GitHub login, no Copilot plan and no
network. It starts no agents and costs nothing.

You need Git, [Go](https://go.dev/dl/) 1.25 or later and the
[GitHub CLI](https://cli.github.com/) (`gh`).

```sh
git clone https://github.com/swnger/gh-factory.git
cd gh-factory
go build .
gh extension install .
gh factory validate examples/starter-factory
```

`gh` runs the program from this folder, so keep the folder. To update, run
`git pull` and `go build .` in it. `validate` changes no files and prints:

```text
File structure — passed
Automation settings — passed for swnger/gh-factory (7 automations)
Generated files — current
Live availability — unchecked
```

Now read what Copilot would receive:

- [`factory.yaml`](examples/starter-factory/factory.yaml) names the stages,
  the approvals and the AI model.
- [`rendered/triage.md`](examples/starter-factory/rendered/triage.md) is the
  Triage automation exactly as GitHub would get it: model, tools, triggers
  and the full prompt. Each automation has one such file.

To see the factory in your own repository, still offline, go to its checkout
and run `gh factory init`. It writes files only. See
[Go live](#go-live) for the next steps.

## What costs money

**Only an automation run costs money, and only `gh factory apply` can turn
one on.**

| You run | Needs | Changes | Costs |
| --- | --- | --- | --- |
| `init`, `validate`, `plan --offline` | Nothing | Local files only | Nothing |
| `plan`, `validate --live`, `control`, `import`, `link`, `forget` | A `gh` login | Local files only | Nothing |
| `apply`, `delete` | A `gh` login with write access | Automations on GitHub | `apply` can enable runs |
| An automation run | A paid Copilot plan | Issues, PRs and labels | AI Credits and Actions minutes |

The starter factory uses *shared* automations, so the repository owner pays.
A small change uses at least three runs: Triage, Implementation and Review.
The daily Observer runs even when there is no work. Review also starts for
Copilot PRs that the factory did not create. One test used 153 AI Credits
for 14 runs at low reasoning effort. The starter uses high effort.

`gh factory` cannot set a spending limit, because GitHub's API for
automations has no field for it. Set
[AI credit limits](https://docs.github.com/en/copilot/how-tos/use-copilot-agents/cloud-agent/create-automations#setting-ai-credits-limits)
for each automation on GitHub.

## What GitHub enforces and what the prompts ask

A prompt guides Copilot but cannot stop it. Put each rule that must hold in
a GitHub setting.

| Rule in the starter factory | Who enforces it |
| --- | --- |
| Events from people without write access start no runs. | GitHub, with the actor restriction |
| Copilot cannot approve its own proposal. | GitHub: the approval trigger ignores labels that Copilot adds |
| A run uses only the tools in its automation. None can merge. | GitHub, with the tool list |
| A run that an event starts cannot change unrelated issues or PRs. | GitHub, with the write scope. Scheduled runs can change anything, so the Observer gets read-only tools. |
| A PR needs reviews and CI before merge. | GitHub, with branch protection where your plan supports it |
| The code stays within the approved proposal. | The prompt |
| At most two automatic fixes, and one writer at a time, per PR. | The prompt |
| Review runs after each new commit. | GitHub's push trigger, but in tests it started Review after only three of five automatic fixes |
| Stages, transitions and gates in `factory.yaml`. | Nobody. `validate` warns about gaps but runs and blocks nothing. |

## Ideas behind the design

**A translator, not a workflow engine.** `gh factory` joins your worker,
automation and stage text into one prompt and adds no words. It never grants
a tool or widens the write scope. It does not run transitions or enforce
gates. Your prompts and your GitHub settings decide what happens.

**The starter factory is one example.** Change its stages, labels and
prompts, or [write your own factory](docs/copilot-profile.md). A smaller
example, [repo triage](examples/repo-triage), has two automations and no
stages.

**Adopt one stage at a time.** Each automation works alone. A factory with
only Triage passes `validate` with warnings about the missing stages. It
gives each new issue an answer, a question or a proposal. A person can then
implement the proposal in any way.

**Describe goals and handoffs, not methods.** Each worker gets its goal, its
limits and the evidence that shows success. The model chooses how to reach
the goal. The prompts state exactly what the next stage or a person reads,
and leave the rest to the model. Approvals are labels, attributed to the
account that adds them. Teams decide whether to delegate approval to their
own agents.

**Files describe what you want. GitHub stores what runs.** GitHub keeps
automations outside Git, so a merge changes nothing there until you run
`apply`. People can also edit an automation on GitHub. `gh factory plan`
and **Agents → Automations** on GitHub show the live state.

## Go live

Test in a private test repository first. Then repeat the steps in your real
repository. Runs in the test repository also cost money.

### Requirements

- A **private or internal repository** on GitHub.com or GitHub Enterprise
  Cloud. GitHub does not run automations in public repositories, and does
  not support GitHub Enterprise Server. For data residency, see
  [Choose a GitHub host](docs/operations.md#choose-a-github-host).
- **Write access** to the repository.
- A **paid Copilot plan**: Pro, Pro+, Max, Business or Enterprise.
- **Copilot cloud agent and automations allowed** in the repository. For
  Business and Enterprise, an administrator enables cloud agent. An
  organization must also allow cloud agent use billed to the organization.
  [Managed user accounts](https://docs.github.com/en/enterprise-cloud@latest/admin/managing-iam/understanding-iam-for-enterprises/abilities-and-restrictions-of-managed-user-accounts#github-copilot)
  cannot use it in their personal repositories.

Each run is a GitHub Actions job on a virtual machine that GitHub hosts.
`gh factory` and Mission Control run on your computer.

### 1. Create the factory

In the checkout of your repository, run:

```sh
gh factory init
```

`init` writes the source to `.github/factory/`, the generated automations to
`.github/automations/` and five skills to `.github/skills/`. It replaces no
files. If the checkout has no GitHub remote, add `-R OWNER/REPO`. To undo,
delete the new files that `git status --short -uall` lists.

### 2. Choose the stages and adapt them

Delete the folders in `.github/factory/automations/` that you do not want
yet. Triage alone is a good start: each proposal then waits on the issue for
a person. The observers list the automations they watch in
`automation_ids`, so remove deleted names there or delete the observers too.
Then:

- Set `enabled: false` in each remaining `automation.md` for the first
  deployment.
- Check the repository and model in `factory.yaml`.
- Edit the instructions in `workers/` and `stages/`. Tell the workers how to
  build and test your code.
- Check the tools in each `automation.md`.

Run `gh factory plan --offline` and read `.github/automations/`. These files
show the settings and the exact prompts that `apply` sends.

### 3. Prepare GitHub

1. Create the labels from the
   [starter factory guide](examples/starter-factory/README.md#create-the-labels).
   `init` also copies this guide to `.github/factory/README.md`.
2. We recommend protecting the default branch with required reviews and CI
   checks. In private repositories,
   [branch protection](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches)
   needs a paid GitHub plan. The factory also works without it.
3. Commit `.github/factory/`, `.github/automations/` and `.github/skills/`,
   and merge them into the default branch. Copilot finds skills only there.

### 4. Compare with GitHub

These commands read GitHub and change nothing there:

```sh
gh auth login
gh factory validate --live
gh factory plan
```

`validate --live` checks the repository policy, the events and the tools.
It cannot check your Copilot plan or your access to the model. `plan` lists
each change that `apply` would make.

### 5. Deploy with all automations off

```sh
gh factory apply
```

`apply` shows the plan and changes nothing until you type `yes`. It creates
the automations on GitHub and updates two local files:

- `.github/factory/.copilot-factory.lock.json` stores the ID of each
  automation. **Without these IDs, the next `apply` creates duplicates.**
- The root `AGENTS.md` gets a marked section that maps the stages of the
  factory. `apply` keeps the rest of the file.

Commit both files. Then open **Agents → Automations** in the repository on
GitHub and set an AI credit limit for each automation.

### 6. Turn the automations on

Get approval from the person who pays. Set `enabled: true` in each
`automation.md`, then run `gh factory plan` and `gh factory apply`.
**Runs can now start and cost money.** Commit the changed files. Open a
small issue and follow it to the merge.

### Stop the factory

To stop new runs now, disable the automations in **Agents → Automations**.
Also set `enabled: false` in your files. Otherwise the next `apply` turns
them on again.

## What people decide

**Approve a proposal.** Read the latest proposal on the issue, then add
`factory:ready`. The label approves that proposal and the document versions
that it lists. Agree who in your team can add it.

**Request a change.** Wait until no fix is running. Describe the change on
the PR, then add `factory:autofix`. A request from a person works even after
the two automatic fixes.

**Merge.** Look for `NO BLOCKERS` and `PASS` in one review of the current
commit. Check CI and open conversations. By default, GitHub runs CI on a
Copilot PR only
[after a person with write access approves it](https://docs.github.com/en/copilot/concepts/agent-capabilities/agent-powered-workflows-and-operations/about-automations#security-and-safety).

**Do not merge a commit that has no review.** An automatic fix does not
always start a new review. To start one, open the Review automation on
GitHub, select **Run** with the **Manual** trigger, and give the PR URL and
its full head SHA.

You can also ask Copilot in chat, Slack or your editor. The
**factory-orchestration** skill tells it how to file work, check progress
and find the decisions that wait for you.

The [starter factory guide](examples/starter-factory/README.md) explains
each step, the labels and how to recover failed work.

## What we have not tested on GitHub

Try these in a test repository before you depend on them:

- The current prompts. Our live tests used earlier wording.
- A Slack request beyond Triage, and any request from Teams. The Slack test
  ended at the proposal.
- A manual `factory:autofix` request after both automatic fixes.
- Two requests at the same time, or a repeated or outdated request.
- An approval that someone withdrew, or a missing implementation handoff.
- The reports of Observer and PR failures after a run fails.
- The display of images and videos on the artifact pages. The uploads work.

## See what the factory did

```sh
gh factory control
```

Run this in a checkout with a committed factory, then open the URL that it
prints. **Mission Control** shows the runs, their logs and the work that
needs attention. It reads GitHub with your `gh` login and starts no agents.
You can also save runs and grade them offline, for example to compare two
versions of a prompt. See [Browse and evaluate factory runs](docs/evals.md).

## Find more information

| Task | Document |
| --- | --- |
| Create labels, follow a request or recover failed work | [Starter factory guide](examples/starter-factory/README.md) |
| Choose a host, manage generated files and IDs, import or delete automations | [Operate a factory](docs/operations.md) |
| Write your own factory and see what is not supported | [Copilot profile](docs/copilot-profile.md) |
| Understand the design decisions | [RFC 0001](docs/rfcs/0001-ofs-blueprints.md) |

## Develop and test

Run these commands in the `gh-factory` folder before you push. Use Node.js
24. The Go tests skip the browser and grading tests if their tools are
missing. The tests use a fake GitHub and call no model.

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

After you edit an example, run `gh factory plan --offline` with its folder.
`init` copies `examples/starter-factory` into the program, so run
`go build .` after you change that folder.

## License

`gh-factory` is available under the [MIT License](LICENSE). Bundled
third-party schemas, skills and fonts retain their own licenses.
