# 8. Serve the API and review UI from one local server, with OpenAPI 3.2

Date: 2026-12-23

## Status

Proposed

## Context

- This supersedes ADR 0007. It changes one thing: the API is described
  in OpenAPI 3.2 instead of 3.1, so the event stream can be described
  too. Everything else is as ADR 0007 decided.
- M6 adds the local HTTP/JSON API and the v1 review UI that `mint review`
  opens (R-ARCH-05, R-ARCH-08, R-UI-03 to R-UI-06, R-CLI-09).
- The service API (`internal/api`) already serves the CLI in-process; the
  UI must use only that API and hold no domain logic (R-UI-03).
- The API must be versioned and described by a machine-readable schema
  (R-ARCH-05, R-NF-03), and should emit change events (R-ARCH-08).
- Records change outside the server too: the CLI, agents and sync write
  refs directly.
- The server binds to localhost (R-UI-04), but any web page in the user's
  browser can still send requests to localhost.
- v1 and v2 UIs are HTML with HTMX from the Go binary, no external hosting
  (R-UI-01).

## Decision

- **One server.** `mint review` starts one HTTP server in the mint binary,
  on `127.0.0.1` and a free port, and opens the browser. It serves the
  JSON API under `/api/v1/` and the UI under `/`. Go's `net/http` only.
- **Thin API layer.** Each `/api/v1/` handler decodes the request, calls
  one `api.Service` method and encodes its result type as JSON. Errors map
  by kind: not found → 404, rule violation → 422, conflict → 409.
- **OpenAPI, hand-written.** `internal/server/openapi.yaml` (OpenAPI 3.2)
  is embedded and served at `/api/v1/openapi.yaml`. A test checks that
  every route is in the schema and every response in the system tests
  validates against it (E-API-02). No code generator.
- **Events over SSE.** `/api/v1/events` streams server-sent events
  (`pr.changed`, `issue.changed` with the item ID). The server finds
  changes by comparing the tips of `refs/mint/pr/*` and
  `refs/mint/issue/*` once a second (one `git for-each-ref`), so writes
  by other processes show up too.
  The schema describes the stream as `text/event-stream` with an
  `itemSchema` for each event, which OpenAPI 3.2 adds.
- **UI.** Server-rendered `html/template` pages that call `api.Service`
  in-process, the same API as the JSON layer. HTMX and its SSE extension
  are vendored as files and embedded with `go:embed`; no JavaScript build
  step.
- **Access.** Each run makes a random token. The browser opens
  `/?token=…`, which sets it as a strict same-site cookie. Every request
  must carry it (cookie or `Authorization: Bearer`), and its `Host` must
  be the server's own address. Mutations are POST only.
- **Identity.** Reviews and other writes act as the repository's git
  identity, as in the CLI.

## Consequences

- No new language or build tool; HTMX is a vendored file, updated by hand.
- OpenAPI 3.2 is backwards compatible with 3.1 and keeps its JSON Schema
  2020-12 dialect; fewer tools support it yet, but mint needs none.
- The schema can drift from the Go types; the validation test catches it
  where the system tests reach.
- Events lag writes by up to a second and say only which item changed;
  the UI reloads that item through the API.
- Another web page or local user cannot drive the API without the token.
- Reply and resolve records for review threads are domain changes, built
  in M6 PRs without a further ADR.
