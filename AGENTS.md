# Working on gh-factory

**Standardize how agents collaborate. Give them freedom in how they think.**

- Keep workflow policy in the starter and the compiler generic. Enforce permissions and human approvals in code or GitHub settings where possible.
- Before adding a stage, label or instruction, ask whether a more capable agent would still need it.
- Give each worker a goal, the context it lacks and the evidence the next person or agent needs.
- Test CLI behavior with fixtures. Use evals for workflow decisions, handoffs and outcomes. Keep starter policy and prompt wording out of tests.
- Write short, active sentences. Use the same term for the same thing.
