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

## Config (`.mint/`)

```mermaid
classDiagram
    direction LR
    class Config {
        int Layout
        string Backend
    }
    class Policy {
        int RequiredApprovals
        bool AgentApprovalsCount
        bool AllowSelfApproval
        string[] RequiredChecks
    }
    class Label {
        string Name
        string Description
    }
    Config .. Policy : .mint/policy.yaml
    Config .. Label : .mint/labels.yaml (factory built in)
```

- `layout` is the `.mint/` layout version. Every call except `mint init`
  refuses a missing, newer or older layout before doing anything.
- `mint init` migrates step by step (`N -> N+1`), one commit per step.

## CLI commands and service API

The v1 CLI has six commands (R-CLI-01). PR and review actions are service
API calls only; front-ends for them come with the review UI (M6) and the
factory (M7).

| Entry point | Record written | Rules checked |
|-------------|----------------|---------------|
| `mint init` / `api.Init` | none; commits `.mint/` files, adds `refs/mint/*` refspecs | `.mint/` clean before migrating; step writes the layout it promises |
| `mint add`, `label`, `status` (M2), `run` (M7), `review` (M6) | none yet | layout and config valid |
| `api.Open` | none | layout current; config valid; backend built |
| `Service.OpenPR` | `pr.opened` | title set; source and target differ; source has commits not on target |
| `Service.ListPRs`, `Service.GetPR` | none | |
| `Service.UpdatePR` | `pr.revised` | PR not merged or closed; source branch moved |
| `Service.SubmitReview` | `review.submitted` | known verdict; branch not moved since the last revision; no self-approval; drafts not approvable; body required for `request-changes` and `escalate` |

## Layers

```mermaid
flowchart LR
    cli["cmd/mint (CLI)"] --> api["internal/api (service API)"]
    api --> core["internal/core (model + rules)"]
    api --> local["internal/backend/local (git refs)"]
    api --> ws["internal/workspace (.mint/ files)"]
    api --> cfg["internal/config (parse, defaults, migrations)"]
    ws --> cfg
    local --> core
    local --> git["internal/git"]
    ws --> git
    local --> refs[("refs/mint/pr/ID")]
    ws --> mintdir[(".mint/")]
```

`internal/arch_test.go` enforces these import rules. `internal/eval` (the
eval harness, ADR 0004) is imported only by tests.
