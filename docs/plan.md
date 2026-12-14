# mint: implementation plan (draft v0.5)

Draft, 2026-12-14. Built on spec v0.8 (`docs/spec/`) and the merged Go
skeleton. Each milestone ships with its code-check eval rules green in
mint's GitHub CI and the domain model diagram updated. Milestones marked
**ADR** add architecture and need an ADR that the maintainer proposes and approves
(R-ADR-15).

A milestone may land as several small PRs; it is done when all of them
have merged and its eval rules are green. Once M5 and M6 are done, mint
develops itself through its own factory, checks and landing (dogfooding).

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
- **Blocks on:** default label set beyond `factory`?

### M3. PR core (API only)
- **Delivers:** close, diff and interdiff, anchored comments with outdated
  marking, review invalidation on a new revision, `refs/mint/*` sync and
  concurrent edits.
- **Closes:** R-PR-03/05/07, R-REV-02..04 · E-PR-01..03, E-REV-01/02,
  E-REC-01, E-CORE-08.
- **Blocks on:** concurrent edits from two clones: union the record sets
  (records are unique files, so safe) or refuse?

### M4. Policy and escalation
- **Delivers:** policy loading, default policy, policy read at the PR's
  base, critical areas and owners, escalation records, human-only
  resolution.
- **Closes:** R-MODE-02/04/06, R-POL-01..04, R-REV-08..11 ·
  E-MODE-01/03, E-POL-01/02, E-REV-03..05.
- **Blocks on:** Q3 (do agent approvals count), Q8 (triggers, default
  critical areas, confidence threshold, default owners).

### M5. Checks and landing **ADR** (merge queue)
- **Delivers:** check records; serial merge queue; fast-forward-only
  rebase and squash-rebase; trailers; patch-equivalence; conflicts back to
  the author; landing record; trace and verify as API calls; ADR numbering
  at landing; `Closes` closes issues.
- **Decided:** with M6, this is where mint starts landing its own PRs
  through its own checks and merge queue (cross-cutting answer 1).
- **Closes:** R-CHK-01/02, R-MRG-01..10, R-CORE-04, R-ADR-04/05,
  R-ISS-03 · E-CHK-01, E-MRG-01..09, E-ADR-02/03, E-ISS-01, E-NF-01.
- **Blocks on:** Q9 (re-run checks on every rebase?); does mint run checks
  or only record them; queue lock as a compare-and-swap ref; who writes the
  squash message; mint committer identity; does landing push the target?

### M6. HTTP API and review UI **ADR**
- **Delivers:** localhost HTTP/JSON API with OpenAPI schema and change
  events; `mint review` opening an HTMX review UI: PR list with the three
  filters, diff, interdiff, threads, verdicts, escalation questions.
- **Decided:** once M5 and M6 are done, mint's own PRs are reviewed in
  `mint review` and landed by mint; later milestones (M7 onward) are built
  this way (cross-cutting answer 1).
- **Closes:** R-ARCH-04/05/08, R-UI-03..06, R-CLI-09 · E-API-01..04,
  E-UI-01..03.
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
- **Blocks on:** LLM provider and models for agents and judges; how API
  keys reach `mint run` locally and mint's CI; who labels the ≥ 20-case
  human set per judge.

### M9. Author and fixer agents
- **Delivers:** real author and fixer agents plugged into `mint run`.
- **Closes:** R-AGT-04/05/07 · E-AUT-01..07, E-FIX-01..05.
- **Blocks on:** Q5 (agent split); task fixtures with hidden acceptance
  tests.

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
- **Blocks on:** Q6 (per-domain backends?), Q7 (copy GitHub reviews into
  the repo?), a sandbox GitHub repo to confirm R-MRG-11.

### v2. Full UI
- Issues, board and traceability views on the M6 API. R-UI-01/02.

## Stack rule

No new language or tech stack without the maintainer's confirmation
(CLAUDE.md); Go libraries are fine. Approved: Go, `go.yaml.in/yaml/v3`.
To confirm later: HTMX vendored into the binary (M6).

## Cross-cutting questions

Answered by the maintainer, 2026-12-14.

1. Once M5 and M6 are done, should mint land its own PRs through mint?
   **Yes.** From then on mint develops itself through its own factory,
   checks and landing (see M5, M6). As each later milestone lands (M7
   factory loop, M8 to M10 agents), mint's own development uses it too.
2. One PR per milestone, or several small PRs? **Several small PRs.** A
   milestone may be split into as many small PRs as fit; each keeps CI
   green and cites the requirement and eval IDs it covers.
