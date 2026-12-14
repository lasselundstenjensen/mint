# PR lifecycle flows

Diagrams of how a pull request moves through mint, from the main happy path
to the most involved trajectory, with escalation to a human expert. They
describe the behaviour in [`../spec/requirements.md`](../spec/requirements.md)
and cite requirement IDs where it matters.

| File | Scenario | Complexity |
|------|----------|------------|
| [00-happy-path.md](00-happy-path.md) | Main happy path under the default policy | baseline |
| [01-all-agent.md](01-all-agent.md) | Agents author, review and land with no human step | simplest |
| [02-changes-requested.md](02-changes-requested.md) | Review asks for changes; the fixer agent loops | moderate |
| [03-merge-queue-failures.md](03-merge-queue-failures.md) | Conflict, patch mismatch or failing checks at landing | moderate |
| [04-architecture-change.md](04-architecture-change.md) | Change needs an ADR; orchestrator proposes, two architects approve | complex |
| [05-escalation-to-human.md](05-escalation-to-human.md) | Agent review escalates to a human expert | complex |
| [06-closed-without-landing.md](06-closed-without-landing.md) | PR is closed instead of landed | simple |

The flows are the same in local and GitHub mode; only where records are
stored differs (see [00-happy-path.md](00-happy-path.md#local-and-github-mode)).

## PR states

All scenarios move through these states (R-PR-03). A new revision always
resets approvals (R-REV-03).

```mermaid
stateDiagram-v2
    [*] --> draft: open as draft
    [*] --> open: open
    draft --> open: ready for review
    open --> approved: policy satisfied
    open --> changes_requested: request-changes
    changes_requested --> open: new revision pushed
    approved --> open: new revision pushed
    approved --> merged: landed by merge queue
    open --> closed: closed
    draft --> closed: closed
    changes_requested --> closed: closed
    approved --> closed: closed
    closed --> open: reopened
    merged --> [*]
    closed --> [*]
```

`escalated` is not a separate state: an escalation is an open review request
on the PR that blocks `approved` until a human resolves it (R-REV-10).

## Actors

| Actor | Role |
|-------|------|
| Author | Human or **author agent**; opens the PR from an issue or task. |
| Reviewer agent | Reviews each revision; approves, requests changes or escalates. |
| Fixer agent | Answers review comments and resolves rebase conflicts. |
| Orchestration agent | Top-ranked agent; the only one that proposes ADRs or their retirement. |
| Architect agents (2+) | Two must independently approve an ADR or its retirement. |
| Human reviewer | Approves under the default policy; resolves escalations as an expert owner. |
| mint | Enforces policy, runs the merge queue, is the committer at landing and accountable for every landing (R-MRG-10). |
