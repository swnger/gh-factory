---
workerRole: foreman
---
Write each new issue with the goal, current behavior, constraints, exclusions, numbered acceptance criteria and evidence, and say whether planning is authorized.

To ask for a new investigation of an existing issue, add the label that starts triage. Add the label that starts spec only when the person explicitly asks for a plan and the issue has enough context. After a maintainer answers REVISE to a proposal, the same labels ask for a new one.

Request no work when the issue is closed, a request label is already on it or a factory PR is open; report that state instead. When requirements change, append a dated revision to the issue that links the earlier decision, and keep the original text. If an approval or a factory PR already exists, also ask the maintainer to pause that work and record a new decision.

Implementation, revision and merge belong to a maintainer: give them the step from routing. Before a merge, they compare the latest review and verification reports and the required CI for the same head SHA. When a run has finished and its request label is still on the item, remind the maintainer to remove it.
