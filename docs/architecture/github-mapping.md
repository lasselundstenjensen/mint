# Local to GitHub mapping

How every mint record and config file maps between the `local` backend
(records in `refs/mint/*`) and the `github` backend (R-GH-02, R-MODE-05).
Written in M1 so that record formats stay movable in both directions from
day one; the GitHub backend itself is M11. Keep this file in step with the
record types in `internal/core` and `schema/record.schema.json`.

## Rules for every record type

- **IDs.** Local IDs are ULIDs. A GitHub object keeps its ULID in a hidden
  marker in its body, `<!-- mint:id=<ULID> -->`, so a move in either
  direction keeps the mapping. A GitHub-born object gets a ULID from its
  creation time when mint first reads it. The GitHub number is shown
  alongside (R-PR-02).
- **Actors.** Local actors carry name, email and kind. On GitHub the actor
  is the `gh` user. The kind `agent` and the agent's name go in a marker,
  `<!-- mint:agent=<name> -->`, in the text the agent wrote, because the
  same `gh` login may run agents (R-CORE-05, R-REV-01).
- **Agent runs.** A record's `run` (run ID, agent version, model, config
  hash, issue, who started it) goes in a marker next to the agent's name,
  `<!-- mint:run=<JSON> -->` (R-AGT-03, R-REV-05).
- **Time.** Records keep their own `at`. On GitHub, mint uses the
  object's `created_at`; on a move to GitHub the original time goes in a
  marker, `<!-- mint:at=<RFC 3339> -->`.
- **Schema.** Local records carry `schema: 1`. On GitHub the schema
  version is the marker `<!-- mint:schema=1 -->` on the PR or issue body.
- **Append-only.** Local records never change. GitHub lets people edit and
  delete; mint reads the current GitHub state and treats an edit as the
  latest version, like a new record that references the old one (R-REV-04).

## Record types

| Record (local) | Fields | GitHub object | Notes |
|----------------|--------|---------------|-------|
| `pr.opened` | title, description, source and target branch, draft, revision 1 (base, head) | Pull request: `title`, `body`, `head`, `base`, `draft` | Revision 1 base is the merge base, head is `head.sha` at creation. |
| `pr.revised` | revision number, base, head | A push to the PR's head branch (`synchronize` / timeline `committed` and `head_ref_force_pushed` events) | GitHub has no revision numbers: mint numbers the distinct heads in timeline order. |
| `review.submitted`, verdict `approve` | revision, head, body | PR review, `event: APPROVE`, `commit_id: head` | |
| `review.submitted`, verdict `request-changes` | revision, head, body | PR review, `event: REQUEST_CHANGES`, `commit_id: head` | |
| `review.submitted`, verdict `comment` | revision, head, body | PR review, `event: COMMENT`, `commit_id: head` | |
| `review.submitted`, verdict `escalate` | revision, head, body | PR review, `event: COMMENT`, with marker `<!-- mint:verdict=escalate -->`, plus a review request to the owner and the label `mint:escalated` | GitHub has no escalate verdict (R-REV-12). Escalation details come in M4. |
| `review.submitted` line comments | path, start and end line at the reviewed head | PR review comments: `commit_id`, `path`, `start_line`, `line`, `side: RIGHT` | GitHub marks a comment outdated (`position: null`) when its lines change; mint does the same. |
| `review.amended` | review ID, new body or retracted | Review body update; retraction is a dismissed review | GitHub only lets maintainers dismiss; mint records the reviewer's own retraction in a marker if dismissal is refused. |
| `thread.replied` | review ID, line comment number, body | Reply to a PR review comment (`in_reply_to`) | |
| `thread.resolved`, `thread.reopened` | review ID, line comment number | GraphQL `resolveReviewThread` / `unresolveReviewThread` | GitHub has no REST call for this. |
| `pr.closed`, `pr.reopened` | none | Pull request `state: closed` / `open` | |
| `pr.ready`, `pr.drafted` | none | Pull request "ready for review" / "convert to draft" | |
| `issue.opened` | title, body | Issue: `title`, `body` | New issues carry no labels. |
| `issue.edited` | new title and body | Issue edit (`PATCH title, body`); timeline `renamed` event | GitHub keeps only the latest body; mint reads it as the latest edit. |
| `issue.labelled`, `issue.unlabelled` | label | Issue label added or removed; timeline `labeled`, `unlabeled` | Labels come from `.mint/labels.yaml` and are created on GitHub when missing. |
| `issue.assigned`, `issue.unassigned` | assignee email | Issue assignee added or removed | GitHub assigns logins: mint maps email to login through the commit author of the login, or asks for a login. |
| `issue.commented` | comment | Issue comment | |
| `issue.closed`, `issue.reopened` | none | Issue `state: closed` / `open` | |
| `issue.linked` | PR ID | A line `Refs #<issue>` in the PR body (GitHub shows the link on both sides) | `Closes #<issue>` is used once landing exists (M5). |

Planned record types, mapped now so their formats fit both backends:

| Record (local) | Milestone | GitHub object |
|----------------|-----------|---------------|
| `pr.landed` | M5 | mint lands by pushing the target fast-forward; GitHub marks the PR merged (R-MRG-11) |

## Sync

Local clones merge diverged record refs with `Service.Sync` (union of
records). On GitHub there is one copy of each object, so there is nothing
to sync.

## Config files

`.mint/config.yaml`, `policy.yaml`, `labels.yaml` and `agents.yaml` are
committed files in both modes and do not move. The backend is chosen by
editing `backend:` in `config.yaml` (R-MODE-05).
