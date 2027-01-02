# mint: implementation plan (draft v0.9)

Draft, 2026-12-14. Built on spec v0.8 (`docs/spec/`) and the merged Go
skeleton. Each milestone ships with its code-check eval rules green in
mint's GitHub CI and the domain model diagram updated. Milestones marked
**ADR** add architecture and need an ADR that the maintainer proposes and approves
(R-ADR-15).

Status (2027-01-02): M1 to M9 are built, except what "Still open" lists.

A milestone may land as several small PRs; it is done when all of them
have merged and its eval rules are green. Once M11 is done, mint
develops itself through its own factory, reviews, checks and landing
(dogfooding).

v1 CLI (R-CLI-01): `init`, `add`, `label`, `run`, `status`, `review`.
Everything else is service API, used by agents and the UI.

## Order and dependencies

```mermaid
flowchart LR
    M1[M1 Foundation] --> M2[M2 Issues + labels]
    M1 --> M3[M3 PR core]
    M3 --> M4[M4 Policy + escalation]
    M4 --> M5[M5 Checks + landing]
    M5 --> M6[M6 HTTP API + review UI]
    M2 --> M7[M7 Factory run loop]
    M5 --> M7
    M7 --> M8[M8 Agent runtime + reviewer]
    M8 --> M9[M9 Author + fixer]
    M9 --> M10[M10 Orchestration + architects]
    M6 --> M11[M11 GitHub backend]
    M7 --> M11
    M6 --> V2[v2 Full UI]
    M10 --> M12[M12 Factory overview in mint review]
    M6 --> M12
```

M2 runs alongside M3 to M5. M6 runs alongside M7 to M10.

## Milestones

### M1. Foundation **ADR** (eval harness in CI)
- **Delivers:** eval harness in mint's repo (code rules as Go tests tagged
  with E-IDs), run by mint's GitHub CI on every PR, with spec coverage
  check; `mint init` writing `.mint/config.yaml` (`layout: 1`),
  `policy.yaml`, `labels.yaml`; layout check and step-wise migration
  framework; CLI cut to the six commands (current `pr`/`review` commands
  move behind the API); a written local-to-GitHub mapping of every record
  type, so formats stay compatible from day one.
- **Closes:** R-CLI-01/02/03/05, R-NF-03/05/06, R-EVAL-01..03/09,
  R-ADR-02/03/08 (lint) · E-CLI-01..04, E-NF-02, E-HAR-01/04/06,
  E-CORE-01..05, E-ARCH-01/02, E-ADR-01.
- **Decided:** config is YAML; code rules are Go tests tagged with E-IDs.
- **Decided:** YAML via `go.yaml.in/yaml/v3` (approved 2026-12-14).
- **Blocks on:** nothing.

### M2. Issues, labels, status
- **Delivers:** issue refs, `mint add`, `mint label`, `mint status`,
  timelines, issue/PR links.
- **Closes:** R-ISS-01..06, R-CLI-06..08 · E-ISS-02/03, E-CLI-05,
  E-CORE-06/07.
- **Decided:** the default label set is only `factory`; projects add
  their own in `labels.yaml` (open: confirm, see below).

### M3. PR core (API only)
- **Delivers:** close, diff and interdiff, anchored comments with outdated
  marking, review invalidation on a new revision, `refs/mint/*` sync and
  concurrent edits.
- **Closes:** R-PR-03/05/07, R-REV-02..04 · E-PR-01..03, E-REV-01/02,
  E-REC-01, E-CORE-08.
- **Decided:** concurrent edits from two clones are merged by the union of
  their record sets in a merge commit; a record that differs on both sides
  is a conflict (built in M3 as the API call `Sync`).

### M4. Policy and escalation
- **Delivers:** policy loading, default policy, policy read at the PR's
  base, critical areas and owners, escalation records, human-only
  resolution.
- **Closes:** R-MODE-02/04/06, R-POL-01..04, R-REV-08..11 ·
  E-MODE-01/03, E-POL-01/02, E-REV-03..05.
- **Layout bump:** config parsing is strict (unknown keys are rejected,
  R-MODE-06), so an older mint refuses new keys. The new `policy.yaml`
  fields (critical areas, owners, confidence threshold, architecture path
  hints) therefore ship as `.mint/` layout 2 with a migration step from
  layout 1 and a layout-1 fixture (R-NF-05, R-NF-06, E-NF-02). The same
  applies to every later milestone that adds config keys.
- **Decided (2026-12-18):** Q3 and Q8, see R-REV-08, R-REV-11 and
  R-POL-04.

### M5. Checks and landing **ADR** (merge queue)
- **Delivers:** check records; serial merge queue; fast-forward-only
  rebase and squash-rebase; trailers; patch-equivalence; conflicts back to
  the author; landing record; trace and verify as API calls; ADR numbering
  at landing; `Closes` closes issues.
- **Decided (2026-12-22):** mint does not land its own PRs yet; that
  starts after M11 (cross-cutting answer 1).
- **Closes:** R-CHK-01/02, R-MRG-01..10, R-CORE-04, R-ADR-04/05,
  R-ISS-03 · E-CHK-01, E-MRG-01..09, E-ADR-02/03, E-ISS-01, E-NF-01.
- **Fast reads (E-NF-01):** listing and status read every record ref one
  at a time today; 2 000 items take seconds. Add a batched read (one
  `git cat-file --batch` over all refs) or a derived cache, with a
  benchmark on the 1k-PR fixture, before E-NF-01 can pass.
- **Sync front-end and ADR:** `Sync` (M3) has no CLI entry, and the v1 CLI
  has no room for one (R-CLI-01). Decide where it runs (automatically in
  `mint run`, `mint review` and `mint status`, or in `mint init`), and
  record the union-merge design (merge commits on record refs,
  `refs/mint-sync/<remote>/`) in an ADR that extends ADR 0002.
- **Blocks on:** Q9 (re-run checks on every rebase?); does mint run checks
  or only record them; queue lock as a compare-and-swap ref; who writes the
  squash message; mint committer identity; does landing push the target?

### M6. HTTP API and review UI **ADR**
- **Delivers:** localhost HTTP/JSON API with OpenAPI schema and change
  events; `mint review` opening an HTMX review UI: PR list with the three
  filters, diff, interdiff, threads, verdicts, escalation questions.
- **Decided (2026-12-22):** mint's own PRs are not reviewed in
  `mint review` yet; self-review waits until after M11 (cross-cutting
  answer 1).
- **Closes:** R-ARCH-04/05/08, R-UI-03..06, R-CLI-09 · E-API-02..04,
  E-UI-01..03.
- **Review threads:** M3 anchors line comments and marks them outdated,
  but has no replies or resolving. Add reply and resolve records (new
  record types, schema and GitHub mapping updated) so the UI can show
  GitHub-style threads (R-ARCH-04, R-UI-06).
- **Blocks on:** events over SSE (fits HTMX)? OpenAPI generated from code
  or hand-written?

### M7. Factory run loop
- **Delivers:** `mint run [<id>...]`, selection, resumable runs, the
  author → review → fix → land pipeline with scripted fake agents, so the
  loop is proven before any LLM is involved.
- **Closes:** R-FAC-01..03 · E-FAC-01..03.
- **Blocks on:** does `run` stay in the foreground until done, or start a
  background worker that `status` reports on? One issue at a time or in
  parallel?

### M8. Agent runtime and reviewer agent **ADR**
- **Delivers:** agent runner on the API with attribution and run logs;
  LLM judges in the harness (pinned model, N runs, κ check); baselines and
  the merge gate; reviewer agent with escalation.
- **Closes:** R-AGT-02/03/06/08..13, R-REV-05/07/08, R-EVAL-04..07 ·
  E-AGT-01..09, E-REVA-01..11, E-JDG-01..03, E-HAR-02/05.
- **Agent identity:** agents now act with the human's git name and email
  plus `kind: agent`, so self-approval checks (by email) and per-reviewer
  verdicts cannot tell an agent from the person who runs it. Give each
  agent its own stable identity (name and email) and record who runs it,
  and update self-approval to compare identities (R-CORE-05, R-POL-04).
- **Moved to after M9** (2026-12-30): the rubrics and the κ check of the
  judges, and with them the judge half of E-REVA-01/02/04..06/08/10/11 and
  E-JDG-01..03. The human labels (≥ 20 per judge) come from real reviews
  then, which say more than made-up ones.

### M9. Author and fixer agents
- **Delivers:** real author and fixer agents plugged into `mint run`.
- **Closes:** R-AGT-04/05/07 · E-AUT-01..08, E-FIX-01..05.
- **Needs:** task fixtures with hidden acceptance tests. Rules that only a
  judge can score wait for the judges (see M8).
- **Decided** (2027-01-01): agents in evals cannot read the expected results.
  A second set of cases is kept outside this repository, away from those who
  write the agents' prompts.
- **Decided** (2027-01-02): hard cases come from mistakes that agents make in
  real work. Small invented ones are too easy for today's models.

### Still open in M5, M8 and M9
- ADR numbering at landing: E-ADR-02/03.
- The judges and their human labels (see M8).
- Code checks that no test covers in full yet: E-AGT-02 (who did it is on every record),
  E-AGT-06 (no secrets in an agent's work), E-AUT-04 (the PR's description),
  E-REVA-07 (the same verdict in 4 of 5 runs), E-MODE-01.
- Agents' commands can read credential files on Linux (issue 145).
- How CI learns the scores of the cases outside this repository.

### M10. Orchestration and architect agents
- **Delivers:** orchestration agent driving `mint run` and proposing ADRs;
  two independent architect agents; ends the R-ADR-15 bootstrap.
- **Closes:** R-AGT-01, R-ADR-01/06/07/09..14/16 · E-ORC-01,
  E-ARC-01..03, E-ADR-04..06.
- **Blocks on:** Q10 (spotting architectural PRs); the orchestration
  agent's coordination scope.

### M11. GitHub backend **ADR**
- **Delivers:** backend via `gh` with recorded fakes, object mapping,
  stale-cache reads, paging, landing via push + fast-forward, escalation as
  review request + label, board as Project v2, backend contract suite on
  both backends, `mint review` opening GitHub.
- **Closes:** R-MODE-01/03/05, R-GH-01..04, R-MRG-11, R-BRD-04, R-REV-12,
  R-UI-07, R-ARCH-06/07, R-CORE-08, R-EVAL-08 · E-GH-01..07, E-MODE-02/04,
  E-ARCH-03/04, E-HAR-03, every `all` rule on `github`.
- **Email to login:** assignees and actors are emails locally and logins
  on GitHub. Define the mapping (config table or `gh` lookup) and how a
  missing mapping fails (`docs/architecture/github-mapping.md`).
- **Blocks on:** Q6 (per-domain backends?), Q7 (copy GitHub reviews into
  the repo?), a sandbox GitHub repo to confirm R-MRG-11.

### M12. Factory overview page
- **Delivers:** an on-demand HTML/HTMX page, opened against any
  repository that uses mint, showing the factory's state at a glance:
  open work (issues and PRs in progress, factory runs), what needs
  attention (open escalations, refused landings, failing checks, stale
  landing locks) and done work (landed PRs, closed issues). Read-only,
  built on the M6 API.
- **Why last:** it shows what M7 to M10 produce (runs, agents,
  escalations), so it is most useful once those exist.
- **Decided:** it is a view inside `mint review`, not its own command
  (maintainer, 2026-12-22). Requirement and eval IDs get added to the
  spec when the package starts.

### v2. Full UI
- Issues, board and traceability views on the M6 API. R-UI-01/02.
- **Local board:** the configured columns, the records of moves between
  them, their API and the page, built together (R-BRD-01..03, E-BRD-01).
  E-API-01 gets its tag then, since it asks for the board. The GitHub
  Projects board of M11 (R-BRD-04) maps this one, so if M11 comes first,
  that part of it waits for v2.

## Stack rule

No new language or tech stack without the maintainer's confirmation
(CLAUDE.md); Go libraries are fine. Approved: Go, `go.yaml.in/yaml/v3`.
To confirm later: HTMX vendored into the binary (M6).

## Cross-cutting questions

Answered by the maintainer, 2026-12-14.

1. When should mint review and land its own PRs through mint? **After
   M11**, once the reviewer agent is ready as planned (decided
   2026-12-22; it was "once M5 and M6 are done"). Until then mint's PRs
   are reviewed and merged on GitHub as now.
2. One PR per milestone, or several small PRs? **Several small PRs.** A
   milestone may be split into as many small PRs as fit; each keeps CI
   green and cites the requirement and eval IDs it covers.

## Open spec questions from M1 to M3

1. **No `.mint/config.yaml`.** R-MODE-02 says mint then uses `local`;
   R-NF-05 says every command checks the layout first. M1 refuses every
   command except `mint init` ("run mint init"). Keep that and reword
   R-MODE-02, or run on defaults? (`docs/spec/TODO.md`)
2. **Default labels.** Keep only `factory` by default (M2), or ship more?

## Changes in v0.9

- The local board (R-BRD-01..03) was in no milestone; it is now part of
  v2, so E-API-01 closes there instead of in M6.
- Status brought up to date, with what M5 and M6 still lack.

## Changes in v0.8

- mint reviews and lands its own PRs only after M11, not after M5 and
  M6 (maintainer, 2026-12-22). The milestone order is unchanged.

## Changes in v0.7

- M12: factory overview page, asked for by the maintainer on PR 31
  (2026-12-22); a view inside `mint review`.

## Changes in v0.6

Folded in after M1 to M3 (2026-12-15):

- M4: new policy keys mean a `.mint/` layout bump with a migration step.
- M5: batched or cached reads for E-NF-01; a front-end and an ADR for sync.
- M6: reply and resolve records for review threads.
- M8: a separate identity for each agent.
- M11: an email-to-login mapping.
- M2 and M3 open questions recorded as decided; two spec questions listed
  above.
