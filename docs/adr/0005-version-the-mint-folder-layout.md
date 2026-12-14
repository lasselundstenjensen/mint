# 5. Version the .mint folder and read it beside the backends

Date: 2026-12-14

## Status

Proposed

## Context

- `.mint/config.yaml`, `policy.yaml` and `labels.yaml` are committed files
  on every backend, edited by hand (R-CLI-05, R-MODE-02, R-MODE-04).
- Their layout must be versioned; mint refuses newer and older layouts and
  `mint init` migrates one step at a time (R-NF-05, R-NF-06).
- Backends may depend only on the core (R-ARCH-02).

## Decision

- `internal/config` parses and validates the files from their bytes, holds
  the defaults, and defines migrations as steps `N -> N+1` that are pure
  functions from files to files.
- `internal/workspace` reads `.mint/` from the working tree and commits it.
  It is not a state backend.
- `internal/git` runs git for the workspace and the local backend.
- The service API opens a repository by reading `.mint/` first, refusing a
  missing, newer or older layout, and then choosing the backend named in
  `config.yaml`. `mint init` is the only call that skips the check.
- Each migration step is one Conventional Commit that touches only
  `.mint/`. A failed step restores `.mint/` and the index; earlier steps
  stay committed.

## Consequences

- Every command fails fast on a bad layout or config, before changing
  anything.
- A layout bump means: raise `config.Layout`, add one step, add a fixture.
- `mint init` commits to the current branch, so the setup commit goes
  through a PR like any other change.
- Running `mint init` in a repository with no `.mint/` is required before
  any other command.
