# Browse and evaluate factory runs

Run `gh factory control` to start Mission Control, the local UI. Open the URL it prints to
inspect historical sessions, save immutable inputs and check recorded outputs.

Mission Control and `gh factory capture` read GitHub with your existing
`gh` login. No eval command deploys a factory, changes an issue, runs a
worker or invokes a model judge.

## Browse without capturing first

Open **Overview**. **Factory runs** uses the selected factory directory’s
`.copilot-factory.lock.json` from the working checkout to ask GitHub which
tasks each automation created. The lock must match the chosen repository
and host. For automations without IDs, a unique automation display name in
the loaded definitions can suggest a match. These rows say **Inferred by
name**. GitHub permits duplicate names. Choose **All agent tasks** to see
other visible tasks, or **Saved** to see CLI recordings and frozen evidence.

The list groups numbered automation triggers by issue or PR, joining a pair
only on a reciprocal, unique closing link or a recorded association. A label
or Foreman interaction alone never makes a task part of a factory. Scheduled,
manual and completion-triggered tasks without a known subject appear separately.

The UI shows cached history first. On Overview and run details it checks for
task and label changes every minute. It inspects the ten most recently updated
factory runs and active runs in the background, including session logs. Running
tasks refresh every 15 seconds. Polling pauses in hidden tabs, while selecting
cases and during edits. **Refresh** checks immediately. GitHub rate limits pause
requests for five minutes. If GitHub is unavailable, cached evidence remains readable.

The first page includes up to 100 recent tasks per automation and 100 from the
repository. **Load older tasks** and **Include archived tasks** expand the list.
Open an uninspected row to fetch its sessions. The map and log checks use
inspected sessions only. Saving an eval set pins the exact evidence you selected.

## Inspect an issue with a review and a re-review

Build and install the extension as in the [README](../README.md). Run these
commands from this clone with a recent GitHub CLI and read access to the
repository's agent tasks. For grading, install Node.js 22.15+ and put the
[Vally CLI](https://microsoft.github.io/vally/reference/cli/grade/) on `PATH`
before starting the UI. Browsing needs neither Node nor Vally.

```sh
npm install -g @microsoft/vally-cli@0.23.0
repo=OWNER/REPO
gh factory control -R "$repo"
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
the current checkout, never uncommitted edits. Use `--factory-dir` with a
path relative to the Git root, for example `gh factory control --factory-dir examples/repo-triage`.
Without that flag, Factory looks for `factory.yaml` in `.copilot-factory/`,
the Git root, then `examples/reference-factory/` for older checkouts of this project.
The first `--ref` supplies the map. Repeat `--ref` to choose comparison commits.
Otherwise the UI uses HEAD and recent factory changes.

The map shows stages in definition order, including nested scopes, and
automations that run independently of a blueprint. Select a stage to see its
gates, routes and triggers. Route links show blueprint transitions, explicit
`automation_ids` dependencies and possible PR events when a stage can publish
and another accepts the event from Copilot. Highlighting means the sessions
ran consecutively in a recording. It does not prove a handoff.

The following example uses the review automation in this project's factory:

1. Substitute your repository above. **Overview** shows
   the map and the discovered runs. **Needs attention** links to execution
   signals and to checks that failed in each set's latest recording grade.
   Open a run to see its timeline, trigger, GitHub history and any available
   result comment and session log. The
   session state says whether the worker completed, not whether its grade passed.
   Browser Back returns to the previous view. Copy the address to reopen the
   selected stage, session and tab, saved set, experiment trial or study on this server.
2. Choose **Review** on the blueprint, check both review rows of the issue and
   choose **Create eval set**. You can also choose **Add to eval set** on a
   session in its run. Name the set. Optionally link it to a study created
   under **Evals**.
3. Enter checks for each session. For example, if you independently verified a
   defect and its fix, require `Review: CHANGES REQUESTED` on the first review
   and `Review: NO BLOCKERS` on the second. Include the full `Head SHA:` line
   when checking the commit, since a later review may mention earlier commits.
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

## Flag an eval candidate on GitHub

Add the `eval: candidate` label to an issue or PR. Wait for the next refresh
or choose **Refresh**. To archive labeled items from the CLI, run:

```sh
gh factory capture --candidates -R OWNER/REPO
```

Sync reads open and closed issues and PRs, including merged PRs. It pairs an
issue and PR when GitHub reports a unique closing link in both directions in
the same repository. A pair counts once, even if both carry the label.
For ambiguous links, capture the pair yourself with `--issue` and `--pr`.
Sync keeps recorded pairs, explicitly included tasks and existing logs.
CLI archives include new session logs only with `--logs`.

Under **Runs**, choose **Eval candidates** to filter the list. Candidates
without matching sessions in the loaded history appear separately with links
to GitHub. A label doesn't affect **Needs attention**, create a case or assign
a grade. Removing it clears the live nomination on refresh. Saved recordings
and frozen cases keep their original evidence.

To use a different label, commit this top-level setting in `factory.yaml`
and restart Mission Control:

```yaml
x-mission-control:
  candidate_label: "save for review"
```

The first `--ref` (HEAD by default) supplies the label name. Matching ignores
case but keeps internal spaces. For CLI sync, pass the same `--factory-dir` and
first `--ref` as `control`. Manual capture still reads only the labels on the
issue or PR you specify. Neither operation creates labels.

## What the recording proves

`capture` matches numbered automation task titles to `--issue`, `--pr` or both.
Use `--task ID` for a manual, scheduled or completion-triggered task. Repeat it
to group tasks, or combine it with a number, for example
`gh factory capture --issue 17 --task FOLLOW_UP_ID`. You supply the association.
Factory never groups unnumbered tasks by timing alone.

The **Result** tab links a comment when exactly one nonblank, unedited Copilot
comment on the triggering issue or PR falls inside the session and matches
only that session. No heading is required. Look under **History → Comments**
for the full captured conversation. Previously saved recordings keep their
original links. A completed session without a linked comment still counts as
complete. For example, repo-triage's PR Follow-up writes only a task summary.

Live tasks map to the blueprint by automation slug. For recordings without
a slug, the map matches automation display names in the first reference. For
names missing there, the other loaded revisions must agree on a stage that
still exists. For example, `Factory / Revision` counts toward **Remediate**
when an older reference supplies that mapping. The UI shows the original
name and mapping commit. These attempts never highlight a route in the
reference blueprint, including Autofix. Removed stages such as separate
verification, conflicting fallback mappings and unknown workers stay outside
the map. The current PR description and events may include later changes.
A reference commit does not establish the deployed automation revision.

## What needs attention

Mission Control checks the latest session of each automation in a run.
Earlier attempts stay on the timeline. Open a flag to inspect its evidence:

- GitHub reported a failed, stopped, cancelled or timed-out session.
- GitHub says the session is waiting for input.
- A captured log shows a nonzero shell exit or a tool result with `isError: true`.
  A successful retry of the same shell command clears that signal. Some commands
  use nonzero exits for expected results. Without a session log this check is unavailable.
- A completed session has no recorded follow-up for an enabled completion trigger
  or an unconditional, ungated route to another automated stage. Work may have
  happened inline or outside the capture. Live discovery skips the completion
  trigger check because GitHub doesn't identify the parent task in its listing.
- A completed task resumed in another session. This doesn't identify who
  requested it. Agents can use personal accounts, so comment authors and text
  don't establish human intervention.

These signals point to sessions worth inspecting. They don't grade the work.
**Sessions complete** means the latest sessions finished without these signals.
No factory settings, result comments or verdicts are required. Eval checks live
in saved sets and apply only to recorded or imported outputs.

## Keep recordings private

Mission Control caches inspected logs automatically. **Clear local cache**
removes this factory’s cached activity and logs and pauses refresh in that tab.
It preserves CLI recordings, frozen cases and experiments. Choose **Refresh**
or reopen the UI to resume. Logs, prompts, comments, grades and imported traces can
contain private information. The CLI creates `history.sqlite` under
`$XDG_DATA_HOME/gh-factory/evals/owner/repo` for GitHub.com or
`$XDG_DATA_HOME/gh-factory/evals/octocorp.ghe.com/owner/repo` for that tenant.
`XDG_DATA_HOME` defaults to `~/.local/share`. To choose a private directory,
pass `--data-dir` on every command. Even in a shared database, each host has
its own recordings, sets, studies and experiments.
Keep it outside Git. The browser runs on IPv4 loopback only; do not forward
its port. The local app loads the selected repository's whole history into
memory. Use a trusted machine and close the UI before copying the directory.

Repeat `capture` with the same issue, standalone PR or first standalone task ID
to refresh the current view, then reload the browser. Include the associated
tasks, PR and log flags again if needed. Frozen snapshots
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
and opens the default comparison. The bare server address opens Overview.

**Revisions → Rules** reads stage outputs, routes, gates, triggers
and changed definitions side by side. **Performance** requires separately
recorded outputs with known revisions. Historical grades alone don't qualify.
There is no live replay executor. Select a frozen set in **Performance** to copy
the JSON templates for missing imports, with case hashes and commits already filled in.
To import an offline recorder's output, use
one JSON file per side, replacing the placeholders with values from `gh factory evals --json`
and your recorder. Each template includes `FactoryDir` so imports at the same
commit stay separate by factory. If you supply `--factory-dir` to `evals grade`,
it must agree with the template. Older imports without a directory appear only
when using default discovery. This example shows one case and one repeat.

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
