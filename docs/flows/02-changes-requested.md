# 02. Changes requested and the fixer loop

A reviewer, agent or human, requests changes. The fixer agent (or the human
author) answers every comment, pushes a new revision, and review starts
again on that revision.

```mermaid
flowchart TD
    A["PR open, revision N"] --> B["Reviewer reviews revision N"]
    B --> C{"Verdict"}
    C -- approve --> L["Continue at policy check: see 00-happy-path"]
    C -- request-changes --> D["PR state: changes-requested"]
    D --> E{"Who fixes?"}
    E -- "agent-authored PR" --> F["Fixer agent reads open comments"]
    E -- "human-authored PR" --> G["Human author edits"]
    F --> H["For each comment: commit that fixes it, or reply explaining why not"]
    G --> H
    H --> I["Push: revision N+1 recorded, earlier approvals reset"]
    I --> J["Checks run on revision N+1"]
    J --> K["Re-review: interdiff N to N+1 shown"]
    K --> B
    F -. "cannot resolve or needs judgement" .-> X["Escalate: see 05-escalation-to-human"]
```

## Notes

- Comments anchored to old revisions resolve on the new one or are marked
  outdated (R-REV-02).
- The fixer agent touches only code related to the comments and never
  weakens tests to pass (R-AGT-07, R-AGT-09).
- The loop has no fixed limit in the spec. **(guess)** A policy setting
  could cap fixer rounds and escalate after N attempts.
