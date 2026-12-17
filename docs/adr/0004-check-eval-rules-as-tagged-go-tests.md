# 4. Check eval rules as tagged Go tests

Date: 2026-12-14

## Status

Accepted

## Context

- Every eval rule in `docs/spec/eval-rules.md` needs a check, and code
  checks must pass on every PR (R-EVAL-01, R-EVAL-07).
- Evals run only in mint's own repository and CI, never in a managed
  project, and are not a CLI command (R-EVAL-09).
- Rules marked `all` must run once per backend and be reported per rule
  and backend (R-ARCH-06, E-HAR-04).

## Decision

- A code-check eval rule is an ordinary Go test that calls
  `eval.Rule(t, "E-...")`, or `eval.Backends(t, "E-...")` for rules that
  run on every backend. IDs are string literals.
- `internal/eval` is test-only: it parses the spec, finds the tags in every
  `*_test.go` file, and fails when the spec is inconsistent or a tag names
  no rule (E-HAR-01). It reports which rules have a check.
- System rules that drive mint through the service API live in
  `internal/eval/system`; rules about one package live next to its code.
- The existing `Build and test` CI job runs them with `go test ./...` and
  writes the coverage report to the job summary.
- JSON Schemas for record and CLI output formats live in `schema/`; tests
  validate real output against them.
- Judge rules join the harness in M8 with their own runner.

## Consequences

- No separate eval runner or DSL: `go test` runs every code rule, and
  `go test -run` runs one.
- A rule counts as checked once any test tags it; whether the test fully
  covers the rule is a review question.
- Spec and ADR edits now change test results, so CI builds when
  `docs/spec/` or `docs/adr/` change.
- The JSON Schema library is a test dependency only; the mint binary does
  not include it.
