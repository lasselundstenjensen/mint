# 1. Record architecture decisions

Date: 2026-12-14

## Status

Accepted

## Context

mint is a software factory whose architecture will change as it grows, with
both people and agents making changes. We need to know later why the
architecture is the way it is, and that history should travel with the code
rather than live in a chat or a forge.

## Decision

We will record every decision that adds, removes or restructures the software
architecture as an architecture decision record (ADR), in the format described
by Michael Nygard in
[Documenting Architecture Decisions](https://cognitect.com/blog/2011/11/15/documenting-architecture-decisions).

ADRs live in `docs/adr/` as `NNNN-kebab-title.md`, are numbered sequentially,
and are included in the same pull request as the change they describe. Only
architecture decisions are recorded this way for now.

## Consequences

- Architecture changes take a little longer to propose, because each needs an
  ADR.
- Reviewers, human or agent, can check a change against its stated decision
  and consequences.
- Superseded decisions remain in the repository, so the history of the
  architecture can be read in order.
- Other kinds of decisions are not tracked yet; adding them later needs a new
  ADR.
