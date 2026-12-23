# Compare automations in Mission Control

Did a new review prompt catch a defect the old one missed? Compare the
definitions in Git, then grade both sets of recorded outputs against the
same cases. **Mission Control doesn't replay runs or call a model.**

[Compare revisions](#compare-two-recorded-revisions) · [Grade a run](#grade-recorded-outputs) ·
[Investigate a run](#browse-runs) · [Local storage](#keep-recordings-private)

## Start Mission Control

The [extension](../README.md#try-it-offline) uses your `gh` login to read
agent tasks. It doesn't deploy a factory or edit issues. For grading only,
install Node.js 22.15+ and [Vally](https://microsoft.github.io/vally/reference/cli/grade/)
with `npm install -g @microsoft/vally-cli@0.23.0` before startup.

From your factory checkout, substitute your repository for `OWNER/REPO`:

```sh
repo=OWNER/REPO
gh factory control -R "$repo"
```

Open the printed URL. The server [caches private logs](#keep-recordings-private)
locally. Don't forward its port. Stop it with Ctrl+C.

## Compare two recorded revisions

Open **Revisions**. By default you get HEAD and recent factory changes.
To compare HEAD with its parent, add `--ref HEAD --ref HEAD~1` at startup.
The first ref supplies the map. Uncommitted edits never appear.

**Rules** compares triggers, gates, routes, stage outputs and files from
two local commits. **Performance** compares the results for each case.
It requires a frozen eval set and separately recorded outputs for both commits.

1. [Save a set](#grade-recorded-outputs) with checks for each case. Use the
   same set on both sides. A new set with identical cases has its own results.
2. In **Performance**, select the set and copy the JSON templates. They
   include the commits and case hashes. [Import your recorder's outputs](#import-recorded-outputs)
   for each side. Historical grades alone don't qualify.
3. Reload and open **Compare revisions** from the set or an experiment.
   Pick both commits and, if necessary, the experiments. Open a row to read
   both answers before interpreting the change in pass rate.

**Missing delta?** Mission Control pairs trials by case hash and repeat
number, starting at 1. It withholds differences for mismatched settings,
different Vally versions, missing grades or incomplete coverage.

Bookmark the comparison URL on the same local server to keep the tab,
revisions, rule or file, set, experiments and open case. A missing revision
or set triggers a notice and the default comparison. The root URL opens Overview.

## Grade recorded outputs

Suppose a parser drops the last row of a file without a final newline.
You reproduced the bug and verified the fix independently. To check what
Review reported about each commit:

1. Open the run on **Overview**. Inspect the trigger, timeline, GitHub
   history, result comments and available logs. Go back to the map.
2. Select **Review**, check both sessions for the issue and choose **Create
   eval set**. From a session you can also choose **Add to eval set**.
3. Name the set. Enter one case-sensitive substring per line. A leading `!`
   requires absence. Include the reviewed commit URL and a phrase you
   expect for each case. For example:

   | Case | Example substring |
   | --- | --- |
   | Before the fix | `expected 3 rows, got 2` |
   | After the fix | `read all 3 rows` |

4. Choose **Save set**, then **Grade 2 cases**. Inspect each trial's output,
   evidence, grading inputs and Vally trajectory. **Open session** returns
   to the pinned evidence. **Edit in a copy** lets you change the checks.

Each grade creates an experiment. Under **Evals**, create a study to link
sets and experiments that ask different questions about the same recording.

**Grade the whole run as one case** combines result comments in session-start
order instead of grading individual sessions. Matching both phrases proves
only that they appear. A different description of the same result can miss
the check. Read the evidence before judging the review or handoff.

**Missing comment?** Use **Select for import** on the session or **Select
the whole run for import**. Save the set and open **Compare revisions**.
Imports contribute to comparisons and experiments without altering the recording.

### What a grade measures

Vally applies static `output-contains` checks to a minimal ATIF document
with the case hash and text. Its usage and tool counters describe that
document, not the worker. Missing outputs, blank checks and execution
errors stay ungraded. Sessions show the latest pass or fail for the result
comment. A session grade takes precedence over a whole-run grade.

## Import recorded outputs

Save one template per side as `base.json` and `target.json`. Fill in the
values from `gh factory evals -R "$repo" --json` and your recorder. For
one case and one repeat:

```json
{
  "Name": "Base verdicts",
  "Set": "SET-ID",
  "Revision": "BASE-COMMIT",
  "FactoryDir": ".github/factory",
  "Model": "MODEL-AND-SETTINGS-DIGEST",
  "Harness": "HARNESS-DIGEST",
  "Events": "SIMULATED-EVENTS-DIGEST",
  "Repeats": 1,
  "Outputs": [
    {"Case": "CASE-HASH", "Repeat": 1, "Report": "ACTUAL OUTPUT"}
  ]
}
```

- The recorder must attest to identical model settings, harness and event
  stream. You can't infer those from the answer text.
- `FactoryDir` distinguishes factories at the same commit. Any folder passed
  to `evals grade --outputs` must match it. Older imports without a folder
  appear only with default discovery.
- For each trial, report `Tokens` across workers and wall-clock `ElapsedMS`
  if known. Count overlapping time once. Missing metrics stay unknown.
  Use `Trace` for JSON evidence or `Error` instead of `Report` for a failed trial.

```sh
gh factory evals grade -R "$repo" --outputs base.json
gh factory evals grade -R "$repo" --outputs target.json
```

The CLI resolves local commits and grades the text with the frozen checks.
It never accepts a supplied pass/fail verdict.

## Browse runs

On **Overview**, choose the evidence you need:

| View | Source |
| --- | --- |
| Factory runs | Tasks for automation IDs in the checkout's `.copilot-factory.lock.json`. The host and repository must match. |
| All agent tasks | Tasks visible to your login in this repository. |
| Saved | Frozen evidence and older recordings. |

**Inferred by name** means there's no saved ID and one loaded definition
matches the display name. GitHub permits duplicates, so verify the match.

`-R` selects history independently of `factory.yaml`. For Enterprise Cloud,
use `repo=octocorp.ghe.com/acme/payments` with `control`, `evals` and
`evals grade`. See [repository selection](operations.md#choose-a-github-host).

To select a map, run `gh factory control examples/repo-triage` or let the
CLI look for `factory.yaml` in `.github/factory/`, `.copilot-factory/`, the
Git root and `examples/starter-factory/`, in order. Older commits may use
`examples/reference-factory/`.

### History and refresh

Mission Control groups numbered triggers by issue or PR. It joins an
issue and PR only for a unique reciprocal closing link or a recorded
association. A label or Foreman interaction alone doesn't establish a factory
run. Scheduled, manual and completion triggers without a subject stay separate.

Overview and run details show cached history first, even offline. They check
tasks and labels every minute and running tasks every 15 seconds. Background
inspection covers active runs and the ten most recently updated factory runs,
including logs. Hidden tabs, case selection and edits pause polling. **Refresh**
checks immediately. Rate limits pause requests for five minutes.

The first page covers up to 100 tasks per automation and 100 for the repo.
Choose **Load older tasks** or **Include archived tasks** for more. Open a
row to fetch its sessions. Only inspected sessions feed map and log checks.

## Flag an eval candidate on GitHub

Add `eval: candidate` to an issue or PR and choose **Refresh**, then
**Runs → Eval candidates**. The filter includes closed issues and merged
PRs. Unique reciprocal pairs count once, even with two labels. Ambiguous
links stay separate unless an older recording pairs them. Candidates without
loaded sessions appear separately with links to GitHub.

The label doesn't create a case, assign a grade or affect **Needs attention**.
Removing it clears the nomination on refresh but preserves saved evidence.
To rename it, commit this top-level setting in `factory.yaml` and restart:

```yaml
x-mission-control:
  candidate_label: "save for review"
```

The first `--ref` supplies the name. Matching ignores case but preserves
internal spaces. Mission Control never creates labels.

## What the recording proves

**A highlighted route means consecutive sessions, not a verified handoff.**
The map follows definition order, including nested stages and independent
automations. Select a stage to see gates, triggers, declared transitions,
`automation_ids` dependencies and possible PR events from Copilot.

- **Result** links a comment only if exactly one nonblank, unedited Copilot
  comment on the triggering issue or PR falls within the session and matches
  that session alone. No heading is required. Older recordings keep their
  links. See **History → Comments** for the conversation. A completed run
  can have only a task summary, as in repo triage's PR Follow-up.
- **Map** uses automation slugs for live tasks. Without a slug it tries the
  display name in the first ref, then requires agreement across other refs
  on a surviving stage. Historical matches show the original name and mapping
  commit but don't highlight routes. Removed stages, conflicts and unknown
  workers stay off the map. A reference commit doesn't prove what ran.
  Current PR descriptions and events may include later changes.

## What needs attention

Only the latest session per automation determines the flags. Earlier
attempts stay on the timeline. Open a flag to see the evidence.

| Signal | Interpretation |
| --- | --- |
| Failed, stopped, cancelled, timed out or waiting for input | GitHub reported the session state. |
| Nonzero shell exit or `isError: true` | Requires a log. Some exits are expected. A successful retry of the same command clears its signal. |
| Missing follow-up | No recorded successor for an enabled completion trigger or unconditional, ungated automated route. Work may have happened inline or outside the recording. Live listings omit parent IDs, so live discovery skips completion checks. |
| Resumed task | A completed task continued in another session. Authors and comment text can't prove who requested it. Agents can use personal accounts. |

**Sessions complete** means the latest sessions finished without these
signals. It requires no factory settings, result comments or passing grades.

## Keep recordings private

Logs, prompts, comments, grades and imported traces may contain private data.
Use a trusted machine. Keep `history.sqlite` outside Git and close the UI
before copying it. The app binds to IPv4 loopback and loads the selected
repository's entire local history into memory.

The database lives under `$XDG_DATA_HOME/gh-factory/evals/` (default base:
`~/.local/share`). GitHub.com uses `owner/repo/`; enterprise tenants use
`octocorp.ghe.com/owner/repo/`. To override the location, pass `--data-dir`
on every command. Hosts keep separate recordings, sets, studies and experiments
even in a shared database.

**Clear local cache** removes cached activity and logs for this factory and
pauses refresh in that tab. Recordings, frozen cases and experiments survive.
Choose **Refresh** or reopen to resume. Stale tabs must reload before writing.

SQLite stores manifests and Vally JSON results without a Vally server.
To inspect or regrade offline (stdout may contain private data):

```sh
gh factory evals -R "$repo" --json
gh factory evals grade -R "$repo" SET-ID
```

See [Develop and test](../README.md#develop-and-test) for offline grading
and Playwright tests with fixture history.
