# 04. Architecture change with an ADR

The change adds, removes or restructures the software architecture, so the
PR must carry an architecture decision record (R-ADR-01). No single agent
decides: only the orchestration agent proposes the ADR, and two architect
agents must both approve it (R-ADR-09, R-ADR-10). The same process runs in
mint and in every project it manages, each with its own separate ADRs.

## Proposing and approving an ADR

```mermaid
flowchart TD
    A["Task that changes the architecture"] --> B["Author agent implements; asks orchestration agent for an ADR"]
    B --> C["Orchestration agent adds ADR to the PR in docs/adr/, Status: Proposed"]
    C --> D["PR links the ADR; ADR names the PR"]
    D --> E["Reviewer agent reviews code and checks ADR is present and in Nygard format"]
    E --> F["Architect agent 1 reviews ADR independently"]
    E --> G["Architect agent 2 reviews ADR independently"]
    F --> H{"Both architects approve the current revision?"}
    G --> H
    H -- "both approve" --> I["ADR approved; rest of policy as in 00-happy-path"]
    H -- "both reject" --> J["Changes requested; orchestration agent revises ADR, new revision"]
    J --> E
    H -- "they disagree" --> K["Escalate to human expert owner: see 05-escalation-to-human"]
    K --> L{"Human decision"}
    L -- approve --> I
    L -- "request changes" --> J
    L -- reject --> M["PR closed; ADR never accepted"]
    I --> N["Merge queue assigns final ADR number"]
    N --> O["Landing: ADR Status becomes Accepted, PR merged"]
```

## Retiring an ADR

```mermaid
flowchart TD
    A["Accepted ADR is obsolete or replaced"] --> B["Orchestration agent proposes retirement in a PR"]
    B --> C{"Replaced by a new decision?"}
    C -- yes --> D["New ADR in the same PR; old Status: superseded by ADR-NNNN"]
    C -- no --> E["Old Status: deprecated"]
    D --> F["Two architect agents review independently"]
    E --> F
    F --> G{"Both approve?"}
    G -- yes --> H["Lands; only the old ADR's Status line changed"]
    G -- "disagree" --> I["Escalate to human expert owner"]
    G -- "both reject" --> J["Retirement withdrawn or revised"]
```

## Notes

- Any other agent that proposes an ADR or a retirement is rejected by mint
  (R-ADR-09).
- One architect approving twice, or one architect plus other agents, is not
  enough (R-ADR-10).
- mint's own ADRs stay in mint's `docs/adr/`; a managed project's ADRs stay
  in that project (R-ADR-13). mint's ADRs never apply to a managed project,
  and agents working on one consult only its own ADRs (R-ADR-14).
- After landing, only an ADR's Status line may change (R-ADR-04).
- Two agreeing architects need no human, unless the ADR touches a
  configured critical area (R-ADR-16). Until the architect agents exist, a
  human maintainer proposes and approves mint's own ADRs (R-ADR-15).
