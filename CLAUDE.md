# CLAUDE.md

Guidance for Claude (and other coding agents) working in this repository.

## Project

mint is a lightweight software factory anchored in git: issues, pull
requests, reviews and a project board, kept either fully offline in the
repository (local mode) or on GitHub (GitHub mode), chosen by a config file
in the repo. The spec lives in `docs/spec/`:

- `docs/spec/requirements.md`: requirements, with stable IDs (`R-...`).
- `docs/spec/eval-rules.md`: eval rules (`E-...`) per component, each tagged
  code check, LLM judge, or both.

When you change behaviour, keep both files in step: cite the requirement IDs
you implement, and add or update the eval rules that cover them.

## Commits: Conventional Commits, always

Every git commit in this project's repositories MUST follow
[Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/).
This applies to people, agents and every commit mint lands (rebased or
squash-rebased) alike.

Format:

```
<type>(<optional scope>)!: <description>

<optional body>

<optional footer(s)>
```

- **type**, one of: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`,
  `test`, `build`, `ci`, `chore`, `revert`.
- **scope**: optional, lowercase, names the area touched (e.g. `pr`,
  `review`, `merge`, `cli`, `agent`, `eval`, `spec`).
- **description**: imperative mood, lowercase start, no trailing period,
  at most 72 characters for the whole header.
- **breaking changes**: add `!` after the type/scope and a
  `BREAKING CHANGE: <what and how to migrate>` footer.
- **footers**: git trailers such as `Refs:`, `Reviewed-by:`, `Mint-PR:`,
  `Co-Authored-By:` go in the footer block, one per line.

Examples:

```
feat(pr): add revision history on source branch push
fix(merge): keep Reviewed-by trailers on squash-rebase
docs(spec): outline requirements and eval rules
refactor(review)!: store anchors as commit + path + line range

BREAKING CHANGE: review schema 1 records must be migrated with `mint migrate`.
```

Do not commit with a non-conforming message, and do not use `--no-verify`
to get around a commit-message hook.

## Architecture decision records

Any change that adds, removes or restructures mint's software architecture
MUST be backed by an architecture decision record (ADR), added in its own
PR that holds nothing but that ADR (see R-ADR-01 to R-ADR-16, and "One ADR
per PR" below). ADRs live in `docs/adr/NNNN-kebab-title.md` and use
Michael Nygard's format: a numbered title, then **Status**, **Context**,
**Decision** and **Consequences**. Once accepted, an ADR is not edited
except for its Status line; a changed decision gets a new ADR that
supersedes the old one. Only architecture decisions get ADRs for now.

Keep ADRs short and precise:

- Write only what the decision needs: plain, to-the-point sentences or
  bullets. No elaborate background, no mannered prose.
- Add a diagram only when it is truly necessary to understand the
  decision. Diagrams are always written in Mermaid (a fenced `mermaid`
  block), never as images.

Who decides (R-ADR-09 to R-ADR-16):

- Only the orchestration agent (the top-ranked agent) may propose an ADR,
  or propose to retire one.
- An ADR, or its retirement, is approved only when two distinct architect
  agents both approve it. No single agent can make the decision. Two
  agreeing architects need no human, unless a critical area is touched;
  if they disagree, a human decides.
- These rules apply to every software project mint manages and builds, and
  to mint itself. mint's own ADRs always stay in this repository's
  `docs/adr/`; a managed project's ADRs stay in that project's repository.
- mint's ADRs govern mint's codebase only. They do not apply to any project
  mint manages; those are distinct projects with their own ADRs.
- **Until mint's orchestration and architect agents exist**, a human
  maintainer proposes and approves mint's ADRs (R-ADR-15). Coding agents,
  including Claude, do not write an ADR on their own: draft one only when the
  maintainer asks, and never mark one Accepted.

## How we build

- **Small PRs.** One feature per PR, touching only as much code and as many
  files as can be reviewed in 5 to 10 minutes, and cheap to reject or
  change. Split a milestone into several such PRs;
  each one has its own tests, cites its requirement and eval IDs, and keeps
  CI green on its own.
- **Test first.** Work with a TDD mindset: write or extend a failing test
  that states the behaviour, then make it pass, then tidy up.
- **Easy to understand and change.** Prefer plain, obvious code over clever
  code: clear names, small functions, no speculative abstractions. Leave
  the code easier to change than you found it.
- **One ADR per PR, and nothing else.** Add ADRs one at a time. A PR that
  adds an ADR contains only that ADR: no code, no other docs, no second ADR.
- **Constructive reviews, no style opinions.** Whenever mint reviews its own
  PRs (for example with reviewer agents), a review gives constructive
  feedback on what the change does. It holds no opinions on style.
- **No broken windows.** Don't leave bad code, a failing or flaky test, a
  warning, dead code or an outdated doc behind. Fix it when you find it, or,
  if it is out of scope, record it as an issue right away so it is not
  forgotten.

## Working rules

- Do not add a new programming language or tech stack without the
  maintainer's confirmation first. Suggesting options is fine. Go
  libraries may be added without confirmation.
- Never rewrite history on shared branches (no force-push to `main` or to
  mint record refs). Target branches only move fast-forward.
- Never skip, delete or weaken tests or eval checks to make something pass.
- Keep mint state readable with plain `git` (see R-CORE-03).
- The `Build and test` CI check (`.github/workflows/ci.yml`) must pass before
  a PR merges into `main`. If you add Go-relevant files outside `*.go`,
  `go.mod` and `go.sum` (for example `testdata/`), extend the workflow's
  change pattern so they trigger the build.
- Keep the domain model diagram in
  [`docs/architecture/domain-model.md`](docs/architecture/domain-model.md)
  up to date: any change to the CLI, the service API or the core domain
  (entities, states, verdicts, record types, commands or their rules) updates
  it in the same PR.
