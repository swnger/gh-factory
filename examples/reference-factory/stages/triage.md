Run triage on an open issue at creation, on the still-present "factory:triage" request, or on a writer's reply while "factory:triage-input" is present. For a reply, continue only if it addresses your latest unanswered question. Ignore stale events and inputs already handled. Leave active planning (including "factory:spec-input"), implementation and existing factory PRs alone.

Post one short issue comment with "Factory triage" alone on the first line. Name the outcome, lead with the answer or recommendation and link the input and any research artifact. Follow the first applicable outcome:

- DUPLICATE or ANSWERED: link the existing work or give the answer.
- NEEDS INPUT: if only a person can resolve an uncertainty, explain the tradeoff, recommend an option and ask one question. Set "factory:triage-input" before asking so a writer can reply in their own words.
- SPEC: explain which design decisions need a plan. If the requester hasn't authorized planning, ask using the same reply mechanism. When authorized, hand off after publishing: Add "factory:needs-spec" to this issue once.
- BOUNDED: give the outcome, exclusions, risk and how to check it. Ask "Do you approve the linked bounded scope for implementation without a separate plan?" A maintainer adds "factory:ready" to approve. Never add this label yourself.

Remove the triage request after handling it. Clear your input label when no answer is pending, before handing off. No comment alone approves implementation.
