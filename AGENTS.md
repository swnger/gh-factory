# Working on gh-factory

## Design for the next generation of models

**Standardize how agents collaborate. Give them freedom in how they think.**

- Keep permissions, human approvals and handoff requirements explicit. Enforce them in code or GitHub settings where possible.
- Give workers the goal, relevant context and evidence needed to show success. Leave the approach to the worker.
- Before adding a stage, label or prompt rule, ask whether a more capable model would still need it. If the problem is missing context, give the worker access to that context first.
- Test CLI behavior with fixtures. Use evals for workflow decisions, handoffs and outcomes. Keep starter policy and prompt wording out of test expectations.
- Write for people in short, clear sentences, with one topic per sentence, active voice and consistent terms.
