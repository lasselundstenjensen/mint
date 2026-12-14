# 01. All-agent path

The simplest trajectory: agents do everything and no human is involved.
This only happens when the policy explicitly lets agent approvals count
(R-POL-02) and the change touches no critical area and needs no human
judgement (R-REV-08). Under the default policy this path is not allowed;
a human approval is still required.

```mermaid
flowchart TD
    A["Issue assigned to author agent"] --> B["Author agent: branch, commits, tests"]
    B --> C["Author agent opens PR with description and Closes issue"]
    C --> D["Required checks run"]
    D --> E["Reviewer agent reviews revision 1"]
    E --> F{"Critical area, critical finding, low confidence or judgement call?"}
    F -- no --> G["Reviewer agent: approve"]
    F -- yes --> X["Escalate: see 05-escalation-to-human"]
    G --> H{"Policy: agent approvals count, and reviewer is not the author?"}
    H -- yes --> I["PR state: approved"]
    H -- no --> Y["Waits for human approval: see 00-happy-path"]
    I --> J["Merge queue: rebase, patch-equivalence, checks, trailers"]
    J --> K["Fast-forward target, landing record"]
    K --> L["PR merged, issue closed"]
```

## Guards on this path

- An agent never approves its own PR, lands, or edits policy (R-AGT-08).
  The author agent and the reviewer agent must be different identities.
- mint stays accountable even with no human in the loop: it runs its own
  pre-land checks and records which agent versions were involved (R-MRG-10).
- Every agent action carries name, version, model and config hash (R-AGT-03).
