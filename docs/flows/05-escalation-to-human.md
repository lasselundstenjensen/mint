# 05. Escalation to human review

The most involved trajectory. The reviewer agent must not decide alone, so
it escalates to a human expert owner. Agent approvals never clear an
escalation (R-REV-10).

## Triggers (R-REV-08)

```mermaid
flowchart LR
    R["Reviewer agent reviews revision N"] --> T1["a. touches a configured critical area"]
    R --> T2["b. finding of critical severity"]
    R --> T3["c. confidence below threshold"]
    R --> T4["d. needs judgement, expertise or taste"]
    T1 --> E["Verdict: escalate"]
    T2 --> E
    T3 --> E
    T4 --> E
```

Which triggers and critical areas are on by default is still open
(see [`../spec/TODO.md`](../spec/TODO.md)).

## Flow

```mermaid
flowchart TD
    A["PR open, revision N"] --> B["Reviewer agent reviews"]
    B --> C{"Any escalation trigger?"}
    C -- no --> Z["Normal path: see 00-happy-path"]
    C -- yes --> D["Escalation record: trigger, rule or path, question, agent assessment, owner"]
    D --> E["mint requests review from expert owner (policy file)"]
    E --> F["PR blocked: cannot reach approved"]
    F --> G["Human expert reads the question and the agent's lean"]
    G --> H{"Expert decision on revision N"}
    H -- approve --> I["Escalation resolved by human approval of revision N"]
    I --> J{"Rest of policy satisfied?"}
    J -- yes --> K["Approved; merge queue as in 00-happy-path"]
    J -- no --> W["Wait for remaining approvals or checks"]
    W --> J
    H -- "request changes" --> L["Changes requested; fixer agent or author"]
    L --> M["Revision N+1, approvals reset"]
    M --> N["Reviewer agent re-reviews revision N+1"]
    N --> O{"Escalation still needed?"}
    O -- yes --> E
    O -- no --> P["Expert approves revision N+1 (escalation stays open until a human clears it)"]
    P --> J
    H -- "ask a different expert" --> Q["Re-escalate to another owner"]
    Q --> E
    H -- reject --> R["PR closed"]
```

## Who does what

```mermaid
sequenceDiagram
    autonumber
    actor Author
    participant mint
    participant RA as Reviewer agent
    actor Expert as Human expert owner
    participant FA as Fixer agent
    Author->>mint: pr open
    mint->>RA: review request, revision 1
    RA->>mint: escalate (trigger, question, assessment)
    mint->>Expert: review request with escalation question
    Note over mint: PR blocked until a human from the owner group approves the current revision
    Expert->>mint: request changes
    mint->>FA: open comments
    FA->>mint: revision 2 (approvals reset)
    mint->>RA: review request, revision 2
    RA->>mint: approve (advisory)
    mint->>Expert: review request, revision 2
    Expert->>mint: approve revision 2, escalation resolved
    mint->>mint: policy satisfied, merge queue, landing record
```

## Notes

- Humans can also escalate, for example to ask a specific expert (R-REV-12).
- In GitHub mode the escalation is a review request to the owner user or
  team plus a `mint:escalated` label (R-REV-12).
- **(guess)** Once a PR is escalated, the escalation stays open across new
  revisions until a human from the owner group approves the latest one,
  even if the agent no longer sees a trigger. This keeps the human in
  control of a decision they were asked to make.
