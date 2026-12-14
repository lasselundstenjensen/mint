# 06. Closed without landing

A PR can be closed from any state except `merged`: the author abandons it,
a human reviewer or expert rejects it, or the task is no longer needed.
Agents cannot close or reject on their own authority beyond their own PRs
**(guess)**.

```mermaid
flowchart TD
    A["PR in draft, open, changes-requested or approved"] --> B{"Why closed?"}
    B -- "author abandons" --> C["Author closes with reason"]
    B -- "rejected in review or escalation" --> D["Human reviewer closes with reason"]
    B -- "superseded by another PR" --> E["Close with link to the new PR"]
    C --> F["PR state: closed; record appended, nothing deleted"]
    D --> F
    E --> F
    F --> G["Linked issue stays open (or is relinked)"]
    F --> H{"Reopen later?"}
    H -- yes --> I["PR state: open; new revision if branch moved, approvals reset"]
    H -- no --> J["Kept for history in refs/mint/pr/id"]
```

## Notes

- Records are append-only; closing adds an event, it does not delete the PR
  (R-REV-04, R-ISS-04).
- A closed PR's branch can be deleted; its revisions stay reachable from
  the PR's ref.
