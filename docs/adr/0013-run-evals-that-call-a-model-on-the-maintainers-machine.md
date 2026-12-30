# 13. Run evals that call a model on the maintainer's machine

Date: 2026-12-28

## Status

Accepted

## Context

- Some eval rules need a real model: they run an agent on fixture PRs, or
  let an LLM judge grade what it made. Such runs cost money, take minutes
  and give slightly different scores each time.
- ADR 0012 expects judges to run in mint's CI, with an API key as a secret.
  This replaces that expectation. The rest of ADR 0012 stays as it is.
- An agent change that scores below its baseline must not merge
  (R-AGT-12), and baselines change only through a PR (R-EVAL-04).

## Decision

- **Where.** The maintainer runs these evals on their own machine, through
  Claude Code and its sign-in. CI never calls a model and has no API key.
- **How.** They are Go tests like the other evals (ADR 0004), skipped unless
  an environment variable turns them on.
- **Results.** A run writes one results file per agent, which is committed
  with the change. It holds the scores per rule and what they were measured
  with: a hash of the agent's config and prompt, the judge's model and
  rubric, the version of the cases, and the version of Claude Code.
- **Gate.** The `Build and test` check in CI refuses a PR when the results do
  not belong to the agent, rubrics and cases in it, or when a score is below
  its baseline by more than the tolerance in the eval rules.
- **Scope.** This covers the agents mint ships as defaults, in mint's own
  repository. All other evals still run in CI on every PR.

## Consequences

- No key to store in GitHub, and a PR that changes no agent costs nothing.
- Changing an agent takes an extra step before its PR can merge: run the
  evals and commit the results.
- CI trusts the committed scores and cannot tell if someone edited them. The
  PR shows them, so the reviewer has to look.
- The gate does not notice changes in mint's code that affect an agent, such
  as what text it gets to read. Then someone has to run the evals by choice.
- R-EVAL-09 and E-HAR-06 say that evals run in CI only. Both change when this
  is built.
