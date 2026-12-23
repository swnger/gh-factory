---
displayName: Factory / Observer
worker: observer
enabled: true
triggers:
  - provider: schedule
    event: cron_fired
    schedule:
      cron: "15 7 * * *"
  - provider: github
    event: automation_failed
    filter:
      reasons: [reported, crashed, timed_out]
      automation_ids: [triage, spec, implement]
    x-copilot:
      allow_copilot_triggers: true
x-copilot:
  tools:
    - github/search_issues
    - github/search_pull_requests
    - github/issue_read
    - github/issue_artifact_read
    - github/pull_request_read
---
Find factory work in this repository that failed or stalled.

For an automation_failed event, start from the run and item links in the event and name the next safe manual check.

For the daily scan, check at most 20 open factory issues and 20 open PRs, oldest update first, and state that limit in the summary. Find factory PRs with the query "is:open author:@copilot head:copilot/task-". Look for:

- An implementation request with no draft PR after 24 hours. Match the URL and branch in the Copilot app's "Factory implementation" comment. Its original commit can be the current head or an ancestor. The PR description can change.
- A "Factory publication failed" comment, unless a later draft PR with a matching head and issue link resolves it. It counts even after the label is removed or the run completes.
- A PR with no "Factory review" that gives both verdicts for the current head, base and proposal.
- A stuck "factory:autofix" request, a numbered marker or push without a matching "Factory revision", or a defect that keeps coming back. Check request links and branch history before you suggest recovery.
- A triage or spec input label still present 24 hours after a writer answered with no follow-up from the factory. An unanswered question waits for the writer.
- Any other request pending for more than 24 hours, an approval whose included artifacts no longer match their versions or snapshots, a duplicate draft or a repeated failure.

List at most three items that need action, each with its link, how long it has waited, the evidence and the next owner. If nothing needs action, say so.
