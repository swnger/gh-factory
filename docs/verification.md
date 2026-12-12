# Reference factory verification

## Offline checks on 12 December 2026

The Linux checks passed for the reference factory and the worker-only
example. The tests used temporary directories for initialization and
generation. They used a fake GitHub client and a test lockfile for
planning, application and import. The CI workflow runs the built CLI on
Linux and Windows. See the [branch runs](https://github.com/swnger/gh-factory/actions/workflows/ci.yml?query=branch%3Acodex%2Freference-factory)
for the result for each commit.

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

## Pilot checks

Run a pilot only with separate deployment approval in an isolated repository.
Record the links to the issue, runs, PR and reports for each test.

| Test | Status | Required evidence |
|---|---|---|
| Teams | Untested | Test explicit and automatic skill selection separately. Confirm one issue and one triage run. Repeat the request and check for duplicates. Ask for status and confirm no writes. |
| Slack | Untested | Test explicit and automatic skill selection separately. Confirm one issue and one triage run. Repeat the request and check for duplicates. Ask for status and confirm no writes. |
| Approval | Untested | Check actor identity, label filters and model access. Reject stale decisions and manual requests for publication. |
| Draft and revision | Partial | Confirm both reports on PR creation. Confirm one push for an authorized revision. |
| Failure | Untested | Check the observer summary for the last confirmed write. Confirm no automatic retry. |
