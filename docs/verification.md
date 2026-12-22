# Reference factory verification

## Review after an automatic fix

GitHub started Review after three of five Autofix pushes in the private
sandbox. Copilot triggers were enabled each time. We do not know why the
other two pushes started no run.

| Draft PR | Date | Autofix pushes | Reviews started by GitHub |
|---|---|---|---|
| #20 | 13 December 2026 | 1 | 1 |
| #23 | 19 December 2026 | 1 | 1 |
| #25 | 20 December 2026 | 2 | 0 |
| #28 | 20 December 2026, after #25 | 1 | 1 |

On #20, #23 and #28, the Review run started about five seconds after the push
and reported on the new commit. On #25, Review started only after the next
test push. Check that a review covers the newest commit before you merge.

## Approval and manual Review on 21 December 2026

On draft PR #30, Review had stopped because the approved proposal still said
"AWAITING APPROVAL". We ran one temporary Review automation manually on the
same commit three times, with `mai-code-2-flash` at low effort. The context
gave the PR URL and the full head SHA. Every manual run started.

| Approval rule in the prompt | Result |
|---|---|
| Original wording | INCOMPLETE. The original failure happened again. |
| Says that the old status text is not a conflict | INCOMPLETE. |
| Says that the implementation handoff is the approval record | NO BLOCKERS and PASS. The full diff and tests were checked. |

The factory uses the last wording. We ran it once. We did not test a missing
handoff or withdrawn approval. We removed the temporary automation.

## Private sandbox checks on 20 December 2026

On issue #24 and draft PR #25, `gpt-6.2-sol` at low effort used 153.0 AI
credits across 14 sessions including retries and controls. Spec twice stopped
because `issue_artifact_read` returned the body without GitHub's version
history. After the prompt change, the approval comment included an exact
copy of the plan. We compared it with GitHub REST version 1 and simulated
the approval gate. Implementation and Review both checked the snapshot.

The initial review passed. We introduced three separate regressions on
the draft branch. Review first asked whether to preserve the failing draft.
We clarified the test intent and that the review's own `copilot` check does
not establish another writer. Copilot then requested and fixed an endpoint
error and a nested interval error, reserving one numbered label before each
push and clearing only `factory:autofix`. A third defect produced a handoff
and `factory:needs-human`, with no third Autofix run. We reverted the third
defect and cleared the escalation label. Review passed without spending
another round. Both numbered labels stayed on the PR.

**Neither automatic push started Review** before the next test push, even
with Copilot triggers enabled. Each subsequent test push started Review.
This verifies the per-PR limit across separate events, not an unattended
loop. We removed all seven temporary automations.

## Private sandbox checks on 19 December 2026

On issue #21, a temporary planning automation with isolated labels and no
code publication tools ran twice on `gpt-6.2-sol`. The first run created a
plan artifact, asked which audience the README should serve and set the
waiting label. A writer replied in ordinary prose. The second session
updated the same artifact to version 2, linked the reply and the new version,
removed the waiting label and asked for approval. No implementation started.
The first prompt relied on a status heading that Copilot omitted in the
comment. The reference now asks for the status explicitly and checks the
approval question and version rather than depending on that heading.

The sandbox accepted all seven definitions with temporary names and
`enabled: false`. After apply, plan reported no changes. Removing the local
map produced a local-only plan; apply restored the file byte for byte.
We removed the temporary automations and labels and closed the test issue.
The nine existing automations remained disabled. The group catalog still
returned HTTP 404 with an empty body on API version `2026-03-10`.

This pilot did not test publication, PR artifact writes, automatic revisions,
or whether a cloud session reads a newly committed `AGENTS.md`.

## Offline checks on 13 December 2026

The Linux build, tests, race detector and `go vet` passed. The built CLI
validated the reference factory, the worker-only example and a new checkout.
The fresh installation had seven enabled automations, four setup labels,
one PR label trigger and no retired verifier.
Its prompts and Foreman matched the checked-in versions byte for byte.
Manual-only revision also validated with Copilot label triggers excluded
and the reviewer handoff removed.

The compiler tests reject an automatic writer without its own matching
review handoff, conflicting label permissions and excessive tools or scope.
With a fake GitHub client, apply updated the existing revision ID to accept
`factory:autofix` from both sources, disabled the locked verifier in place,
updated observer subscriptions and produced an empty follow-up plan.

Prompt tests check human request precedence, mixed verdicts, stale requests
and the two-push limit. They do not execute Copilot or prove event delivery,
author permissions, reviewer identity or behavior under concurrent
runs. Those require the [isolated pilot](#pilot-checks).

## Offline checks on 12 December 2026

The Linux checks passed for the reference factory and the worker-only
example. The tests used temporary directories for initialization and
generation. They used a fake GitHub client and a test lockfile for
planning, application and import.

## Live checks on 12 December 2026

The built extension ran `gh factory validate --live .copilot-factory`
against `swnger/gh-factory`. OFS validity and target support passed.
**Live availability failed.** Repeated checks gave the same result.

| Read operation | Result |
|---|---|
| Cloud agent configuration | The repository setting enables automations and requires writer access for event actors. |
| Effective automation configuration | GitHub returned `automations_enabled=false` and `can_manage_automations=false`. |
| Trigger catalog | GitHub returned HTTP 404. |
| Tool catalog | GitHub returned HTTP 404. |

Repository administrator access did not give access to these catalogs.
The response gives no specific cause for the restriction. Check rollout,
visibility restrictions and administrator policy before another live test.
No live settings changed in the public repository.

The [REST schema](https://github.com/github/rest-api-description/blob/main/descriptions/api.github.com/api.github.com.2026-03-10.json)
includes all seven compiled events. The [GitHub tool reference](https://github.com/github/lever/blob/a0acf31d730d90248c30237225442bdd991f17b2/skills/automate-it/reference.md)
lists all nine tool IDs. These checks cover the names only.

| Item | Names |
|---|---|
| Events | `issue_opened`, `issue_labeled`, `pull_request_opened`, `pull_request_synchronize`, `pull_request_labeled`, `automation_failed`, `interval` |
| Read tools | `github/issue_read`, `github/pull_request_read`, `github/search_issues`, `github/search_pull_requests`, `github/get_file_contents` |
| Write tools | `github/add_issue_comment`, `github/update_issue_labels`, `report_progress`, `create_pull_request` |

## Private sandbox checks on 12 December 2026

These runs predate the combined reviewer and automatic revision route.

Live validation passed for the private sandbox. The tests used
`mai-code-2-flash` with low reasoning effort. The draft PR contained
one change to `README.md`. Each trigger test used an empty commit on
the PR branch.

| Filter for `pull_request_synchronize` | Result |
|---|---|
| `is:open author:app/copilot-swe-agent` | No run started. |
| `is:open author:@copilot head:copilot/task-` | No run started. |
| `is:open author:@copilot` | Review and verification started for the same head SHA. |

To repeat the diff check, compare the last commit with its parent.
The file list must be empty. Then compare the PR head with the merge
base. The file list must contain only `README.md`. Check the commands
and their output in the verification log. Compare both reports with
the current PR head SHA.

This test covers a push to an open draft. Test PR creation by Copilot
and a revision label event separately.

## Revision authority comes from the PR

On private sandbox issue #18, an older implementation worker stopped because
it could not tell who added `factory:ready`. The current issue trigger requires
write access and excludes Copilot events, so that worker no longer needs to
identify the labeler. That issue run tells us nothing about which metadata
the current `pull_request_labeled` session receives.

The shared `factory:autofix` trigger still requires write access and allows
Copilot events. The worker does not need the labeler's identity. It checks
the author of the request or report instead. An unverified comment cannot
override the limit or add work to an otherwise eligible factory report.

## Pilot checks

Run a pilot only with separate deployment approval in an isolated repository.
Record the links to the issue, runs, PR and reports for each test.

| Test | Status | Required evidence |
|---|---|---|
| Teams | Untested | Test explicit and automatic skill selection separately. Confirm one issue and one triage run. Repeat the request and check for duplicates. Ask for status and confirm no writes. |
| Slack | Untested | Test explicit and automatic skill selection separately. Confirm one issue and one triage run. Repeat the request and check for duplicates. Ask for status and confirm no writes. |
| Approval | Untested | Check actor identity, label filters and model access. Reject stale decisions and manual requests for publication. |
| Draft review | Partial | A clean draft received both verdicts and no request. Check an incomplete report separately. |
| Label delivery | Untested | Use a read-only listener first. Compare human and Copilot label events on the same PR. Check report authorship and human request author permissions independently of the labeler. |
| Automatic revision | Partial | Fixes and label changes worked. A fresh review started after [three of five automatic pushes](#review-after-an-automatic-fix). Check stale and duplicate events, a repeated defect and a missing marker. |
| Round limit | Passed on PR #25 | After both rounds, a blocker led to `factory:needs-human` and no third request. A clean review did not escalate. State labels started no sessions. |
| Manual recovery | Untested | With a qualifying report and a fresh verified human request, confirm only the requested change lands. Repeat after both rounds and confirm the markers stay unchanged. A stale request, unverified comment or label alone must not override the limit. |
| Media in artifacts | Partial | On 22 December 2026, one `mai-code-2-flash` run at low effort uploaded a PNG and an MP4 and saved both in artifacts on issue #31 and draft PR #32. It used 0.34 AI credits. The hosted files matched the originals, and GitHub's Markdown API rendered the image and a video player. Check the display on both artifact pages. |
| Failure | Untested | Check the observer summary for the last confirmed write. Confirm no automatic retry. |
