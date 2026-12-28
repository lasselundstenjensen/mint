# 12. Run agents as coding agent processes with only a time limit

Date: 2026-12-28

## Status

Proposed

## Context

- This supersedes ADR 0011. It changes one thing: an agent run has no cost
  limit, only a time limit. Everything else is as ADR 0011 decided.
- The maintainer does not need a cost limit, and it is one more setting to
  explain, check and pass on.
- `mint run` drives agents through a small Go interface (author, review,
  fix). Until now only scripted stand-ins implement it.
- mint mainly runs on one machine that has access to LLMs. Several machines
  building together is an edge case.
- Agents must not write mint's records, move branches or land (R-AGT-02,
  R-AGT-08), and what they do must be attributable and logged (R-AGT-03,
  R-AGT-11).
- All worktrees of a clone share its refs. An agent working in one can
  change or delete any record with plain git.
- Reading, editing and testing code in a loop is what coding agent CLIs
  already do. Building that into mint would be a large part of its code.

## Decision

- **Runner.** mint runs each agent as one process of a coding agent CLI,
  through a small runner interface. The first and only runner is Claude
  Code in non-interactive mode, installed by the user.
- **Workspace.** Each agent run gets a temporary clone of the commit it
  works on. It borrows the repository's objects but has its own refs, no
  remote and none of mint's records. Afterwards mint fetches the agent's
  commits and deletes the clone.
- **Work in, answer out.** mint gives the agent the issue, the PR and its
  threads as text. The agent answers with commits and one JSON document,
  such as a verdict with findings. mint checks it against a schema and does
  the rest itself through the service API. Agents get no mint command,
  token or API address.
- **Limits.** The agent can write only in its clone, and its shell commands
  run in the CLI's sandbox. If the sandbox is not available, mint does not
  start the agent. Settings, hooks and tool servers from the repository are
  not loaded. Each run has a time limit.
- **Config.** `.mint/agents.yaml` lists the agents: name, role, version,
  model, prompt file and time limit. mint reads it and the prompts from the tip
  of the target branch, so a PR cannot change the agent that reviews it.
  Names are unique, and `mint` is reserved.
- **Identity.** Agents do not identify themselves. mint started the process,
  so mint signs its work as `<name>@agents.mint.invalid`, with version,
  model, a hash of its config and prompt, what triggered it, and the person
  who runs mint.
- **Credentials.** The CLI uses its own sign-in or the API key in the
  environment. mint never reads, stores or logs either.
- **Logs.** The full log of a run (input, config, output, cost) is a file
  under `.git/mint/runs/`, on that machine only. The record it leads to
  names the run.
- **Judges.** The LLM judges of mint's evals use the same runner, without
  tools and with a pinned model.

## Consequences

- mint has no agent loop, LLM client or key handling of its own.
- Users must install and sign in to Claude Code. Its updates can change how
  agents behave, so its version is logged with each run.
- Another CLI or a direct LLM client can be added as a second runner.
- Untrusted text in an issue or PR can mislead an agent, but the agent can
  only produce commits and an answer, which still pass review, policy and
  checks.
- The sandbox is not a full security boundary: an agent can read files
  outside its clone. For code nobody trusts, run mint in a container or VM.
- Whoever can write to the repository can still forge a record with plain
  git. mint does not prevent that; signing was left out of v1.
- Run logs are not shared between clones and are lost with the clone. They
  can hold secrets, which is why they stay out of the records.
- Every agent run costs money, and so do judge runs in mint's CI, which
  needs an API key as a secret. mint does not cap that cost: only the time
  limit stops a run that goes on too long.
