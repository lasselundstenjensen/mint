# 03. Merge queue failures

The PR is approved, but landing does not go through cleanly. mint never
resolves a problem silently; the target branch is untouched on any failure
(R-MRG-06, R-MRG-07, R-MRG-08).

```mermaid
flowchart TD
    A["PR approved, revision N"] --> B["Enters serial merge queue"]
    B --> C["Wait for PRs ahead to land"]
    C --> D["Rebase revision N onto current target tip"]
    D --> E{"Rebase conflict?"}
    E -- yes --> F["Abort landing, target untouched"]
    F --> G["PR returned with conflict details"]
    G --> H{"Author"}
    H -- agent --> I["Fixer agent resolves conflict"]
    H -- human --> J["Human author resolves conflict"]
    I --> K["Revision N+1, approvals reset, back to review"]
    J --> K
    E -- no --> M{"Patch-equivalent to revision N?"}
    M -- no --> N["Refuse landing; rebased result becomes revision N+1 and needs re-approval"]
    N --> K
    M -- yes --> O["Re-run required checks on rebased result"]
    O --> P{"Checks pass?"}
    P -- no --> Q["Remove from queue, PR back to open with failing check recorded"]
    Q --> R["Author or fixer agent pushes fix as revision N+1"]
    R --> K
    P -- yes --> S["Trailers, fast-forward target, landing record"]
    S --> T["PR merged; next PR in queue starts"]
    I -. "cannot keep both intents" .-> X["Escalate: see 05-escalation-to-human"]
```

## Notes

- Only one PR lands at a time per target branch; each rebases onto the tip
  left by the previous one (R-MRG-07).
- A conflict resolution is a real change, so it is reviewed again (R-MRG-08).
- Whether checks re-run on every rebased result or only when the target
  moved is still open (requirements Q9).
