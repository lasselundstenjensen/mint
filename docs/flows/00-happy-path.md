# 00. Main happy path

The default policy (R-POL-04): one human approval is required, agent
approvals are advisory, no self-approval. Nothing is critical, nothing
conflicts, and checks pass.

## Flow

```mermaid
flowchart TD
    A["Issue or task"] --> B["Author (human or author agent) creates branch and Conventional Commits"]
    B --> C["mint pr open: PR in open state, revision 1 recorded"]
    C --> D["Required checks run on revision 1"]
    D --> E["Reviewer agent reviews revision 1"]
    E --> F["Agent verdict: approve (advisory)"]
    F --> G["Human reviewer approves revision 1"]
    G --> H{"Policy satisfied for revision 1?"}
    H -- yes --> I["PR state: approved"]
    I --> J["mint land: PR enters merge queue"]
    J --> K["Rebase onto current target tip"]
    K --> L["Patch-equivalence check against revision 1"]
    L --> M["Checks re-run on rebased result"]
    M --> N["Add trailers: Mint-PR, Mint-Revision, Reviewed-by, Mint-Agent"]
    N --> O["Fast-forward target, mint as committer"]
    O --> P["Write landing record, close linked issue"]
    P --> Q["PR state: merged"]
```

## Who does what

```mermaid
sequenceDiagram
    autonumber
    actor Author
    participant mint
    participant RA as Reviewer agent
    actor Human as Human reviewer
    participant Q as Merge queue
    Author->>mint: pr open (branch, description, Closes issue)
    mint->>mint: record PR and revision 1 in refs/mint/pr/id
    mint->>mint: run required checks
    mint->>RA: review request for revision 1
    RA->>mint: review: approve (advisory)
    mint->>Human: review request for revision 1
    Human->>mint: review: approve
    mint->>mint: policy check passes, state approved
    Author->>mint: land
    mint->>Q: enqueue PR
    Q->>Q: rebase, patch-equivalence, checks, trailers
    Q->>mint: fast-forward target, landing record
    mint->>Author: PR merged, issue closed
```

## Key rules

- Approvals bind to the exact revision they name (R-REV-03).
- mint checks policy itself, not GitHub branch protection (R-MRG-01).
- Landing is fast-forward-only rebase with per-commit trailers (R-MRG-02, R-MRG-03).
- The rebased commits must be patch-equivalent to the approved revision (R-MRG-06).
- mint is the committer and writes a landing record (R-MRG-09, R-MRG-10).

## Local and GitHub mode

| Step | Local mode | GitHub mode |
|------|------------|-------------|
| PR, reviews, comments | Commit chain under `refs/mint/pr/<id>` (R-PR-06) | GitHub pull request and reviews via `gh` (R-GH-01) |
| Review request | Recorded on the PR | GitHub review request |
| Landing | Fast-forward of the target branch | Rebased commits pushed to the PR branch, then target fast-forwarded to the same SHAs so GitHub shows the PR as merged (R-MRG-11) |
| Landing record | In the PR's ref | Comment on the PR plus trailers in the commits |
