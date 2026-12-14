# 3. Implement mint in Go

Date: 2026-12-14

## Status

Accepted

## Context

- mint ships as one CLI binary that runs offline (R-CLI-04, R-NF-02).
- v2 adds a local HTMX web UI served by the same binary, showing PRs, reviews and comments like GitHub (R-UI-01, R-UI-02).
- The service API must serve both the CLI and that UI (R-ARCH-03 to R-ARCH-05).
- Candidates were Go and Rust.

## Decision

Implement mint in Go.

## Consequences

- Single static binary with a standard-library HTTP server for the API and v2 UI.
- Eval harness, fixtures and agents' tool calls target a Go codebase.
- Switching language later needs a new ADR that supersedes this one.
