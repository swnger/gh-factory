# <img src="internal/evals/icon.svg" alt="" width="32" height="32"> gh-factory

**Define GitHub Copilot cloud automations declaratively.** `gh factory` is
a GitHub CLI extension that turns YAML and Markdown into automations using
a [subset of the Open Factory Spec (OFS)](docs/copilot-profile.md).

Version prompts, triggers, models and tools together in Git. Share a
definition with another team and they can deploy it to their own repository.
When you change a prompt, [compare the recorded outputs](docs/evals.md#compare-two-recorded-revisions)
of both versions on the same test cases.

> **Proof of concept.** GitHub's new automations API doesn't yet expose
> everything the web UI offers. Use **Agents → Automations** on GitHub to
> set AI credit limits and manage [automation groups](docs/operations.md#use-automation-groups).

[Try offline](#try-it-offline) · [Write a factory](docs/copilot-profile.md#define-a-factory) · [Costs and limits](#go-live)

## Try it offline

Install from source with Git, [Go 1.25+](https://go.dev/dl/) and the
[GitHub CLI](https://cli.github.com/). After installation, the example needs
no network, GitHub login or Copilot subscription.

```sh
git clone https://github.com/swnger/gh-factory.git
cd gh-factory
go build .
gh extension install .
gh factory validate examples/repo-triage
```

`validate` checks the source and the generated files without writing anything.
Expect two automations, `Generated files — current` and `Live availability — unchecked`.
The note about skills is expected: the starter owns them in this checkout.

To include new issues that already have labels, change one line in
[Issue Triage's `automation.md`](examples/repo-triage/automations/issue-triage/automation.md):

```diff
-      query: "is:open no:label"
+      query: "is:open"
```

Regenerate the files and inspect the diff:

```sh
gh factory plan --offline examples/repo-triage
git diff -- examples/repo-triage
```

Only the query changes in the [generated automation](examples/repo-triage/rendered/issue-triage.md).
The prompt and permissions stay intact.

Keep the checkout: `gh` runs the binary here. To update, run `git pull`
and `go build .`.

## Choose a starting point

| Example | What runs |
| --- | --- |
| [Repo triage](examples/repo-triage) | Two automations, no stages. Triage an issue, then check for a linked PR. |
| [Starter factory](examples/starter-factory) | Triage, Spec, Implementation and Review, plus two optional observers. |

`gh factory init` copies the optional starter into your repository. A
maintainer approves the proposal with `factory:ready`. Copilot implements it,
then a separate session reviews and tests the published change. Review can
request up to two automatic corrections from the same Implementation
automation. A person merges.
You can also deploy Triage alone and handle implementation yourself.

Those conventions belong to the starter. `gh factory` combines worker,
automation and stage instructions without adding prompt text or permissions.
GitHub runs the automations. **OFS gates and transitions are metadata.**
Use GitHub triggers, tool restrictions and branch protection for rules you
need to enforce.

See [RFC 0001](docs/rfcs/0001-ofs-blueprints.md) for how the CLI maps
[OFS 0.2.0](https://github.com/warpdotdev/open-factory-spec/blob/131a6e04ef01c287967a0470a55a9cf48b05b907/SPEC.md)
to Copilot automations.

## Go live

Merging a change doesn't deploy it. `gh factory plan` compares your files
with GitHub. `gh factory apply` deploys the changes you confirm.

> [!WARNING]
> **`apply` can enable paid runs.** `init`, `validate` and `plan` start none.
> The four core automations start enabled. Both observers start disabled.
> GitHub bills the repository owner for AI Credits and Actions minutes on
> shared runs, including Review after a successful no-op. For an existing
> deployment, [keep the old IDs and history](examples/starter-factory/README.md#upgrade-an-existing-factory).

Deployment requires write access to a private or internal repository on
GitHub.com or Enterprise Cloud, a paid Copilot plan, and permission to use
cloud agent and automations.

Follow the [first deployment guide](docs/deploy.md) to deploy with
`enabled: false`, set credit limits on GitHub and enable only the triggers
you want.

## After deployment

- [Operate a factory](docs/operations.md): compare local files with GitHub,
  recover automation IDs, import existing automations or delete them.
- [Run the starter](examples/starter-factory/README.md#process-a-change):
  approve proposals, request fixes and check that Review covered the latest commit.
- [Mission Control](docs/evals.md): run `gh factory control` to inspect runs
  and logs with your `gh` login. Save runs to compare prompt versions offline.

## Develop and test

Use Node.js 24 for the browser and grading tests. Go skips those tests if
their tools are missing. The suite uses a fake GitHub and calls no model.

```sh
npm ci && npx playwright install chromium
npm install -g @microsoft/vally-cli@0.23.0
go vet ./...
go test ./...
node --test internal/evals/testdata/compare.test.cjs
go build .
gh factory validate examples/starter-factory
gh factory validate examples/repo-triage
```

After editing an example, run `gh factory plan --offline` with its folder.
Rebuild after changing the starter because the binary embeds it for `init`.

## License

[MIT](LICENSE). Bundled third-party schemas, skills and fonts retain their own licenses.
