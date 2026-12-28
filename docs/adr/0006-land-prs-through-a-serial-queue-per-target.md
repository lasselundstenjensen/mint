# 6. Land PRs through a serial queue per target branch

Date: 2026-12-21

## Status

Superseded by ADR-0010

## Context

- This decides how mint itself lands PRs: the landing part of mint's code,
  used in every repository mint manages. It is not a rule for how mint's
  own development merges PRs today (GitHub, by the maintainer), though mint
  lands its own PRs this way once it dogfoods M5 and M6.
- Landing rebases a PR onto the target tip, adds trailers and fast-forwards
  the target; merge commits are never created (R-MRG-02, R-MRG-03, R-CORE-04).
- Landings on one target must be serial, each on the tip the previous one
  left (R-MRG-07), and safe when many processes and agents land at once.
- mint must check policy, patch equivalence and pre-land checks itself, and
  write a landing record (R-MRG-01, R-MRG-06, R-MRG-10).
- Conflicts are never resolved by mint (R-MRG-08).
- mint records check results; it does not host CI (R-CHK-02).

## Decision

- **Queue lock.** One lock ref per target, `refs/mint/lock/<branch>`, taken
  and released with compare-and-swap `git update-ref`. A land request
  waits until it holds the lock. There is no stored queue: waiting requests
  land in the order they take the lock.
- **Landing steps**, all under the lock:
  1. Check the PR against the target's policy: approved, no open
     escalations, required checks passed on the current revision.
  2. Rebase the revision's commits onto the target tip without a working
     tree (`git merge-tree --write-tree` and `git commit-tree` per commit),
     adding the trailers of R-MRG-02. Squash-rebase writes one commit whose
     message is the PR title and description.
  3. Refuse if any commit conflicts or is not patch-equivalent to the
     reviewed revision (`git patch-id`). The target does not move.
  4. Run the policy's pre-land checks on the rebased result and record
     their results; refuse on failure.
  5. Fast-forward the target with compare-and-swap `git update-ref`.
  6. Append a landing record and mark the PR merged.
- **Committer.** mint commits as `mint <mint@agents.mint.invalid>`; the
  original author is kept (R-MRG-09).
- **Scope.** Landing moves the local target branch only. Publishing it is
  the job of sync, decided in its own ADR.

## Consequences

- Landing never touches the user's working tree or index.
- A crashed lander can leave a stale lock; the lock records holder and time
  so it can be broken after a timeout.
- Pre-land checks re-run on every rebased result, so a busy target lands
  slowly when checks are slow (answers Q9; policy may relax it later).
- Pre-land checks need commands in policy, a new key that bumps the
  `.mint/` layout (ADR 0005).
- ADR numbering at landing (R-ADR-05) renames a file, which changes the
  patch; it needs its own decision before it is built.
