# 2. Store local PR and issue records in dedicated refs

Date: 2026-12-14

## Status

Accepted

## Context

- Local mode keeps all state in git, readable with plain git (R-CORE-01, R-CORE-03).
- Many writers, including agents, update PRs at once, often from offline clones.
- One metadata branch makes unrelated writes race: pushes get rejected and must fetch, rebase and retry.
- Git notes are not pushed by default and merge poorly.

## Decision

- Each PR is its own ref, `refs/mint/pr/<id>`, pointing at an append-only commit chain of plain-file records.
- Each issue is stored the same way under `refs/mint/issue/<id>`.
- mint configures fetch and push refspecs for `refs/mint/*`.

## Consequences

- Writes to different PRs never block each other.
- One PR can be fetched, read, archived or pruned on its own.
- A plain `git clone` does not fetch records until the refspec is set.
- No single branch to browse; list PRs with `git for-each-ref refs/mint/pr`.
- Concurrent edits to the same PR can still conflict (R-PR-07).
