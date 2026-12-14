# mint domain model

High-level model behind the `mint` CLI and service API, as built today.
Keep this file in step with the code (see CLAUDE.md).

## Entities

```mermaid
classDiagram
    direction LR

    class PR {
        ULID ID
        string Title
        string Description
        string SourceBranch
        string TargetBranch
        bool Draft
        State State
        time Created
        time Updated
    }
    class Revision {
        int Number
        SHA Base
        SHA Head
    }
    class Review {
        int Revision
        SHA Head
        Verdict Verdict
        string Body
    }
    class Actor {
        string Name
        string Email
        ActorKind Kind
    }
    class Record {
        int Schema
        ULID ID
        RecordType Type
        time At
    }
    class State {
        <<enumeration>>
        draft
        open
        approved
        changes-requested
        merged
        closed
    }
    class Verdict {
        <<enumeration>>
        approve
        request-changes
        comment
        escalate
    }
    class RecordType {
        <<enumeration>>
        pr.opened
        pr.revised
        review.submitted
    }

    PR "1" *-- "1..*" Revision : revisions
    PR "1" *-- "0..*" Review : reviews
    PR "1" *-- "1..*" Record : history (append-only)
    PR --> Actor : author
    Review --> Actor : reviewer
    Review --> Revision : reviews exactly one
    Record --> Actor : actor
    Record --> RecordType
    PR --> State
    Review --> Verdict
```

- `Base` is the merge base of the source and target branch when the
  revision was recorded.
- A PR is never stored as such. Its **records** are stored, and the PR is
  derived by replaying them in ID order (`core.Replay`). The records are also
  the PR's timeline.
- `pr.opened` carries the PR fields and revision 1, `pr.revised` a new
  revision, `review.submitted` a review.
- **State** comes from the reviews of the current revision only: any
  reviewer's latest `request-changes` gives `changes-requested`, otherwise any
  `approve` gives `approved`, otherwise `open`. A draft stays `draft`.
  `merged` and `closed` are defined but not reachable yet.

## Commands and what they record

| Command | Record written | Rules checked |
|---------|----------------|---------------|
| `mint init` | none; adds `refs/mint/*` fetch and push refspecs | |
| `mint pr open` | `pr.opened` | title set; source and target differ; source has commits not on target |
| `mint pr list`, `mint pr show` | none | |
| `mint pr update` | `pr.revised` | PR not merged or closed; source branch moved |
| `mint review` | `review.submitted` | known verdict; branch not moved since the last revision; no self-approval; drafts not approvable; body required for `request-changes` and `escalate` |

## Layers

```mermaid
flowchart LR
    cli["cmd/mint (CLI)"] --> api["internal/api (service API)"]
    api --> core["internal/core (model + rules)"]
    api --> local["internal/backend/local (git refs)"]
    local --> core
    local --> git[("refs/mint/pr/ID")]
```

`internal/arch_test.go` enforces these import rules.
