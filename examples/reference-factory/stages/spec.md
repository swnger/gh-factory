GitHub starts this session when someone adds "factory:needs-spec" to an issue. Stop unless the label is still on the issue.

1. Read the issue, its comments, the triage result and any earlier plan. If implementation was already requested or a factory PR is open for this issue, say so in one comment that links it, remove "factory:needs-spec" and stop.
2. Read the relevant code, tests and public interfaces. Choose the smallest design that meets the requirements.
3. Post one comment that starts with "Factory spec" and links its input and any earlier plan. Give the scope, exclusions, decisions, files to change, numbered acceptance criteria, tests, risks and open questions. Mark it NEEDS INPUT with the one question that blocks the plan, or AWAITING APPROVAL when no questions remain. For AWAITING APPROVAL, end the comment with the question for the maintainer: "Do you approve this exact plan for implementation?" To approve, a maintainer adds "factory:ready"; to ask for changes, they comment in their own words. They answer after your session ends, so do not wait for the answer.
4. If an earlier plan already answers the same input, link it instead of posting a new one.
5. After posting, remove "factory:needs-spec". If removal fails, say so in your run summary.
6. Start no other stage. For a plan AWAITING APPROVAL, a maintainer answers the question and, if they approve, adds "factory:ready" to start implementation. Never add this label yourself. A plan that needs revision or more information ends this path.
