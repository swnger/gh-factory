# <img src="docs/logo.svg" alt="" width="32" height="32"> gh-factory

`gh factory` turns a workflow you keep in Git into GitHub Copilot automations.
The example takes an issue from triage to a pull request, with human approval
before implementation. **You can generate and inspect the prompts and skills
locally without a GitHub login, a Copilot plan or a paid run.**

## Try it offline

From the root of this source checkout, use Go 1.25 or later and Git.
The first build may need to download Go dependencies. Everything after the
build works offline. The example repository name is a placeholder.

```sh
demo=$(mktemp -d)
go build -o "$demo/gh-factory" .
cd "$demo"
git init -q
./gh-factory init -R github.com/example/demo
./gh-factory validate
./gh-factory build --check
ls .copilot-factory/prompts
```

Expect `Live availability — unchecked` and current generated files. Read the
prompts alongside `.github/skills/` in the temporary checkout. No agents run.
Return to the source checkout with `cd -` before installing the extension.

## Can I run this on GitHub?

**Public repositories cannot run Copilot automations.** Choose a private or
internal repository with write access. GitHub also excludes repositories
owned by [managed user accounts](https://docs.github.com/en/enterprise-cloud@latest/copilot/concepts/agents/cloud-agent/about-automation-rationale-and-approvals).
You need Copilot Pro, Pro+, Max, Business or Enterprise. Enable Copilot cloud
agent and allow automations for the repository. For Business or Enterprise,
an administrator must enable the cloud agent policy. Organizations must also
allow organization-billed cloud agent usage for shared automations.

**Live runs can cost money.** The reference factory enables seven shared
automations when you apply it. Each run uses GitHub AI Credits and GitHub
Actions minutes. GitHub bills credits to the repository owner for shared
automations and to the creator for personal ones. The repository owner pays
for Actions minutes in both cases. Review [GitHub's eligibility and billing rules](https://docs.github.com/en/copilot/concepts/agent-capabilities/agent-powered-workflows-and-operations/about-automations)
and [check the live repository](#check-the-live-repository) before applying.

## How it works

`gh factory` compiles an [Open Factory Spec (OFS) 0.2.0](https://github.com/warpdotdev/open-factory-spec/blob/131a6e04ef01c287967a0470a55a9cf48b05b907/SPEC.md)
factory for GitHub Copilot. The reference factory produces cloud automation
definitions and four skills: [Foreman](.github/skills/foreman/SKILL.md),
[GitHub artifacts](.github/skills/github-artifacts/SKILL.md),
[GitHub reactions](.github/skills/github-reactions/SKILL.md) and
[technical writing](.github/skills/technical-writing/SKILL.md).

This project is a proof of concept. The GitHub Copilot execution profile
uses GitHub events to start separate sessions. Issues and pull requests (PRs)
hold the decisions and evidence. The profile does not implement the full
OFS runtime. Read the [profile and limits](docs/copilot-profile.md) before use.

## Design for the next generation of models

**Standardize how agents collaborate. Give them freedom in how they think.**

The factory defines who can act, what needs human approval and what evidence
the next agent needs. Agents use the issue, the code and the conversation
to decide how to solve the problem. For example, a small fix can go straight
from triage to approval. A change with several viable designs may need a
proposal that explains the tradeoffs.

As models improve, they should be able to make better choices without a
change to the workflow. Before adding a rule, ask whether a more capable
model would still need it.

## Install the extension

Use Go 1.25 or later and the GitHub CLI. Run these commands in this clone.

```sh
go build .
gh extension install .
```

## Choose a GitHub host

GitHub.com is the default. For GitHub Enterprise Cloud with data residency,
use your tenant's **web hostname**, such as `octocorp.ghe.com`. Sign in before
making live requests. `init` works without a login.

```sh
gh auth login --hostname octocorp.ghe.com
gh factory init -R octocorp.ghe.com/acme/payments
gh factory validate
```

`init`, `pull` and `evals` use `-R [HOST/]OWNER/REPO` first, then
[`GH_REPO`](https://cli.github.com/manual/gh_help_environment), then the Git
fetch remote (`origin` preferred). A remote supplies its own host, including
SSH remotes like `octocorp@octocorp.ghe.com:acme/payments.git`. For a bare
`OWNER/REPO`, set `GH_HOST=octocorp.ghe.com` to change the default. Use
`-R github.com/acme/payments` to override it for one command.

`init` and `pull` save the tenant in `factory.yaml` under `x-copilot.host`.
`validate`, `plan`, `apply` and `delete` use that file regardless of shell
settings. Existing factories without a host still target GitHub.com. Keep a
separate directory per target: a lockfile from another host will be rejected.

For `octocorp.ghe.com`, web links use `https://octocorp.ghe.com` and
[REST requests](https://docs.github.com/en/enterprise-cloud@latest/admin/data-residency/about-github-enterprise-cloud-with-data-residency#api-access)
use `https://api.octocorp.ghe.com`. GitHub Enterprise Server is unsupported.
GitHub CLI uses `GH_TOKEN` or `GITHUB_TOKEN` ahead of stored logins on both
cloud hosts. Unset those variables when switching between stored accounts.
Offline tests verify routing, not whether your tenant offers Copilot
automations or agent tasks. Check `gh factory validate --live` before deployment.

## Browse and evaluate runs

Run `gh factory control` in a checkout with a committed factory to start
Mission Control, the local UI. Use `--factory-dir examples/repo-triage` to
inspect the smaller example, which has automations and no blueprint. Open the
printed URL to browse GitHub tasks, inspect sessions, freeze cases, grade reports
offline with Vally and compare revisions. Mission Control automatically reads
recent factory runs and caches their logs locally. **All agent tasks** also
shows other work in the repository. Use `-R [HOST/]OWNER/REPO` to select the
history repository. Save an eval set to keep its evidence across refreshes.
To [flag an eval candidate](docs/evals.md#flag-an-eval-candidate-on-github),
label the issue or PR `eval: candidate`. The next refresh picks it up.
You can change the label in `factory.yaml`.
The [eval guide](docs/evals.md) walks through the review pair, local SQLite
storage and the comparison contract. Eval commands never enable automations.

## Start a factory

Run these commands in a new target repository. Use a local Git checkout
with a GitHub remote. If Git cannot identify the repository, use
`gh factory init -R OWNER/REPO`.

```sh
gh factory init
gh factory validate
gh factory build --check
```

`init` installs the editable [reference factory](examples/reference-factory)
in `.copilot-factory` by default and the skills in `.github/skills/`.
It refuses an existing factory directory or a conflicting skill and leaves
unrelated skills alone. All three commands work offline. No GitHub settings change.

`init` and `build` write skills to the root of the Git checkout containing the
factory. Outside Git, they use the factory directory's parent. To preview
skill changes elsewhere, run `gh factory build --skills-dir preview/skills`.

1. Check the target repository and model in `factory.yaml`.
2. Edit the workers, procedures, gates, events and tool lists.
3. Build the prompts, skills and hooks, and read their diff.
4. Commit the source and generated files together.

```sh
gh factory build
gh factory build --check
```

The compiler adds no text to a prompt. `build` writes each
automation's prompt to `prompts/<slug>.md` in the factory directory,
exactly as apply sends it. The command owns that folder and removes the
files of deleted automations. `validate` warns when any generated file is
out of date. `plan` warns and `apply` refuses when a written prompt differs
from the source.

`build` writes one folder per skill in `.github/skills/`, where
Copilot offers it to every session in the repository by its description.
`foreman/SKILL.md` contains only the Foreman worker's description and
instructions under the generated skill name. The reference Foreman reads
`factory.yaml` and the relevant `automations/<slug>/automation.md` directly
from the factory directory. Changing a trigger alone requires no skill update.

Each folder in `skills/` of the factory directory is copied whole as a shared
skill. Shared skills never go into a prompt, because a session loads a
skill only when it seems relevant. Put rules a worker must always follow
in its worker file.

The generator marks each `SKILL.md` it writes and manages only marked
folders. It removes marked folders and files whose source is gone. It
refuses to write into an unmarked folder with a generated name, and it
refuses symbolic links. Handwritten skills with other names stay
unchanged. See the [original example](docs/handwritten-foreman/SKILL.md).
`--check` reports missing, stale or unexpected files. It makes no changes.

Factory-level `hooks` in `factory.yaml` name directories of Copilot hook
files. `gh factory build` combines them, in the listed order, into
`.github/hooks/gh-factory.json` in the factory's repository, where Copilot
cloud agent runs them in every session. Commit the generated file to the
default branch: Copilot loads hooks only from there. See
[the profile](docs/copilot-profile.md#add-hooks) for the format and limits.

To use another directory, give the same directory to each command.

```sh
gh factory init ./factory -R acme/payments
gh factory validate ./factory
gh factory build ./factory
```

## Follow the reference workflow

Open one issue or ask the Foreman to find existing work first.
The generated `AGENTS.md` calls for simplified technical English in all
communication, including issue and PR comments and generated documents.
Workers use 👀 only while working on a request. Read the latest comment
for results or questions. Reactions never approve work.

Triage can answer a question, propose a small change directly or ask Spec
to help with a decision. Spec chooses which issue artifacts will help:
a problem statement (PRD), a design proposal (RFC), a record of an architecture
decision (ADR) or none. A writer can answer a question on the issue in their
own words. A maintainer adds `factory:ready` once to approve the proposal
and the exact versions it includes. Editing a document or replying to a
question never starts implementation.

The implementation worker links the draft PR to the issue and records
the proposal, branch and commit in an issue comment. An independent reviewer
listens for draft creation and pushes. Check for both review and verification
verdicts on the latest commit, especially after an automatic fix.
It can link detailed evidence in a PR artifact for that commit.
For confirmed defects within scope it requests `factory:autofix`. The same
implementation worker revises the PR in a fresh session. Two numbered labels
track automatic rounds per PR. If the review still finds blockers after both
rounds, it adds `factory:needs-human`. A verified maintainer's request on
the current PR head takes priority, even after the limit. Only `factory:autofix`
starts a revision. A person decides when to merge. Two read-only observers
report failures.

The [setup guide](examples/reference-factory/README.md) gives the labels,
permissions and checks. The [smaller example](examples/repo-triage)
uses worker targets and excludes issues that Copilot creates.

## Check the live repository

Authenticate with GitHub. Run these read operations before any deployment.

```sh
gh factory validate --live
gh factory plan
```

Validation reports OFS validity, target support and live availability
separately. Live validation, plan and apply check repository visibility first.
Live validation also checks repository policy, trigger names and tool IDs.
It cannot prove plan eligibility, model access, filter behavior, approval identity or
client integration. See the [verification record](docs/verification.md).

The plan compares compiled definitions with GitHub. For a Blueprint it also
previews **How this factory works** in the root `AGENTS.md` of the Git
checkout containing the factory. Write the overview in `factory.yaml`'s
`description` and the stage summaries in `outputs`. The CLI renders these
alongside the enabled triggers, worker assignments and a Mermaid diagram of
handoffs. It calls no model. Worker-only imports leave this file alone.

## Manage automation IDs

**The reference factory enables seven shared automations, including an
automatic PR writer. Deployment can cause charges.** The checked-in factory
also keeps `verify` disabled for existing lockfiles. New factories omit it.
Test the label handoff without push access in an isolated repository first.
Use `gh factory apply` only after approval. After preflight, apply updates
the local `AGENTS.md` block before writing to GitHub. It preserves text
outside the markers. Review and commit the file to the default branch so
Copilot can read it. The map describes the intended setup, even if a later
GitHub write fails. It does not prove which automations are running.

Commit `.copilot-factory.lock.json` after a successful import or apply.
The lockfile associates local directory names with remote IDs. Without
these IDs, apply creates new automations. GitHub permits duplicate display
names. Apply saves each confirmed ID before the next write.
If a write has an unknown result, inspect GitHub and the lockfile before
you retry. Run one write operation at a time. The local lock cannot protect
other clones or CI jobs.

- `gh factory pull imported -R OWNER/REPO` imports live definitions into a
  new directory. It preserves the prompts and IDs. A remote prompt cannot
  restore the original workers, gates or Blueprint. Supply Foreman policy
  before you generate a skill from an import.
- `gh factory delete SLUG --yes` deletes the automation with the saved ID.
  The source remains. A later apply can create the automation again.
  Apply never removes a remote automation because a local file is missing.
- Group management is experimental. Use `--experimental-groups` with live
  validation, plan, apply or pull to enable it. Otherwise the command leaves
  existing memberships and group IDs unchanged. For imports, use `--type`,
  `--group` or `--ungrouped` to select one set. Group filters require group access.

## Develop and test

In this checkout, pass `examples/reference-factory` to check the source
that `init` embeds. Specify that directory when asking the Foreman about
the reference workflow, since both examples name this repository.

```sh
npm ci && npx playwright install chromium  # once, for the evals UI browser tests
go test ./...
node --test internal/evals/testdata/compare.test.cjs
go vet ./...
go build .
gh factory validate examples/reference-factory
gh factory validate examples/repo-triage
gh factory build examples/reference-factory --check
```

See [RFC 0001](docs/rfcs/0001-ofs-blueprints.md) for the design and
[the profile](docs/copilot-profile.md) for the schema update procedure.

## See where everything runs

The CLI and evals run on your machine. GitHub stores the automations,
watches the repository and starts one Copilot cloud agent session for each
run. Each session runs as a GitHub Actions job on a GitHub-hosted runner,
which is a full Azure virtual machine.

```mermaid
flowchart TB
  subgraph local["Your machine"]
    cli["<b>gh factory</b><br/>factory source · lockfile<br/>validate · plan · apply"]
    evals["<b>gh factory control</b><br/>local UI · SQLite · Vally"]
  end

  subgraph github["GitHub: github.com or TENANT.ghe.com"]
    repo["<b>Repository</b><br/>issues · PRs · labels<br/>.github/skills"]
    auto["<b>Copilot automations</b><br/>definitions · triggers<br/>task records"]
  end

  subgraph env["Agent execution environment"]
    runtime["<b>Copilot cloud agent</b><br/>GitHub Actions job<br/>on a hosted Azure VM<br/>Ubuntu · agent firewall"]
  end

  models["<b>Copilot model API</b>"]

  cli -- "push source and skills" --> repo
  cli -- "plan · apply · pull · delete" --> auto
  evals -- "read tasks and session logs" --> auto
  repo -- "issue, PR and label events" --> auto
  auto -- "one session per run" --> runtime
  runtime -- "comments · labels<br/>commits · draft PR" --> repo
  runtime -- "prompts" --> models
```

`gh factory` compiles and checks the factory offline. `plan`, `apply`,
`pull` and `delete` call the agent automations API with your `gh` login.
`control` reads runs from GitHub, serves a loopback UI and stores cases in
local SQLite. Commit and push the source and the generated skills yourself.

GitHub stores the automation definitions outside Git. A repository event or
schedule fires a trigger, and GitHub applies its filters. Each run starts a
session with the compiled prompt and the allowed tools. The agent clones the
repository and reads the skills in `.github/skills/`. It sends prompts to
the Copilot model API and writes to GitHub only through its tools. A label
it adds is the next event.

### Why we want ACA sandboxes

Agent sessions and CI compete for the same runner capacity, and both grow
as more teams run factories. Each factory starts more sessions, and its
pull requests add more CI jobs. [Azure Container Apps (ACA)
Sandboxes](https://learn.microsoft.com/en-us/azure/container-apps/sandboxes-overview)
already run [Copilot's cloud sandboxes](https://docs.github.com/en/copilot/concepts/security-governance-and-network-settings/about-cloud-sandboxes),
but automations can't choose them today.

- A separate pool would keep agent sessions from queuing behind CI. One
  sandbox group can burst to thousands of sandboxes.
- A session spends most of its time waiting for the model. A microVM that
  starts in under a second and can be suspended fits that better than a
  full VM held for the whole session.
- Each sandbox gets its own microVM and egress policy, and ACA supports
  virtual network integration, so private network access wouldn't depend
  on a scarce VNet runner pool.
