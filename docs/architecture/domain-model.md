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
        string Rebased
    }
    class Review {
        int Revision
        SHA Head
        Verdict Verdict
        string Body
        bool Retracted
    }
    class Escalation {
        Trigger Trigger
        string Rule
        string Question
        string Assessment
        string[] Owners
    }
    class Check {
        string Name
        int Revision
        SHA Head
        CheckStatus Status
        string Log
    }
    class Landing {
        Strategy Strategy
        int Revision
        string Target
        SHA From
        SHA To
        SHA[] Commits
        string[] Approvers
        string[] Checks
    }
    class LineComment {
        string Path
        int StartLine
        int EndLine
        string Body
    }
    class Thread {
        Reply[] Replies
        Actor ResolvedBy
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
    class AgentRun {
        ULID ID
        string Version
        string Model
        SHA256 Config
        ULID Issue
        Actor StartedBy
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
        pr.closed
        pr.reopened
        pr.ready
        pr.drafted
        review.submitted
        review.amended
        check.recorded
        pr.landed
        thread.replied
        thread.resolved
        thread.reopened
        issue.opened
        issue.edited
        issue.labelled
        issue.unlabelled
        issue.assigned
        issue.unassigned
        issue.commented
        issue.closed
        issue.reopened
        issue.linked
    }
    class Issue {
        ULID ID
        string Title
        string Body
        IssueState State
        string[] Labels
        string[] Assignees
        time Created
        time Updated
    }
    class IssueState {
        <<enumeration>>
        open
        closed
    }
    class Comment {
        string Body
        time At
    }

    PR "1" *-- "1..*" Revision : revisions
    PR "1" *-- "0..*" Review : reviews
    PR "1" *-- "1..*" Record : history (append-only)
    PR "1" *-- "0..*" Check : check results
    PR "1" *-- "0..1" Landing : landed (state merged)
    PR --> Actor : author
    Review --> Actor : reviewer
    Review --> Revision : reviews exactly one
    Review "1" *-- "0..*" LineComment : anchored to Head
    LineComment "1" *-- "1" Thread : answers and resolving
    Review "1" *-- "0..1" Escalation : escalate only
    Record --> Actor : actor
    Record "1" *-- "0..1" AgentRun : when mint started the agent
    Record --> RecordType
    PR --> State
    Review --> Verdict
    Issue "1" *-- "1..*" Record : history (append-only)
    Issue "1" *-- "0..*" Comment : comments
    Issue --> Actor : author
    Issue --> IssueState
    Issue "0..*" --> "0..*" PR : links
```

- `Base` is the merge base of the source and target branch when the
  revision was recorded.
- A PR is never stored as such. Its **records** are stored, and the PR is
  derived by replaying them in ID order (`core.Replay`). The records are also
  the PR's timeline.
- `pr.opened` carries the PR fields and revision 1, `pr.revised` a new
  revision, `review.submitted` a review.
- Issues are stored like PRs, as records on `refs/mint/issue/<id>`, and
  derived by `core.ReplayIssue`. Labels must be listed in
  `.mint/labels.yaml`. A link is an `issue.linked` record on the issue; the
  PR shows it by looking up the issues that link to it.
- What the factory does next for an issue is `core.NextStep`, derived from
  the issue and its linked PRs and stored nowhere: author (no PR that is
  open or landed), review (no agent reviewed the current revision), fix
  (changes requested of an agent's PR), land (`ReadyToLand`), wait (a human
  has to act) or done (R-FAC-02, R-FAC-03). Without a PR it also waits when
  an agent asked something in a comment on the issue, until a human comments
  or edits the issue. With changes requested, it waits when the fixer
  answered every line comment without changing the code.
- Text that refers to another repository (`owner/repo#12`, a forge issue
  or PR URL) is rejected in titles, bodies and comments (R-CORE-07).
- An agent acts under its own name and email, `<name>@agents.mint.invalid`,
  never those of the human who runs mint (`core.NewAgent`); names are
  lowercase letters, digits and dashes. A human acts under their git
  identity, refused if its email is an agent's (`core.NewHuman`).
- **State**: a closed PR is `closed`, a draft `draft`. Otherwise it comes
  from the reviews of the current revision only, leaving out retracted
  ones: any reviewer's latest `request-changes` gives `changes-requested`
  (agents included), otherwise `approved` once the approvals that count
  reach the policy's `RequiredApprovals` (and at least one), otherwise
  `open`. Agent approvals count only if `AgentApprovalsCount` is set; the
  author may approve only if `AllowSelfApproval` is set (R-POL-02,
  R-POL-04). The policy is the committed `.mint/policy.yaml` at the
  tip of the PR's target branch, never the one the PR proposes (R-POL-03).
  An escalated PR is not `approved` while an escalation is open: it stays
  open, across revisions, until a human it asked (any human if it asked
  none) approves the current revision after it was raised; agent
  approvals never resolve it (R-REV-10).
  `merged` is reached only by landing (M5).
- **Trailers** (`core.Trailers`, used by landing in M5): `Mint-PR`,
  `Mint-Revision` (the approved revision's head), one `Reviewed-by` per
  approver of the current revision, and `Mint-Agent` for agent-authored
  commits, appended to the message's trailer block (R-MRG-02).
- **Patch equivalence** (`core.PatchEquivalent`, used by landing in M5):
  rebased commits must keep each reviewed commit's stable `git patch-id`,
  in order; squash-rebase compares the combined diff's patch-id
  (R-MRG-06).
- **Rebase** (`core.Rebase`, `Repo.Rebase`, used by landing): replays a
  revision's commits onto the target tip without a working tree, keeping
  each author, with mint as committer; a conflict (`core.ErrNotApplicable`)
  stops it and mint never resolves it (ADR 0010, R-MRG-08, R-MRG-09). In
  `mint run` the fixer agent then moves an agent's PR onto the target,
  commit for commit; the result is a new revision to review.
- **Squash** (`core.Squash`, `Repo.Squash`, used by squash-rebase
  landing): the revision's whole change as one commit on the target tip,
  with the PR's author, mint as committer and the given message
  (R-MRG-03).
- **Landing** (`pr.landed`, `PR.ReadyToLand`, `PR.Land`): a PR may land
  only when approved, with no open escalations, and with every
  `required_checks` entry passed on the current revision (R-MRG-01). The
  record keeps strategy, revision, target tips, commits, approvers and
  checks, and makes the PR merged (R-MRG-10).
- `review.amended` edits a review's body or retracts it; the original
  record stays (R-REV-04). Only the reviewer can amend.
- A `LineComment` points to lines of the new file at the reviewed head,
  inside the revision's diff. On a later revision the API follows those
  lines through the diff; if they changed, the comment is outdated
  (R-REV-02).
- Each line comment has a **thread** (`PR.Reply`, `PR.ResolveThread`,
  `PR.ReopenThread`). Anyone may reply, resolve or reopen while the PR is
  not merged or closed. A thread is named by its review and the comment's
  place in it, and does not affect the PR's state (R-ARCH-04).

## PR state transitions

```mermaid
stateDiagram-v2
    [*] --> open : pr.opened
    [*] --> draft : pr.opened (draft)
    draft --> open : ready
    open --> draft : draft
    approved --> draft : draft
    changes_requested --> draft : draft
    open --> approved : approve
    open --> changes_requested : request-changes
    approved --> changes_requested : request-changes
    changes_requested --> approved : approve / retract
    approved --> open : new revision
    changes_requested --> open : new revision
    draft --> closed : close
    open --> closed : close
    approved --> closed : close
    changes_requested --> closed : close
    closed --> open : reopen
    approved --> merged : landing (M5)
```

`core.Transitions` holds the allowed actions per state; everything else is
rejected (E-PR-01).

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
        string[] DefaultOwners
        float ConfidenceThreshold
    }
    class CriticalArea {
        string Name
        string[] Paths
        string[] Owners
    }
    class PreLandCheck {
        string Name
        string Run
    }
    class Label {
        string Name
        string Description
    }
    class AgentConfig {
        string Name
        string Role
        string Version
        string Model
        string Prompt
        int MaxMinutes
    }
    Config .. Policy : .mint/policy.yaml
    Policy "1" *-- "0..*" CriticalArea : critical_areas
    Policy "1" *-- "0..*" PreLandCheck : pre_land_checks (layout 3)
    Config .. Label : .mint/labels.yaml (factory built in)
    Config .. "0..*" AgentConfig : .mint/agents.yaml (since layout 4)
```

- `layout` is the `.mint/` layout version. Every call except `mint init`
  refuses a missing, newer or older layout before doing anything.
- `mint init` migrates step by step (`N -> N+1`), one commit per step.

## CLI commands and service API

The v1 CLI has six commands (R-CLI-01). PR and review actions are service
API calls only; front-ends for them come with the review UI (M6) and the
factory (M7). Every command logs its start and outcome with zerolog to
`mint.log` in the directory mint runs in (R-CLI-10), at `debug` also every
git command. The service API logs the steps it passes (config loaded, backend opened, layout steps, records
appended) through the logger in the request context.

| Entry point | Record written | Rules checked |
|-------------|----------------|---------------|
| `mint init` / `api.Init` | none; commits `.mint/` files, commits the log files into `.gitignore`, adds `refs/mint/*` refspecs | `.mint/` clean before migrating; step writes the layout it promises; `.gitignore` clean before adding to it |
| `mint add` / `Service.AddIssue` | `issue.opened` | title set, one line; no labels; same repository only |
| `mint label` / `Service.LabelView` | none | lists open issues and the options in `labels.yaml` |
| `mint label ID LABEL [--remove]` / `Service.SetLabel` | `issue.labelled`, `issue.unlabelled` | label in `labels.yaml`; not already added or removed |
| `mint status` / `Service.Status` | none | the command first runs `Service.AutoSync` for at most 3 seconds and shows when a sync last worked (ADR 0009); counts: issues open, in progress (open with a linked active PR), done (closed); PRs open, awaiting human review (`PR.NeedsHumanReview`: active, not a draft, and no human approves the current revision or an escalation is open), merged |
| `mint review` | none | layout and config valid; serves the API and UI on `127.0.0.1`, a free port, with a new token per run, opens the browser and prints the address, until Ctrl-C (ADR 0008); meanwhile runs `Service.AutoSync` at start, after each POST and every 30 seconds, without any request waiting for it (ADR 0009) |
| `mint run [ID...]` / `Service.Run` | those of `Service.Run` | stays open until every issue is done, waits for a human or failed, or until Ctrl-C; one run at a time per clone, claimed with a lock on `.git/mint-run.lock` that ends with the process, and the issue it is on noted in `.git/mint-run` for `mint status`; prints one result per issue; exits non-zero if any failed. works with the author, reviewer and fixer of `.mint/agents.yaml` |
| `Service.ClaudeCode` | none | the agents of `.mint/agents.yaml` at the tip of the target branch, run with Claude Code (ADR 0012); mint derives the reviewer's verdict from its findings (R-REV-08); each run is logged to `.git/mint/runs/<run>.json`, readable by this user only, and the records it leads to name it (`AgentRun`) |
| `Service.SelectIssues` | none | what `mint run` will work on: the named issues, each open and known, or else all are refused; without names every open issue labelled `factory` (R-FAC-01) |
| `Service.Run` | those of the calls it makes: `OpenPR`, `CommentIssue`, `ChangeThread`, `SubmitReview`, `UpdatePR`, `Land` | takes the selected issues one at a time through `core.NextStep` until each is done, waits for a human or failed; the agents (`api.Agents`: author, reviewer, fixer) each work in a temporary clone without remotes or mint records, from which mint takes only their commits (ADR 0012), and none if one changes `.mint/`, rewrites history, has no Conventional Commit message or holds a secret (R-AGT-04, R-AGT-08, R-AGT-10); a run whose answer holds a secret fails, and nothing of it is written to the PR or issue; a question of the author becomes a comment on the issue, which then waits; the fixer's replies go to the line comments they answer (R-AGT-07); an agent's PR that conflicts with its target goes to the fixer too, whose result is refused if it lacks a commit or still has conflict markers (R-MRG-08); a question of it becomes an escalation (R-REV-09); PR branches are `mint/issue-<short id>`, with `-2`, `-3`... for later attempts; at most 10 fixes per issue and run; syncs at the start and after each step (R-FAC-02, ADR 0009); picks up what a stopped run left: a PR not linked yet, commits not recorded as a revision, a landing not recorded, an issue not closed (R-FAC-03) |
| `Service.EditIssue`, `SetAssignee`, `CommentIssue`, `SetIssueState`, `LinkIssue` | `issue.edited`, `issue.assigned`/`unassigned`, `issue.commented`, `issue.closed`/`reopened`, `issue.linked` | a real change; non-empty comment; link to an existing PR of this repository |
| `Service.ListIssues`, `Service.GetIssue` | none | filter by state and label |
| `api.Open` | none | layout current; config valid; backend built |
| `Service.OpenPR` | `pr.opened`, plus `issue.linked` per `Closes <issue>` in the description | title set; source and target differ; source has commits not on target; each `Closes` names an existing issue |
| `Service.Land` | `pr.landed`, then `issue.closed` per issue the PR closes | under the target's landing lock: `ReadyToLand`, rebase or squash with trailers and mint as committer, no conflict, same patch-ids, every pre-land check of the target policy passes in a temporary worktree of the result, compare-and-swap fast-forward, which also updates the files where the target is checked out and is refused if that would overwrite local edits (ADR 0010); if an earlier landing moved the target but was stopped before `pr.landed`, only the record is written |
| `Service.Verify` | none | every commit on a branch (after `since`, if given) that fails a check, with the first one it fails: mint committed it, the PR its trailers name landed it and was approved, and the patch is the approved one (R-MRG-05) |
| `Service.Trace` | none | the PR that landed a commit, with its reviews and landing: the commit has a `Mint-PR` trailer (else not found) and that PR's landing lists the commit (R-MRG-04) |
| `Service.ListPRs`, `Service.GetPR` | none | both say whether the PR needs human review (`PR.NeedsHumanReview`); `GetPR` places each line comment on the current revision or marks it outdated, and lists the critical areas of the target branch's policy that the current revision touches, with their owners (R-REV-11), and the escalations still open (R-REV-10) |
| `Service.ActOnPR` (close, reopen, ready, draft) | `pr.closed`, `pr.reopened`, `pr.ready`, `pr.drafted` | allowed in the current state (`core.Transitions`) |
| `Service.AmendReview` | `review.amended` | only the reviewer; not already retracted; request-changes and escalate keep a body |
| `Service.ChangeThread` (reply, resolve, reopen), HTTP `POST /api/v1/prs/{id}/threads` | `thread.replied`, `thread.resolved`, `thread.reopened` | the line comment exists; PR not merged or closed; only a reply has a body, and it needs one; resolve only an open thread, reopen only a resolved one |
| `Service.RecordCheck` | `check.recorded` | PR not merged or closed; check named; status `pass` or `fail`; ran on the current revision's head. `GetPR` shows the latest result per check name on the current revision (R-CHK-01) |
| `Service.Diff`, `Service.Interdiff` | none | revision exists; output is exactly `git diff` of the two commits, also given per file line by line with old and new line numbers |
| `Service.Sync` | merge commits on diverged record refs | records that differ on both sides are a conflict: that item is left alone and reported, all others still sync; a refused push is tried three times, then reported (ADR 0009) |
| `Service.AutoSync` | as `Service.Sync` | uses the remote `origin`, or the only one, else does nothing; never fails: a problem is logged and returned with the time of the last sync that worked, kept in `.git/mint-last-sync`; git never asks for a password (ADR 0009) |
| `Service.UpdatePR` | `pr.revised` | PR not merged or closed; source branch moved |
| `Service.Changes`, HTTP `GET /api/v1/events` | none | one `pr.changed` or `issue.changed` event per item created or changed since the last look, by any process; over HTTP a server-sent event stream that looks once a second; the review UI's pages refresh from it while visible, except what is being written (R-ARCH-08, ADR 0008) |
| Page `GET /` (review UI, `?show=`) | none | `ListPRs` as HTML in three filters: `needs-review` (default, `needs_human_review`), `others` (the rest that are open) and `closed` (closed or merged); every PR is in exactly one; above `needs-review`, the open issues with a `question` (R-UI-05) |
| Page `GET /issues/{id}` (review UI) | none | `GetIssue` as HTML: description and comments, and a form for the answer while an agent's question is open (R-UI-05) |
| Page `POST /issues/{id}/answer` (review UI) | `issue.commented` | `CommentIssue` from that form; goes back to the page, or shows why the answer was refused |
| Part `GET /sync` (review UI) | none | at the bottom of every page, fetched every 10 seconds: when a sync last worked, and the problem if the latest one failed (ADR 0009) |
| Page `GET /prs/{id}/diff` (review UI, `?from=&to=`) | none | `Diff` of revision `to` (default: the current one), or `Interdiff` from revision `from`, as HTML with old and new line numbers (R-UI-06, in part) |
| Page `GET /prs/{id}` (review UI) | none | `GetPR` as HTML: description, reviews with verdicts, the agent run that wrote them, and line comments with their threads, and first the question and assessment of each escalation still open (R-UI-06) |
| HTTP `GET /api/v1/prs`, `GET /api/v1/prs/{id}`, `.../diff`, `.../interdiff`, `GET /api/v1/openapi.yaml` | none | `ListPRs`, `GetPR`, `Diff` and `Interdiff` as JSON; needs the run's token and the server's own Host (ADR 0008); described by the embedded hand-written `openapi.yaml`; bad query 400, not found 404, rule 422 |
| HTTP `GET /api/v1/commits/{commit}/pr`, `GET /api/v1/verification` (`?branch=&since=`) | none | `Service.Trace` and `Service.Verify` as JSON; no branch 400 |
| HTTP `GET /api/v1/issues` (`?state=&label=`), `GET /api/v1/issues/{id}`, `GET /api/v1/labels`, `GET /api/v1/status` | none | `ListIssues`, `GetIssue`, `LabelOptions` and `Status` as JSON |
| HTTP `POST /api/v1/issues`, `POST /api/v1/issues/{id}/` + `edit`, `state`, `labels`, `assignees`, `comments`, `links` | as the service call | `AddIssue`, `EditIssue`, `SetIssueState`, `SetLabel`, `SetAssignee`, `CommentIssue` and `LinkIssue`, with a JSON body; each answers with the issue; an edit needs both title and body |
| HTTP `POST /api/v1/prs`, `POST /api/v1/prs/{id}/` + `state`, `revisions`, `reviews`, `amendments`, `threads`, `checks`, `land` | as the service call | `OpenPR`, `ActOnPR`, `UpdatePR`, `SubmitReview`, `AmendReview`, `ChangeThread`, `RecordCheck` and `Land`, with a JSON body; each answers with the PR; bad JSON 400, conflict 409, others as above |
| `Service.SubmitReview` | `review.submitted` | known verdict; the revision reviewed, if given, is still the current one; branch not moved since the last revision; no self-approval unless the policy allows it; drafts not approvable; body or line comments required for `request-changes`; `escalate` requires an escalation (trigger `critical-area`, `critical-finding`, `low-confidence` or `judgement`; the rule or path that fired, except for `judgement`; a question; the reviewer's assessment; the owners asked, filled from the touched critical areas for `critical-area` when none are given), takes no body or line comments, and nothing else carries one (R-REV-09); line comments inside the revision's diff |
| Page `POST /prs/{id}/reviews` (review UI) | `review.submitted` | `SubmitReview` of the revision the page showed, with line comments, from the form on the PR or diff page, then to the PR page; a refused review shows the reason and keeps what was typed (R-UI-06) |
| Page `POST /prs/{id}/threads` (review UI) | `thread.replied`, `thread.resolved`, `thread.reopened` | `ChangeThread` from the buttons at a line comment; answers with the PR page, of which HTMX takes the live part; a refusal is shown at the thread (R-UI-06) |
| Page part `GET /prs/{id}/comment` (review UI, `?path=&line=`) | none | the comment box HTMX puts under a line of the diff; only the current revision's whole diff offers it |

## Layers

```mermaid
flowchart LR
    cli["cmd/mint (CLI)"] --> api["internal/api (service API)"]
    cli --> server["internal/server (HTTP API + review UI, ADR 0008)"]
    server --> api
    api --> core["internal/core (model + rules)"]
    api --> local["internal/backend/local (git refs)"]
    api --> ws["internal/workspace (.mint/ files)"]
    api --> cfg["internal/config (parse, defaults, migrations)"]
    ws --> cfg
    local --> core
    local --> git["internal/git"]
    ws --> git
    local --> refs[("refs/mint/pr/ID, refs/mint/issue/ID")]
    ws --> mintdir[(".mint/")]
```

`internal/arch_test.go` enforces these import rules. `internal/eval` (the
eval harness, ADR 0004) is imported only by tests.
