[![CI](https://github.com/lasselundstenjensen/mint/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/lasselundstenjensen/mint/actions/workflows/ci.yml)

# mint

Software Factory: git-native pull requests and reviews. mint keeps PRs and
their reviews in the repository itself, so review history works offline and
without GitHub. See [`docs/spec/requirements.md`](docs/spec/requirements.md)
for what mint will become and [`docs/adr/`](docs/adr/) for decisions made.

## Status

Skeleton. The local backend supports opening PRs, recording revisions and
reviewing them. Landing, policy, issues, the board, the GitHub backend and
agents are not built yet.

## Build and test

Needs Go 1.27.5 or later and git.

```sh
go build -o mint ./cmd/mint
go test ./...
```

CI (`.github/workflows/ci.yml`) runs the same build and tests on every push
to `main` and every pull request. It skips them when no Go file, `go.mod`,
`go.sum` or the workflow itself changed, but the `Build and test` check
still reports, so docs-only PRs stay mergeable while it is a required check.

## Try the review loop

```sh
mint init                                   # fetch and push refs/mint/* with your remotes
git switch -c feat/greet && git commit ...
mint pr open -t "feat: greet" -m "Says hello."
mint pr list
mint review <id> --request-changes -m "Say goodbye too."   # as another user
git commit ... && mint pr update <id>       # records revision 2; old verdicts stop counting
mint review <id> --approve                  # as another user
mint pr show <id>
```

`<id>` is the full PR ID or any unique prefix or suffix; `mint pr list`
shows the last 8 characters. Every command takes `--json`, `-C DIR` and
`--agent NAME`.

## Layout

| Path | Layer (R-ARCH-01) |
|------|-------------------|
| `internal/core` | domain model and rules; no backend or front-end imports |
| `internal/backend/local` | git backend: records under `refs/mint/pr/<id>` |
| `internal/api` | service API shared by the CLI, agents and the v2 UI |
| `cmd/mint` | CLI; imports only `internal/api` |

`internal/arch_test.go` enforces these import rules. The domain model is
drawn in [`docs/architecture/domain-model.md`](docs/architecture/domain-model.md).

## How records are stored

Each PR is a ref, `refs/mint/pr/<id>` (ADR 0002), pointing at an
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

A record looks like this (`schema: 1`):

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

Types so far: `pr.opened` (with `opened` and `revision`), `pr.revised`
(with `revision`) and `review.submitted` (with `review`).
