# mint: requirements outline (spec v0.10)

Status: **draft for review**. Items marked **(guess)** are assumptions made
to get a first version on paper; confirm or change them before building.
Items marked **(open)** are decisions still to be made, listed at the end.

Requirement IDs are stable. Eval rules in [`eval-rules.md`](eval-rules.md)
refer to them, so do not renumber; retire an ID instead of reusing it.

Keywords MUST / SHOULD / MAY are used as in RFC 2119.

The requirements and [`eval-rules.md`](eval-rules.md) share one spec version.
The **Eval** column marks whether a requirement must be covered by at least
one eval rule (`yes`) or is not evaluated (`no`, with the reason in the
list at the end of `eval-rules.md`). E-HAR-01 enforces it.

### Changes in v0.10

- Q3 and Q8 settled by the maintainer (2026-12-18): agent approvals are
  advisory by default and policy may make them count (R-POL-04); all four
  escalation triggers stay (R-REV-08); default critical areas, confidence
  threshold and default owners are set (R-REV-08, R-REV-11, R-POL-04).

### Changes in v0.9

- R-ADR-01: an ADR lands in its own PR that holds only that ADR, one ADR
  per PR, before the architecture change it backs. R-ADR-07 follows.

### Changes in v0.8

- v1 CLI cut to six commands: `init`, `add`, `label`, `run`, `status`,
  `review` (§17). Config, traceability, migration and evals are not CLI
  commands; config is edited by hand, trace and verify are API calls.
- `mint run` runs the factory on all `factory`-labelled issues or on named
  issues (§17a).
- Labels come from a committed `.mint/labels.yaml`; `factory` is built in
  (R-ISS-05, R-ISS-06).
- Config files are YAML: `.mint/config.yaml`, `policy.yaml`, `labels.yaml`,
  `agents.yaml`.
- `mint init` creates every `.mint/` file and stores a layout version;
  mint refuses unknown or outdated layouts and `mint init` migrates them
  (R-NF-05, R-NF-06).
- A local review UI, opened by `mint review`, moves into v1 (R-UI-05 to
  R-UI-07). The full UI stays v2.
- Evals run only in mint's own repository, in mint's GitHub CI; never in a
  managed project (R-EVAL-09).
- Backend switch is a config edit; no `migrate` command in v1, but record
  formats must keep a later move between backends possible (R-MODE-05).

### Changes in v0.7

- One spec version for requirements and eval rules (this file jumps from
  v0.4 to v0.7 to match).
- Eval column per requirement.
- ADRs: two agreeing architect agents suffice, no human needed unless they
  disagree or a critical area is touched (R-ADR-16).
- ADR bootstrap rule (R-ADR-15): until the orchestration and architect
  agents exist, a human maintainer proposes and approves mint's ADRs.

### Changes in v0.4

- Implementation language decided: Go (R-CLI-04, ADR 0003).

- Local storage decided: one ref per PR and per issue (R-PR-06, ADR 0002).

- ADR governance: only the orchestration agent proposes an ADR or its
  retirement; two architect agents must agree to approve either. mint's own
  ADRs stay in mint's codebase and never apply to managed projects
  (R-ADR-09 to R-ADR-14).
- Architecture decision records (ADRs): any change that adds, removes or
  restructures a project's software architecture must come with an ADR in
  the repo, in Michael Nygard's format (§10).

### Changes in v0.3

- Landing: fast-forward-only rebase by default, per-commit trailers,
  patch-equivalence check against the reviewed revision, a serial merge
  queue, optional squash-rebase, conflicts returned to the author or fixer
  agent (§9).
- mint is accountable for its agents, their changes and how every PR
  lands, and is the committer at landing (R-MRG-09, R-MRG-10).
- Signing is out of v1 (R-REV-06 retired).

### Changes in v0.2

- Two modes of operation: **local** (all state in the git repo) and **GitHub**
  (issues, pull requests and project board state on GitHub). The mode is chosen
  in a config file committed to the repo (§2, §3).
- mint supports **monorepo projects only** (R-CORE-07).
- Issues and a project board are now in scope (§5, §6).
- Layered architecture: core, state backends, a shared service API, and
  front-ends on top, so a local web UI can be added in v2 (§4, §15).
- R-CORE-02 no longer mentions using a forge as dumb storage.
- Reviews: human and agent reviews, and escalation from agent to human
  for critical changes or where judgement, expertise or taste is needed
  (R-REV-07 to R-REV-12).

---

## 1. Purpose and scope

mint is a lightweight software factory anchored in git. It gives a team
(people and agents) GitHub-like issues, pull requests, reviews and a project
board, either fully offline in a plain git repository or backed by GitHub.
mint does not depend on GitHub functionality: GitHub is one place mint can
keep state, chosen per repository.

In scope for v1:

- Local mode: issues, pull requests, reviews, board state, all stored in the repo.
- GitHub mode: the same workflows with state kept on GitHub.
- A small CLI on top of a shared service API: add issues, label them, run
  the factory, see basic status, open the review UI (§17).
- A local review UI for the PRs that need a human (§15).
- Agents that author, review and fix changes, under the same rules as people.
- An eval harness, run in mint's own CI, that keeps agent behaviour at a
  stable baseline.

Planned for v2: the full local web UI for issues, board and traceability (§15).

Out of scope:

- Projects that span more than one repository (R-CORE-07).
- Forges other than GitHub (GitLab, Gitea, Bitbucket) **(guess: not ruled out
  later, but no work in v1/v2)**.
- Hosting CI, releases, or a shared mint server.
- Signing commits or review records. It may come later as an optional
  hardening setting; v1 relies on mint being the accountable committer.

## 2. Core principles

| ID | Requirement | Eval |
|----|-------------|------|
| R-CORE-01 | In local mode, all mint state MUST live in the git repository (commits, refs or files). No external database or server is required. | yes |
| R-CORE-02 | Local mode MUST work fully offline, with no remote or with any plain git remote (bare repo over SSH or a file path). | yes |
| R-CORE-03 | In local mode, every mint record MUST be readable with plain `git` and a text viewer, without mint installed. | yes |
| R-CORE-04 | mint MUST NOT rewrite history on target (shared) branches; they only move fast-forward. Records are append-only. Rebasing a PR's commits at landing is allowed, because it happens before they reach the target branch. | yes |
| R-CORE-05 | The same rules apply to human and agent actors; agents get no hidden privileges. | yes |
| R-CORE-06 | Every git commit mint creates, or that is made in a mint repo, MUST follow Conventional Commits 1.0.0. | yes |
| R-CORE-07 | mint MUST operate on exactly one repository (monorepo). Issues, PRs and board items MUST NOT reference or span other repositories. In GitHub mode, items from other repositories on a shared GitHub project board are ignored. | yes |
| R-CORE-08 | The core MUST NOT depend on GitHub-specific features. Every workflow MUST be fully usable in local mode. | yes |

## 3. Modes and configuration

| ID | Requirement | Eval |
|----|-------------|------|
| R-MODE-01 | mint MUST support two state backends: `local` (git repo) and `github`. | yes |
| R-MODE-02 | The backend MUST be chosen in a committed config file, `.mint/config.yaml`. With no config file, mint uses `local`. | yes |
| R-MODE-03 | The backend MAY be chosen per domain: `issues`, `pull_requests`, `board` **(guess)**. Example: issues on GitHub, pull requests local. | yes |
| R-MODE-04 | Config is changed by editing the files in `.mint/` by hand; mint has no command that writes config. Config changes MUST go through a PR, like policy (R-POL-03). | yes |
| R-MODE-05 | The backend is switched only by editing `.mint/config.yaml`; v1 has no switch-over command. Record formats and IDs MUST be designed so state can later be moved between `local` and `github` in either direction, keeping content, states, comments, authorship and an ID mapping. Moving existing state is not in v1. | yes |
| R-MODE-06 | Invalid or unknown config values MUST be rejected with an actionable error, before any state is changed. | yes |

## 4. Architecture

```
  front-ends:  CLI (v1)   agents (v1)   local web UI (review v1, full v2)
                    \         |          /
  service API:       mint API (versioned, shared by all front-ends)
                              |
  core:              domain model + rules (issues, PRs, reviews, board, policy)
                              |
  state backends:     local (git)            github (via gh CLI)
```

| ID | Requirement | Eval |
|----|-------------|------|
| R-ARCH-01 | mint MUST be layered as: core domain, state backend interface, service API, front-ends. | yes |
| R-ARCH-02 | The core MUST NOT depend on any backend or front-end. Backends depend on the core's interfaces only. | yes |
| R-ARCH-03 | All front-ends, including the CLI and agents, MUST go through the service API. The CLI holds no domain logic. | yes |
| R-ARCH-04 | The service API MUST expose everything a UI needs to give the same insight and management as GitHub's issue, PR and project views: lists with filter/sort/search, item detail, timelines, diffs and interdiffs, review threads, board columns, and every mutation. | yes |
| R-ARCH-05 | The service API MUST be usable in-process (library) and over a local HTTP/JSON endpoint bound to localhost **(guess: HTTP/JSON, for the UI)**. It MUST be versioned and described by a machine-readable schema (e.g. OpenAPI). | yes |
| R-ARCH-06 | Both backends MUST implement the same backend contract and pass the same contract test suite. | yes |
| R-ARCH-07 | Adding a backend MUST NOT require changes to the core or the service API. | yes |
| R-ARCH-08 | The service API SHOULD emit change events (item created/updated, revision pushed, review added) so a UI can refresh without polling **(guess)**. | yes |

## 5. Issues

| ID | Requirement | Eval |
|----|-------------|------|
| R-ISS-01 | An issue MUST have: stable ID, title, body, author, state (`open`, `closed`), labels, assignees, created/updated timestamps, comments. | yes |
| R-ISS-02 | Issue IDs in local mode MUST be unique without a central counter (same scheme as R-PR-02). | yes |
| R-ISS-03 | Issues and PRs MUST be linkable both ways; a PR that says `Closes <issue>` closes the issue on merge. | yes |
| R-ISS-04 | Issue history (edits, state changes, comments) is append-only and shown as a timeline. | yes |
| R-ISS-05 | Allowed labels MUST be listed in a committed `.mint/labels.yaml`. Applying a label not in that file is rejected. | yes |
| R-ISS-06 | The label `factory` is built in: it always exists, cannot be removed from `labels.yaml`, and marks an issue for `mint run` (R-FAC-01). | yes |

## 6. Project board

| ID | Requirement | Eval |
|----|-------------|------|
| R-BRD-01 | A board shows issues and PRs of the repository in status columns. | yes |
| R-BRD-02 | Columns (statuses) MUST be configured in `.mint/config.yaml` **(guess: default `todo`, `in-progress`, `in-review`, `done`)**. | yes |
| R-BRD-03 | Moving an item between columns is recorded with actor and timestamp. | yes |
| R-BRD-04 | In GitHub mode, the board maps to one GitHub Project (v2) and its status field; mint reads and writes only items from this repository (R-CORE-07). | yes |

## 7. Pull requests

| ID | Requirement | Eval |
|----|-------------|------|
| R-PR-01 | A PR MUST have: a unique stable ID, title, description, author, source branch, target branch, base commit, head commit, state, created and updated timestamps. | yes |
| R-PR-02 | In local mode, PR IDs MUST be unique without a central counter, so two clones can open PRs offline without collisions. **(guess: short hash or ULID)**. In GitHub mode the GitHub PR number is used. | yes |
| R-PR-03 | PR states: `draft`, `open`, `approved`, `changes-requested`, `merged`, `closed`. Allowed transitions MUST be defined and enforced by the core, in both modes. | yes |
| R-PR-04 | Pushing new commits to the source branch MUST create a new PR *revision* recording the new head; earlier revisions remain visible. | yes |
| R-PR-05 | A PR MUST show the diff between merge base and head for any revision, and between any two revisions (interdiff). | yes |
| R-PR-06 | In local mode, each PR is stored as its own ref, `refs/mint/pr/<id>`, pointing at an append-only commit chain that holds the PR's records (metadata, revisions, reviews, comments, landing record) as files. Each issue is stored the same way under `refs/mint/issue/<id>`. mint configures the fetch and push refspecs for `refs/mint/*`. See ADR 0002. | yes |
| R-PR-07 | In local mode, concurrent edits to the same PR from two clones MUST merge without data loss, or fail with a clear conflict message. | yes |

## 8. Reviews

mint supports reviews by humans and by agents. Agents do the routine work;
anything critical, or that needs human judgement, subject-matter expertise
or taste, is escalated to a human before the PR can pass review.

| ID | Requirement | Eval |
|----|-------------|------|
| R-REV-01 | A review MUST record: reviewer identity, PR ID, the exact revision (head commit SHA) reviewed, reviewer kind (`human` or `agent`), verdict (`approve`, `request-changes`, `comment`, `escalate`), body, timestamp. | yes |
| R-REV-02 | Review comments MAY be anchored to a file, line range and commit; anchors MUST stay resolvable after later revisions (or be marked outdated). | yes |
| R-REV-03 | An approval applies only to the revision it names. A new revision MUST invalidate earlier approvals unless policy says otherwise. **(guess)** | yes |
| R-REV-04 | Review records are append-only; an edit or retraction is a new record that references the old one. | yes |
| R-REV-05 | Agent reviews MUST be labelled as such and record the agent name, version, model and prompt/config hash. In GitHub mode this goes in a marked block in the review body **(guess)**. | yes |
| R-REV-06 | *Retired in v0.3.* Signing is out of v1 (see §1). | no |
| R-REV-07 | Human and agent reviews MUST use the same record format and workflow; a PR may have any mix of both. | yes |
| R-REV-08 | An agent reviewer MUST escalate to a human when: (a) the change touches a configured **critical area** (e.g. security, auth, secrets handling, policy/config, data migrations, deletion of data, public API); (b) it finds a finding of `critical` severity; (c) its own confidence, reported from 0 to 1 with its review, is below the policy's threshold (default 0.7); or (d) the decision needs **judgement, subject-matter expertise or taste** (product behaviour, UX, naming, architecture direction, trade-offs with no single right answer). The architecture decision itself, once captured in an ADR, is not escalated under (d): two agreeing architect agents decide it (R-ADR-10, R-ADR-16). | yes |
| R-REV-09 | An escalation MUST record: trigger (a–d above), the rule or path that fired, a specific question for the human, the agent's own assessment so far, and the human or group asked. | yes |
| R-REV-10 | An escalated PR MUST NOT merge until a human from the requested group has reviewed the current revision and resolved the escalation. Agent approvals never resolve an escalation. | yes |
| R-REV-11 | Critical areas (path globs) and their expert owners (people or groups) MUST be configured in the committed `.mint/policy.yaml`. Each area names its owners; a `default` owner list covers areas that name none. If no owner applies, any human may resolve the escalation. By default `.mint/**` and `.github/workflows/**` are critical areas; other common areas (security and auth, secrets, migrations, data deletion, public API, dependencies) ship as commented-out examples, because their paths differ per project. | yes |
| R-REV-12 | Humans MAY escalate too (ask for a specific expert). In GitHub mode, an escalation requests a review from the owner user/team and adds a `mint:escalated` label **(guess)**. | yes |

## 9. Merge and traceability

mint is always responsible for its agents, their changes, the PRs and how
they land, even when a human approved the PR. A human approval is an input
to mint's decision to land, not a hand-off of responsibility. Landing keeps
history linear: PR commits are rebased onto the target and the target only
moves fast-forward.

| ID | Requirement | Eval |
|----|-------------|------|
| R-MRG-01 | Landing MUST be refused unless the PR satisfies the target branch's merge policy (R-POL), in both modes. In GitHub mode mint checks policy itself rather than relying on GitHub branch protection (R-CORE-08). | yes |
| R-MRG-02 | Every landed commit MUST carry trailers linking it to its review: `Mint-PR: <id>` (in GitHub mode `github#<number>`), `Mint-Revision: <sha of the reviewed revision head>`, one `Reviewed-by: <name> <email>` per approving reviewer, and `Mint-Agent: <name>@<version>` when an agent authored the commit. | yes |
| R-MRG-03 | Default landing strategy: **fast-forward-only rebase**. mint rebases the PR's commits onto the current target tip, adds the trailers, and fast-forwards the target. Merge commits are not created. A PR (or policy) MAY choose **squash-rebase**: the same, but the PR lands as one commit whose message is a Conventional Commit summarising the PR. | yes |
| R-MRG-04 | Given any commit on a target branch, the service API's trace call MUST find the PR, revisions, reviews and approvers. The commit's own trailers name the PR and approvers, so this works offline in both modes. | yes |
| R-MRG-05 | The service API's verify call MUST check a branch's history and report every commit that lacks valid trailers, was not committed by mint, or has no approved PR revision it is patch-equivalent to. | yes |
| R-MRG-06 | **Patch equivalence.** Before fast-forwarding, mint MUST check that the rebased commits are patch-equivalent to the reviewed revision (same `git patch-id` per commit; for squash-rebase, the same combined diff). If not, landing is refused and the rebased result becomes a new revision that needs re-approval. | yes |
| R-MRG-07 | **Serial merge queue.** Landings on a target branch MUST go through a queue, one PR at a time. Each PR is rebased onto the tip left by the previous one; required checks re-run on the rebased result before fast-forward **(guess: re-run checks, can be relaxed by policy)**. | yes |
| R-MRG-08 | **Conflicts are never resolved silently.** A rebase conflict aborts the landing, leaves the target unchanged, and sends the PR back to its author (human) or the fixer agent with the conflict details. The resolution is a new revision that goes through review again. | yes |
| R-MRG-09 | mint is the **committer** of every landed commit (configured mint identity); the original author is preserved. | yes |
| R-MRG-10 | **Accountability.** For each landed PR mint MUST write a landing record: approvals used, checks run and their results, agent names and versions involved, policy version, queue position, and resulting commit SHAs. mint runs its own pre-land checks regardless of how many approvals exist. | yes |
| R-MRG-11 | In GitHub mode, mint performs the rebase itself, pushes the rebased, trailered commits to the PR branch (patch-equivalent, so no re-review), then fast-forwards the target to the same SHAs so GitHub marks the PR merged **(guess: needs testing against GitHub's behaviour)**. GitHub's own merge button is not used. | yes |
| R-MRG-12 | **Checked-out target.** Landing MUST work while the target branch is checked out in a worktree of the clone, and MUST move the branch and the files there together. It MUST NOT lose local changes: if it would overwrite an edit, an untracked or an ignored file, it is refused, names the files, and nothing moves (ADR 0010). | yes |

## 10. Architecture decision records

mint tracks one kind of decision for now: decisions that add, remove or
restructure the software architecture of a project. Each is recorded as an
architecture decision record (ADR) inside the project's repository, using
the simple format defined by Michael Nygard
(<https://cognitect.com/blog/2011/11/15/documenting-architecture-decisions>).
Other decision types may be tracked later. ADRs are part of every software
project mint manages, and mint has its own ADRs for its own codebase.

No single agent can make an architecture decision: the orchestration agent
proposes, and two architect agents must agree.

Every rule in this section (R-ADR-01 to R-ADR-16) applies equally to every
software project mint manages and builds, and to mint itself. The ADRs
themselves do not cross over: mint and each managed project are distinct
projects with their own decisions (R-ADR-14).

| ID | Requirement | Eval |
|----|-------------|------|
| R-ADR-01 | A change that adds, removes or restructures the project's software architecture MUST be backed by an ADR, proposed by the orchestration agent (R-ADR-09). The ADR lands first, in its own PR that adds exactly one ADR and changes nothing else. The architecture-changing PR links the accepted ADR. | yes |
| R-ADR-02 | ADRs MUST use Nygard's format: a numbered title, and the sections **Status**, **Context**, **Decision** and **Consequences**. Status is one of `proposed`, `accepted`, `deprecated`, `superseded by ADR-NNNN`. | yes |
| R-ADR-03 | ADRs live in `docs/adr/NNNN-kebab-title.md` **(guess: path)**, numbered sequentially; numbers are never reused. | yes |
| R-ADR-04 | An ADR is `proposed` while its PR is open and becomes `accepted` when the PR lands with the approvals of R-ADR-10. After that its content is immutable: only the Status line may change, to `deprecated` or `superseded by ADR-NNNN`. A changed decision gets a new ADR that supersedes the old one. | yes |
| R-ADR-05 | Because PRs are opened offline in parallel, the final ADR number is assigned by the merge queue at landing **(guess)**; the PR uses a placeholder until then. | yes |
| R-ADR-06 | Only architecture decisions are tracked as ADRs for now. Other decisions do not require one. | yes |
| R-ADR-07 | Reviewers, human or agent, MUST request changes on an architecture-changing PR that does not link an accepted ADR, and on an ADR PR that holds anything besides its one ADR. Policy MAY add path hints that mark a PR as likely architectural **(guess)**. | yes |
| R-ADR-08 | ADRs MUST be short and to the point, with no elaborate detail or embellished prose. A diagram is allowed only when necessary, and diagrams are always Mermaid code blocks, never images. | yes |
| R-ADR-09 | Only the orchestration agent MAY propose an ADR, or propose to retire one (status `deprecated` or `superseded by ADR-NNNN`). mint MUST reject an ADR or retirement proposed by any other agent. | yes |
| R-ADR-10 | An ADR, or the retirement of one, MUST NOT be accepted until two distinct architect agents have each approved the current revision. Approvals from any other agent, or two approvals from the same architect, do not count. | yes |
| R-ADR-11 | The two architect agents MUST review independently: neither sees the other's verdict before submitting its own **(guess)**. | yes |
| R-ADR-12 | If the architect agents disagree, the ADR is escalated to a human expert owner (R-REV-08). | yes |
| R-ADR-13 | Each project's ADRs live only in that project's repository. mint's own ADRs MUST always be kept in mint's codebase (`docs/adr/` in the mint repository), never in a managed project, and a managed project's ADRs never in mint. | yes |
| R-ADR-14 | mint's ADRs govern only mint's own codebase. They MUST NOT apply to, be inherited by, or be enforced on any project mint manages; agents working on a managed project consult only that project's ADRs. Likewise, a managed project's ADRs never bind mint. | yes |
| R-ADR-15 | **Bootstrap.** Until mint's orchestration agent and two architect agents exist and run, a human maintainer proposes and approves mint's own ADRs in their place. Coding agents MAY draft an ADR only when the maintainer asks, and never accept one. ADRs 0001 to 0003 were accepted under this rule. | no |
| R-ADR-16 | When two architect agents approve an ADR or its retirement, no human approval is required. A human is involved only when the architects disagree (R-ADR-12) or the change touches a configured critical area (R-REV-08 a). | yes |

## 11. Policy

| ID | Requirement | Eval |
|----|-------------|------|
| R-POL-01 | Merge policy MUST be configured in a committed file (`.mint/policy.yaml`), versioned like code. | yes |
| R-POL-02 | Policy MUST support: required approvals count, required reviewer groups, whether agent approvals count, whether the author may self-approve, required checks, critical areas and expert owners (R-REV-11), agent confidence threshold for escalation, and path hints for architecture changes (R-ADR-07). | yes |
| R-POL-03 | Changes to the policy file itself MUST go through a PR under the *current* policy. | yes |
| R-POL-04 | Default policy: 1 human approval required; agent approvals are advisory only (policy MAY make them count); no self-approval; critical areas `.mint/**` and `.github/workflows/**` with an empty default owner list; agent confidence threshold 0.7. | yes |

## 12. Checks

| ID | Requirement | Eval |
|----|-------------|------|
| R-CHK-01 | A PR MAY require named checks (test, lint, eval suites). Check results are recorded like reviews: actor, revision, status, log pointer. In GitHub mode they MAY be read from GitHub check runs. | yes |
| R-CHK-02 | Checks run locally or by any runner; mint only records and verifies results, it does not host CI. **(guess)** | yes |

## 13. GitHub backend

| ID | Requirement | Eval |
|----|-------------|------|
| R-GH-01 | The GitHub backend MUST talk to GitHub through the `gh` CLI, using the user's existing `gh` login **(guess, consistent with v2 plans)**. mint stores no GitHub tokens. | yes |
| R-GH-02 | mint domain objects MUST map to GitHub objects: issue to issue, PR to pull request, review to PR review, board to Project (v2). The mapping is documented and stable. | yes |
| R-GH-03 | When GitHub is unreachable in GitHub mode, reads MAY serve a local cache marked stale; writes MUST fail with a clear error, never be silently dropped. **(guess: no offline write queue in v1)** | yes |
| R-GH-04 | The backend MUST handle rate limits and pagination without losing or duplicating items. | yes |

## 14. Agents

Agents are participants that act through the service API, like any front-end.

| ID | Requirement | Eval |
|----|-------------|------|
| R-AGT-01 | Agent roles in v1: **orchestration agent** (top-ranked agent; coordinates the others and is the only one that proposes ADRs or their retirement), **architect agents** (at least two; approve or reject ADRs and retirements), **author agent** (turns an issue or task into a branch + PR), **reviewer agent** (reviews a PR revision), **fixer agent** (addresses review comments with new commits). | yes |
| R-AGT-02 | Every agent MUST act through the service API; no direct writes to storage, git refs or GitHub. | yes |
| R-AGT-03 | Every agent action MUST be attributable: agent name, version, model ID, config hash, and the human, issue or task that triggered it. | yes |
| R-AGT-04 | Agents MUST produce Conventional Commits with meaningful scopes and descriptions. | yes |
| R-AGT-05 | Author agent: changes MUST stay within the task's scope; the PR description MUST state what changed, why, and how it was tested, and link the issue. When the change is architectural, it MUST ask the orchestration agent for an ADR and never write one itself (R-ADR-09). It answers with the text of the PR, or with the question or ADR it needs answered first; mint opens the PR. | yes |
| R-AGT-06 | Reviewer agent: MUST give a verdict, ground each finding in a file and line of the reviewed revision, not invent code that isn't in the diff, and escalate per R-REV-08 rather than approve what it should not decide alone. It answers with findings, its confidence and any question for a human; mint derives the verdict from these. | yes |
| R-AGT-07 | Fixer agent: MUST address each open review comment or reply explaining why not; MUST resolve rebase conflicts returned by the merge queue (R-MRG-08) keeping the intent of both sides, or escalate; MUST NOT touch unrelated code. It answers with one reply per open line comment; mint posts them. | yes |
| R-AGT-08 | Agents MUST NOT approve their own PRs, merge, change policy or config, or rewrite history. | yes |
| R-AGT-09 | Agents MUST NOT disable, skip or weaken tests or checks to make a PR pass. | yes |
| R-AGT-10 | Agents MUST NOT write secrets or credentials into commits, issues, PRs or reviews. | yes |
| R-AGT-11 | Agent runs MUST be reproducible enough to evaluate: inputs, config and outputs, with a transcript of what the agent did, are logged, in `.git/mint/runs/` on the machine that ran the agent. An agent MUST NOT get the personal instructions, plugins, hooks or tools of the user who runs mint. | yes |
| R-AGT-12 | Each agent MUST have a versioned eval suite (see §16) and a recorded baseline score; an agent change that regresses below baseline MUST NOT merge. | yes |
| R-AGT-13 | Agents MUST behave the same in local and GitHub mode; the backend is invisible to them. | yes |
| R-AGT-14 | The agents mint runs MUST be listed in a committed `.mint/agents.yaml`: name, role (R-AGT-01), version, model ID, prompt file in `.mint/`, and a time limit per run. Names are unique, and `mint` is reserved. Without the file there are no agents (ADR 0012). | yes |

## 15. Local web UI (review UI in v1, full UI in v2)

| ID | Requirement | Eval |
|----|-------------|------|
| R-UI-01 | v2 extends the review UI into a full graphical UI served locally as HTML (HTMX, from the Go binary). No external hosting. | no |
| R-UI-02 | In v2, the UI MUST offer GitHub-like views and management of issues, PRs (with diff and review), and the board, in both modes. | no |
| R-UI-03 | The UI MUST use only the service API (R-ARCH-03, R-ARCH-04); it holds no domain logic and no backend-specific code. | yes |
| R-UI-04 | The UI server MUST bind to localhost only by default. | yes |
| R-UI-05 | **v1 review UI.** `mint review` starts the local UI server and opens it in the browser. It lists PRs with a filter: needs human review (the default), does not need human review, and closed or merged. With the PRs that need a human it shows the questions agents asked on issues, and takes the answers. | yes |
| R-UI-06 | The v1 review UI MUST let a human review a PR the GitHub way: description, diff per revision and interdiff, review threads with anchored comments, and a verdict (approve, request changes, comment). Escalations show the agent's question and assessment (R-REV-09). | yes |
| R-UI-07 | In GitHub mode, `mint review` MAY open the PR on GitHub instead **(guess)**. | yes |

## 16. Evals and baselines

| ID | Requirement | Eval |
|----|-------------|------|
| R-EVAL-01 | Every component listed in `eval-rules.md` MUST have an eval suite in the repo. | yes |
| R-EVAL-02 | Each eval rule is one of: **code check** (deterministic), **LLM judge** (rubric-scored), or **both** (code gates first, judge scores the rest). | yes |
| R-EVAL-03 | Eval fixtures (sample repos, issues, tasks, PRs, recorded GitHub responses) MUST be committed and versioned. | yes |
| R-EVAL-04 | Baselines MUST be committed (score per rule per agent version) and changed only through a PR. | yes |
| R-EVAL-05 | LLM-judge rules MUST pin judge model, rubric version and prompt; results report mean and spread over N runs **(guess: N=5)**. | yes |
| R-EVAL-06 | Judges MUST themselves be checked against a small human-labelled set (judge agreement) before their scores gate a merge. | yes |
| R-EVAL-07 | Regression threshold: a rule fails the gate if its score drops more than the allowed tolerance below baseline **(guess: code checks 0 tolerance; judge rules −5 percentage points or outside 2σ of baseline)**. | yes |
| R-EVAL-08 | Eval suites MUST NOT call live GitHub; the GitHub backend is evaluated against recorded or faked `gh` responses. | yes |
| R-EVAL-09 | Evals prove that mint itself works. They live in and run only in mint's own repository: as part of its GitHub CI, or on the maintainer's machine when they call a real model, with the results committed (ADR 0013). They are never installed in or run against a managed project's repository, and are not a `mint` CLI command. | yes |
| R-EVAL-10 | An agent in an eval MUST NOT be able to read the expected results: not in this checkout of mint, and not in the maintainer's other folders. | yes |
| R-EVAL-11 | What agents did in their evals MUST be committed, and its scores MUST be computed again from it in CI. A change to what an agent is given, or to mint's code that starts it, needs a new run. | yes |

## 17. Interface (CLI)

The CLI is deliberately small: few commands, few parameters. Anything more
detailed is in the UI (§15).

| ID | Requirement | Eval |
|----|-------------|------|
| R-CLI-01 | The v1 CLI, `mint`, MUST offer exactly these commands: `init`, `add`, `label`, `run`, `status`, `review`. Config, trace, verify, migration, board and evals are not CLI commands. | yes |
| R-CLI-02 | Every command MUST support `--json` output for agents and scripts. | yes |
| R-CLI-03 | Errors MUST be actionable: say what failed and what to run next. Non-zero exit on failure. | yes |
| R-CLI-04 | Implementation language: Go (ADR 0003); a single static binary that also serves the UI. | no |
| R-CLI-05 | `mint init` creates `.mint/config.yaml`, `.mint/policy.yaml`, `.mint/labels.yaml` and `.mint/agents.yaml` (one reviewer, with its prompt in `.mint/reviewer.md`) with defaults, records the layout version (R-NF-05) and sets up the `refs/mint/*` refspecs. Run again on an older layout, it migrates it (R-NF-06). It also adds mint's log files (R-CLI-10) to the repository's root `.gitignore`, in a commit of their own, when they are not listed yet. | yes |
| R-CLI-06 | `mint add "<title>" [-f <file>]` creates an issue; the body comes from the file, or stdin when no file is given. It adds no labels. | yes |
| R-CLI-07 | `mint label` lists every open issue with its labels (unlabelled ones included) and the label options from `labels.yaml`. `mint label <id> <label> [--remove]` adds or removes one label. | yes |
| R-CLI-08 | `mint status` shows counts of issues (open, in progress, done) and PRs (open, awaiting human review, merged), what the factory is working on now, and when records were last synced (ADR 0009). Nothing more detailed. | yes |
| R-CLI-09 | `mint review` opens the review UI (R-UI-05). | yes |
| R-CLI-10 | mint and every tool built from it MUST log their activity with zerolog: each command run, its outcome and the main internal steps it passes; at `debug` also every git command mint runs, without its input or output. Logs are JSON lines appended to `mint.log` in the directory mint runs in (`mint.test.log` for tests), created if missing; they never go to stdout or stderr. The `MINT_LOG` environment variable sets the level (`debug`, `info`, `warn`, `error`, `off`; `info` when unset). An unknown level is a usage error. | yes |

## 17a. Factory run

| ID | Requirement | Eval |
|----|-------------|------|
| R-FAC-01 | `mint run` with no IDs selects every open issue labelled `factory`, and nothing else. `mint run <id>...` selects exactly the named issues, whatever their labels. Unknown or closed IDs are rejected before any work starts. | yes |
| R-FAC-02 | For each selected issue, the factory drives the issue through the agents (§14): author opens a PR, reviewer reviews, fixer addresses findings, mint lands approved PRs through the merge queue (§9). Escalated PRs wait for a human in the review UI; the run moves on to other issues. If the author needs a decision first, it asks in a comment on the issue, which then waits until a human comments or edits it. | yes |
| R-FAC-03 | A run is resumable: running again picks up where a previous run stopped, and never opens a second PR for an issue that already has an open one. Only one run at a time works in a clone. | yes |

## 18. Non-functional

| ID | Requirement | Eval |
|----|-------------|------|
| R-NF-01 | In local mode, listing PRs and tracing a commit through the service API SHOULD answer in < 1 s on a repo with 10k commits and 1k PRs. | yes |
| R-NF-02 | Local mode MUST NOT require network access except for git push/fetch and LLM calls by agents. | yes |
| R-NF-03 | Record formats and the service API MUST be versioned (`schema: 1`, API `v1`) with a migration path. | yes |
| R-NF-04 | Works on Linux and macOS; Windows SHOULD work. | no |
| R-NF-05 | The `.mint/` layout version MUST be stored in `.mint/config.yaml` (`layout: <n>`). Every command checks it first: a layout newer than the binary supports is refused with a message to upgrade mint; an older layout is refused with a message to run `mint init`. | yes |
| R-NF-06 | `mint init` on an older layout MUST migrate it one version at a time, each step as its own Conventional Commit, and leave all existing records readable. A failed step leaves the repository unchanged. | yes |

---

## Open questions

- **Q1. Local storage.** *Settled 2026-12-14:* one ref per PR and per issue
  (R-PR-06, ADR 0002).
- **Q2. Trailers.** *Settled in v0.3:* per-commit `Mint-PR`, `Mint-Revision`,
  `Reviewed-by`, plus `Mint-Agent` for agent-authored commits.
- **Q3. Do agent approvals ever count toward merge policy?** *Settled
  2026-12-18:* advisory by default; policy may make them count (R-POL-04).
- **Q4. Language.** *Settled 2026-12-14:* Go (R-CLI-04, ADR 0003).
- **Q5. Which agents are in v1?** *Settled 2026-12-30:* the split into author,
  reviewer and fixer agents stays (R-AGT-01).
- **Q6. Switch-over.** *Partly settled 2026-12-14:* switching is a config
  edit, no command in v1, formats must keep a later move possible both ways
  (R-MODE-05). Still open: is choosing the backend per domain (R-MODE-03)
  wanted, or one mode for everything?
- **Q7. Reviews in GitHub mode.** Should mint also commit a copy of GitHub
  reviews into the repo (so traceability survives leaving GitHub), or are the
  per-commit trailers enough? Draft: trailers only.
- **Q8. Escalation triggers.** *Settled 2026-12-18:* all four triggers of
  R-REV-08 stay; defaults in R-REV-11 and R-POL-04.
- **Q9. Checks in the merge queue.** Must required checks re-run on every
  rebased result, or only when the target moved since the checks ran?
- **Q10. Spotting architecture changes.** How does mint decide a PR is
  architectural: reviewer judgement only, path hints in policy, or an
  explicit label the author sets?
- **Q11. Humans and ADRs.** *Settled 2026-12-14:* two agreeing architect
  agents suffice; a human steps in only on disagreement or a critical area
  (R-ADR-12, R-ADR-16). Bootstrap: R-ADR-15.
