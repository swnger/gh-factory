# Repository policy

Use the capability table to check the event, actor and filters. Never manufacture
a PR, failure or schedule event. The following rules constrain the available routes.

| Request | Action |
|---|---|
| New work | Create one open issue. State whether planning is authorized. Opening the issue requests triage. Do not also add a routing label. |
| Existing issue needs investigation | After recording any new input, add `factory:triage` once if no work is pending. |
| Existing issue needs a plan | For an explicit planning request, add `factory:needs-spec` once if no work is pending. |
| Requirements changed during implementation | Record the delta. Ask the owner to pause, clear any stale authorization and resolve the active PR before replanning. |
| Implement or fix a PR | Identify the current plan or findings. Give the maintainer the manual step below. Do not perform it. |
| Status or discussion only | Answer from available evidence. Never start work. |

If a request label is already present, work is active, or the issue is closed,
report that state. Never restart it automatically. If the factory is unavailable,
offer a draft or link instead of claiming dispatch.

## Maintainer decisions

A maintainer with write access posts an approval linking the latest BOUNDED
triage or AWAITING APPROVAL spec, then adds `factory:ready` to the issue.
For revisions the maintainer lists specific findings and the full current SHA
on the PR, then adds `factory:revise`. Clear the request after the run. Each
new revision requires a new decision. Only a human can accept and merge the PR.
