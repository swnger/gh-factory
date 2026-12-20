# Evaluate recorded factory runs

Run `gh factory control` to start Mission Control, the local UI. Open the URL it prints to
inspect historical sessions, save immutable inputs and check recorded outputs.

Only `gh factory capture` contacts GitHub. It reads with your existing
`gh` login. No eval command deploys a factory, changes an issue, runs a
worker or invokes a model judge.

## Inspect an issue with a review and a re-review

Build and install the extension as in the [README](../README.md). Run these
commands from this clone with a recent GitHub CLI and read access to the
repository's agent tasks. For grading, install Node.js 22.15+ and put the
[Vally CLI](https://microsoft.github.io/vally/reference/cli/grade/) on `PATH`
before starting the UI. Browsing needs neither Node nor Vally.

```sh
npm install -g @microsoft/vally-cli@0.23.0
repo=OWNER/REPO
gh factory capture -R "$repo" --issue 19 --pr 20 --logs
gh factory control -R "$repo" --ref 3f45a28 --ref 35cffd4 --ref 310a35d
```

For Enterprise Cloud, set `repo=octocorp.ghe.com/acme/payments` and use it
on **every** command that reads history: `control`, `capture`, `evals` and
`evals grade`. You can
also use `GH_HOST=octocorp.ghe.com` with `-R acme/payments`. Evals follow
the [CLI repository selection rules](../README.md#choose-a-github-host)
independently of the blueprint's deployment host. The UI includes the host
in copied commands, even for GitHub.com.

Open the loopback URL printed by the CLI. Stop it with Ctrl+C. `-R` identifies
the **history** repository. The **reference** comes from local Git commits in
the current checkout, never uncommitted edits. For each commit, evals reads
`.copilot-factory/` first and falls back to `examples/reference-factory/`
if that directory is absent. The first `--ref` supplies the map.
Without flags the UI uses HEAD and recent factory changes. Fetch the
commits first if you have a shallow clone. A different stage topology gets a
stage list instead of the reference diagram.

1. Substitute your repository, issue and PR numbers above. **Overview** shows
   the blueprint, the captured runs and **Needs attention**, which lists
   unfinished sessions, workers whose last session has no matching result comment, reviews that
   still request changes and failing checks in each set's latest grade. Problems
   a later session resolved stay visible on the run timelines only. Open a run for its
   timeline, trigger, result comment, optional rendered log and GitHub history. The
   session state says whether the worker completed, not whether its grade passed.
   Browser Back returns to the previous view. Copy the address to reopen the
   selected stage, session and tab, saved set, experiment trial or study on this server.
2. Choose **Review** on the blueprint, check both review rows of the issue and
   choose **Create eval set**. You can also choose **Add to eval set** on a
   session in its run. Name the set. Optionally link it to a study created
   under **Evals**.
3. If the initial commit introduced a defect, confirm its head under
   **Start from a verdict at** and choose **Changes requested + autofix**. For
   the corrected head choose **No blockers**. These controls fill editable text
   checks. Confirm the expected outcomes independently. Use the full `Head SHA:`
   line, since a later review comment can mention the previous commit. Remove the
   autofix check when comparing verdicts across different routing policies.
4. Choose **Save set**, then **Grade 2 cases**. Inspect each trial's
   output, check evidence, grading inputs and Vally trajectory. **Open session**
   opens the pinned session. Choose **Edit in a copy** to change
   checks. Studies link existing
   sets and experiments, so one recording can answer several questions.
5. In a run, choose **Grade the whole run as one case** to freeze all captured
   sessions as one case. For
   example, require `Factory revision` and `Review: NO BLOCKERS` on separate
   lines. A full-run grade checks the result comments together in session-start order.
   It cannot verify that one worker consumed another worker's output. A
   selected whole run replaces its single sessions in the selection.
6. A session without a matching result comment can't be graded from the recording.
   Choose **Select for import** on it, or **Select the whole run for import**,
   to freeze it as a case. Its set then leads to **Compare revisions**, where
   you import outputs recorded for each commit.

Each line is a case-sensitive substring. Prefix it with `!` to require absence.
Vally grades a minimal ATIF document containing the case hash and output text with
static `output-contains` graders. Its tool and usage counters describe that
document, not the cloud worker. Missing outputs, blank checks and execution
errors stay ungraded. Each session shows its latest grade once its result
comment passes or fails. A grade of the session alone takes priority over a
full-run grade. Imported outputs appear in experiments and revision
comparisons, but never fill gaps in the original recording.

## What the recording proves

`capture` pages through repository tasks and reads sessions for exact numbered
automation titles. Give the associated PR explicitly, or omit `--pr` for an
issue-only run. The association is your assertion. Unnumbered tasks and
unavailable workspaces are not reconstructed.

The **Result** tab shows the GitHub comment that Copilot posted to give the
stage's result. For example, an implementation comment starts with
`Factory implementation` and identifies the pull request and commit.
Factory links a comment only when exactly one unedited Copilot comment on
the triggering issue or PR matches the expected heading and session time,
and that comment matches only one session. **No matching result comment**
can still mean Copilot posted an explanation of a blocker. Look under
**History → Comments** for the full conversation captured in the recording.

The blueprint matches automation display names in the first reference. For
names missing there, the other loaded revisions must agree on a stage that
still exists. For example, `Factory / Revision` counts toward **Remediate**
when an older reference supplies that mapping. The UI shows the original
name and mapping commit. These attempts never highlight a route in the
reference blueprint, including Autofix. Removed stages such as separate
verification, conflicting fallback mappings and unknown workers stay outside
the map. The current PR description and events may include later changes.
A reference commit does not establish the deployed automation revision.

`--logs` is optional. Logs, prompts, comments, grades and imported traces can
contain private information. The CLI creates `history.sqlite` under
`$XDG_DATA_HOME/gh-factory/evals/owner/repo` for GitHub.com or
`$XDG_DATA_HOME/gh-factory/evals/octocorp.ghe.com/owner/repo` for that tenant.
`XDG_DATA_HOME` defaults to `~/.local/share`. To choose a private directory,
pass `--data-dir` on every command. Even in a shared database, each host has
its own recordings, sets, studies and experiments.
Keep it outside Git. The browser runs on IPv4 loopback only; do not forward
its port. The local app loads the selected repository's whole history into
memory. Use a trusted machine and close the UI before copying the directory.

Repeat `capture` with the same issue to refresh the current view, then reload
the browser. Include the PR and log flags again if needed. Frozen snapshots
survive refreshes. A stale tab must reload before writing. Each grade makes
a new experiment. The SQLite library keeps Factory's manifests and Vally's
JSON results directly, independent of a running Vally server. To regrade
offline or inspect the manifests (stdout may contain private data):

```sh
gh factory evals -R "$repo" --json
gh factory evals grade -R "$repo" SET-ID
```

## Compare two recorded revisions

Copy the browser address to reopen a comparison on the same local server.
Reloading keeps the tab, revisions, rule or file, frozen set, experiments and
open case. If a linked revision or set is unavailable, Factory shows a notice
and opens the default comparison. The bare server address opens Blueprint.

**Compare revisions → Rules** reads stage outputs, routes, gates, triggers
and changed definitions side by side. **Performance** requires separately
recorded outputs with known revisions. Historical grades alone don't qualify.
There is no live replay executor. Select a frozen set in **Performance** and open **How to import** to copy
the JSON templates with its case hashes and the two commits already filled in.
To import an offline recorder's output, use
one JSON file per side, replacing the placeholders with values from `gh factory evals --json`
and your recorder. This example shows one case and one repeat.

```json
{
  "Name": "Base verdicts",
  "Set": "SET-ID",
  "Revision": "BASE-COMMIT",
  "Model": "MODEL-AND-SETTINGS-DIGEST",
  "Harness": "HARNESS-DIGEST",
  "Events": "SIMULATED-EVENTS-DIGEST",
  "Repeats": 1,
  "Outputs": [
    {"Case": "CASE-HASH", "Repeat": 1, "Report": "ACTUAL OUTPUT"}
  ]
}
```

```sh
gh factory evals grade -R "$repo" --outputs base.json
gh factory evals grade -R "$repo" --outputs target.json
```

Use the same frozen set, model settings, harness and event stream. The recorder
must attest to those inputs; Factory cannot infer them from the text. Supply
the total `Tokens` across workers and wall-clock `ElapsedMS` per trial if
known. Count overlapping time only once. Omitted metrics stay unknown.
`Trace` can hold JSON evidence. Supply `Error` instead of `Report` if a trial
failed to execute. Factory resolves local commits and grades the submitted
text with the frozen checks. It never accepts a supplied pass/fail verdict.

Reload and open **Compare revisions** from the frozen set or an experiment to
keep that selection. Choose both commits and, if needed, the experiments. Select a row to see both outputs. The UI pairs
case hashes and one-based repeats. It withholds deltas for unmatched settings,
different Vally versions, missing grades or incomplete coverage. Identical
names or cases in a newly saved set don't reuse results. Inspect individual
gains and regressions before interpreting the pass-rate difference.

Run `go test ./...` and `node --test internal/evals/testdata/*.cjs` to test
locally. The offline grading tests skip locally when `vally` is absent. The
browser tests in `TestBrowser` serve a fixture history and drive the UI with
Playwright. They skip until you run `npm ci && npx playwright install chromium`
in the repository root.
Install Node.js 24 and Vally 0.23.0 (`npm install -g @microsoft/vally-cli@0.23.0`)
to run the grading tests too. The repository has no CI, so run these tests
before you push.
