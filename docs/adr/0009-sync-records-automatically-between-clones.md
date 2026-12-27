# 9. Sync records automatically between clones

Date: 2026-12-27

## Status

Proposed

## Context

- This extends ADR 0002, which stores each PR and issue in its own ref
  under `refs/mint/`. It does not say when clones exchange those refs.
- `Service.Sync` fetches, merges and pushes the records (R-PR-07), but
  nothing calls it. Reviews and replies stay in the clone they were made in.
- The v1 CLI has no room for a `sync` command (R-CLI-01).
- ADR 0006 lands on the local target branch only and leaves publishing it
  to this ADR.
- mint must work offline and without a remote (R-CORE-02, R-NF-02).

## Decision

- **When.** mint syncs by itself:
  - `mint review`: at start, after each change made in the UI or API, and
    every 30 seconds while it runs. Pages never wait for it.
  - `mint run`: before it picks issues and after each step it finishes.
  - `mint status`: once before it counts, waiting at most 3 seconds.
  - `mint add` and `mint label` do not sync; the next sync shares their
    records.
- **Where.** With the remote `origin`, or the only remote if it has another
  name. With no remote, or several and no `origin`, mint does not sync.
- **Failures never stop work.** If the remote cannot be reached, the command
  goes on with local records, logs a warning, and `mint review` and
  `mint status` say when the last sync succeeded. git never asks for a
  password during a sync; it fails instead.
- **Merging.** Fetched refs go to `refs/mint-sync/<remote>/`, which is never
  pushed. An item changed on both sides gets a merge commit with both tips
  as parents and the records of both. Pushes are fast-forward only; a
  rejected push is fetched, merged and tried again, three times in all.
- **Conflicts.** The same record with different content on both sides is
  never merged or overwritten. That item is left alone and reported; all
  other items still sync.
- **Records only.** Sync never pushes or moves a branch, not even the
  target branch after a landing: people push branches with git, as today.
  Landing locks (`refs/mint/lock/`) are never synced either.

## Consequences

- Reviews and replies reach other people within about a minute when both
  have `mint review` open, otherwise the next time each runs mint.
- Anyone who can read the remote can read the records, including names and
  emails. `mint init` already sets up a plain `git push` to send them.
- To see a PR's diff, others also need its source branch pushed.
- A landed PR shows as merged in other clones before the target branch is
  pushed.
- Locks are local, so two clones can land different PRs on the same target
  at once. Git then refuses the second push of the target branch, and a
  person has to sort it out. Until that is solved, land from one clone.
- `Service.Sync` must change: today one conflict stops the push of every
  item.
