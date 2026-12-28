# 10. Land PRs through a serial queue, also into a checked-out branch

Date: 2026-12-27

## Status

Accepted

## Context

- This supersedes ADR 0006. It changes one thing: a PR can land while its
  target branch is checked out. Everything else is as ADR 0006 decided.
- ADR 0006 never touches the working tree, so mint refuses to land into a
  checked-out branch. When `mint run` is started with `main` checked out,
  every landing is refused.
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
  5. Fast-forward the target: with compare-and-swap `git update-ref` when
     it is not checked out, else with `git merge --ff-only` in the working
     tree that has it, so branch and files move together.
  6. Append a landing record and mark the PR merged.
- **Local edits.** Edits in files the landing does not change are kept. If
  the landing would overwrite an edit or an untracked file, it is refused,
  names the files, and nothing moves. mint never stashes, discards or merges
  local edits.
- **Committer.** mint commits as `mint <mint@agents.mint.invalid>`; the
  original author is kept (R-MRG-09).
- **Scope.** Landing moves the local target branch only. Publishing it is
  the job of sync, decided in its own ADR.

## Consequences

- Files in the user's working tree can change while a run is going on, as
  with `git pull`.
- A landing can be refused because of local edits. The PR stays approved and
  lands on the next try, once they are committed or stashed.
- The user's own `post-merge` git hook runs when mint lands into a
  checked-out branch.
- A crashed lander can leave a stale lock; the lock records holder and time
  so it can be broken after a timeout.
- Pre-land checks re-run on every rebased result, so a busy target lands
  slowly when checks are slow (answers Q9; policy may relax it later).
- ADR numbering at landing (R-ADR-05) renames a file, which changes the
  patch; it needs its own decision before it is built.
