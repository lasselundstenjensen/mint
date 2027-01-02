[![CI](https://github.com/lasselundstenjensen/mint/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/lasselundstenjensen/mint/actions/workflows/ci.yml)

# mint

Software Factory: git-native pull requests and reviews. mint keeps PRs and
their reviews in the repository itself, so review history works offline and
without GitHub. See [`docs/spec/requirements.md`](docs/spec/requirements.md)
for what mint will become and [`docs/adr/`](docs/adr/) for decisions made.

New to the terms? [`docs/terminology.md`](docs/terminology.md) explains words
such as *land*, *revision* and *escalation*.

## Status

Milestones M1 to M5 of [`docs/plan.md`](docs/plan.md) are built, and most of M6 to M9. `mint init` sets up
`.mint/` and the record refspecs. Issues work end to end (`mint add`,
`mint label`, `mint status`, M2). The service API (local backend) opens,
revises, reviews (with line comments), closes and reopens PRs, shows
diffs and interdiffs, and syncs records between clones (M3). It applies
the merge policy and escalations (M4), and lands approved PRs with
pre-land checks (M5). `mint review` lists the PRs in the browser and takes
reviews (M6). `mint run` takes issues through author, review, fix and landing
(M7). Its agents run with Claude Code, which you install and sign in to
yourself: the reviewer (M8), the author, which solves an issue and opens a
PR, and the fixer, which answers requested changes and resolves conflicts
(M9). The GitHub backend is not built yet.

## Build and test

Needs Go 1.27.5 or later and git.

```sh
go build -o mint ./cmd/mint
go test ./...
```

CI (`.github/workflows/ci.yml`) runs the same build and tests on every push
to `main` and every pull request. It skips them when no Go file, `go.mod`,
`go.sum`, the workflow, `docs/spec/`, `docs/adr/`, `schema/` or a
`testdata` folder changed, but the `Build and test` check still reports, so
other docs-only PRs stay mergeable while it is a required check.

## Evals

Code-check eval rules (`docs/spec/eval-rules.md`) are Go tests tagged with
their rule IDs, `eval.Rule(t, "E-CLI-03")` (ADR 0004). `go test ./...` runs
them all; `go test -run TestSpecCoverage -v ./internal/eval` checks the
spec and lists which rules have a check. CI writes the same list to the
job summary.

Evals that call a real model run on your own machine, with Claude Code
signed in (ADR 0013). They cost money and take a while. After changing the
default reviewer, author or fixer agent, or the cases, run its evals and
commit what they write: `work.json`, what the agent did, and `results.json`,
its scores:

```
MINT_MODEL_EVALS=1 go test -run TestModel -v -timeout 3h ./internal/eval/reviewer
MINT_MODEL_EVALS=1 go test -run TestModel -v -timeout 3h ./internal/eval/author
MINT_MODEL_EVALS=1 go test -run TestModel -v -timeout 3h ./internal/eval/fixer
```

The agents in these evals cannot read your home folder or this checkout,
which holds the expected results. Each run first has an agent try, and stops
if it can. Transcripts of what they did stay in `.git/mint/evals/`.

CI computes the scores again from `work.json`. After a change to the scoring
or to an expected result, no agent has to run: write the scores with
`MINT_WRITE_SCORES=1 go test -run TestResults ./internal/eval/...`.

Cases with `hard: true` in their `answer.yaml` are scored apart, such as
`E-AUT-01 hard`, with pass marks of their own in `baseline.json`. Small
invented cases are rarely hard for today's models, so hard cases come from
real work: when an agent makes a mistake in a project, make a case of it.

Set `MINT_EVAL_CASES` to the full path of another folder to take the cases,
and the project they are about, from there. `internal/eval/folder.go` shows
its layout.

## Commands

```sh
mint init      # set up or migrate .mint/ and fetch/push refs/mint/*
mint add "TITLE" [-f FILE]     # add an issue; body from FILE or stdin
mint label                     # open issues with their labels, and label options
mint label ID LABEL [--remove] # add or remove one label (from .mint/labels.yaml)
mint run [ID...]               # run the factory on these issues, or on all labelled factory
mint status    # counts of issues and PRs
mint review    # open the review UI in the browser, until Ctrl-C
```

Every command takes `--json` and `-C DIR`, and checks the `.mint/` layout
first: run `mint init` to set it up or migrate it.

The agents of `mint run` reach their model through Claude Code. Any setup
that works for `claude` on your machine works for mint, without an entry in
`.mint/`:

| Setup | What to do |
|---|---|
| Claude subscription | start `claude` once and sign in |
| Anthropic API key | set `ANTHROPIC_API_KEY` |
| gateway, such as OpenRouter or your company's own | set `ANTHROPIC_BASE_URL`, and the key as `ANTHROPIC_AUTH_TOKEN` (bearer token) or `ANTHROPIC_API_KEY` (`x-api-key` header) |

Set these in your shell, or under `env` in `~/.claude/settings.json`. For
OpenRouter, the address is `https://openrouter.ai/api`, and
`ANTHROPIC_API_KEY` has to be set but empty. The endpoint must speak
Anthropic's API or that of a cloud provider; see
[Connect Claude Code to an LLM gateway](https://code.claude.com/docs/en/llm-gateway-connect).

If your gateway has other names for the models in `.mint/agents.yaml`, map
them in `~/.claude/settings.json`, so that the file works for everyone:

```json
{ "modelOverrides": { "claude-opus-5-6": "anthropic/claude-opus-5.6" } }
```

Agents don't get your personal Claude Code setup: your `CLAUDE.md`, rules,
plugins, hooks and MCP servers are left out, so that they work the same for
everyone.

mint itself never reads, stores or logs a key (ADR 0012), and the commands
that an agent runs cannot see it.

`mint review` and `mint status` share issues, PRs and reviews with other
clones by themselves, through the remote `origin` or the only one there is
(ADR 0009). Branches are never pushed; without the remote, work goes on.

mint logs what it does with [zerolog](https://github.com/rs/zerolog), as JSON
lines appended to `mint.log` in the directory it runs in (tests use
`mint.test.log`). Set `MINT_LOG` to `debug`, `warn`, `error` or `off` to
change the level from the default `info`. `mint init` adds both files to
the repository's `.gitignore`.

## Layout

| Path | Layer (R-ARCH-01) |
|------|-------------------|
| `internal/core` | domain model and rules; no backend or front-end imports |
| `internal/backend/local` | git backend: records under `refs/mint/pr/<id>` |
| `internal/config`, `internal/workspace` | `.mint/` files: parsing, defaults, layout migrations (ADR 0005) |
| `internal/runner` | runs an agent as a Claude Code process, with its limits and sandbox (ADR 0012) |
| `internal/api` | service API shared by the CLI, agents and the v2 UI |
| `cmd/mint` | CLI; imports only `internal/api` |
| `internal/eval` | eval harness, with LLM judges that grade agents, imported only by tests (ADR 0004) |
| `internal/eval/reviewer` | evals of the reviewer agent: small PRs with a known right answer (ADR 0013) |
| `internal/eval/author` | evals of the author agent: small issues with hidden tests (ADR 0013) |
| `internal/eval/fixer` | evals of the fixer agent: reviews to answer, with hidden tests (ADR 0013) |
| `schema/` | JSON Schemas for records, `--json` output and what agents answer |

`internal/arch_test.go` enforces these import rules. The domain model is
drawn in [`docs/architecture/domain-model.md`](docs/architecture/domain-model.md).

## How records are stored

Each PR is a ref, `refs/mint/pr/<id>`, and each issue
`refs/mint/issue/<id>` (ADR 0002), pointing at an
append-only chain of commits. Every commit adds one JSON file,
`records/<record-id>.json`, and never changes an existing one. IDs are
ULIDs, so records sort by creation time and clones never collide. A PR's
state is derived by replaying its records; the same list is its timeline.

Read them with plain git:

```sh
git for-each-ref refs/mint/pr
git log refs/mint/pr/<id>
git show refs/mint/pr/<id>:records/<record-id>.json
```

A record looks like this (`schema: 1`, described by
[`schema/record.schema.json`](schema/record.schema.json); the GitHub
mapping is in [`docs/architecture/github-mapping.md`](docs/architecture/github-mapping.md)):

```json
{
  "schema": 1,
  "id": "01M9TJY2A7...",
  "pr": "01M9TJY1ZS...",
  "type": "review.submitted",
  "at": "2026-12-14T15:32:10Z",
  "actor": { "name": "Bob", "email": "bob@example.com", "kind": "human" },
  "review": { "revision": 1, "head": "e02016f3...", "verdict": "request-changes", "body": "Needs a test." }
}
```

PR record types: `pr.opened` (with `opened` and `revision`), `pr.revised`
(with `revision`), `pr.closed`, `pr.reopened`, `pr.ready`, `pr.drafted`,
`review.submitted` (with `review`, optionally with line `comments`) and
`review.amended` (with `amend`).

When two clones changed the same item, plain `git fetch` reports the mint
ref as rejected (non-fast-forward). `Service.Sync` merges them: every
record is its own file, so the merge commit holds the union of both sides. Issue records
carry `issue` instead of `pr`: `issue.opened`, `issue.edited`,
`issue.labelled`, `issue.unlabelled`, `issue.assigned`, `issue.unassigned`,
`issue.commented`, `issue.closed`, `issue.reopened` and `issue.linked`.
