# Terminology

The words mint uses, in plain language. The exact rules are in
[`spec/requirements.md`](spec/requirements.md). Terms marked *(planned)* are
specified but not built yet.

## At a glance

An **issue** describes work. A **PR** proposes a change for it. Every push to
the PR is a new **revision**, and each **review** judges one revision. Once
the **policy** is satisfied, mint **lands** the PR: its commits go onto the
target branch, and the PR is **merged**.

## Landing

| Term | Meaning |
|------|---------|
| **Land** | Put an approved PR's commits on its target branch. mint rebases them onto the tip of the target, adds trailers, runs the pre-land checks and fast-forwards the target. No merge commit is created. Landing changes the local target branch only; you push it with git. |
| **Merged** | The state of a PR after it has landed. Landing is the action, merged is the result. |
| **Source branch, target branch** | The branch with the PR's changes, and the branch it should land on, such as `main`. |
| **Tip** | The newest commit on a branch. |
| **Rebase** | Replay the PR's commits on top of the target's tip. This is the default way to land. |
| **Squash-rebase** | Like rebase, but the whole PR lands as one commit. |
| **Fast-forward** | Move a branch forward to newer commits without rewriting or merging anything. Target branches only move this way. |
| **Merge queue** | PRs land on a target branch one at a time, each on top of the one before. Waiting PRs are not stored in a list; each waits for the **landing lock**. |
| **Patch-equivalent** | The rebased commits make the same change as the reviewed ones. If they do not, mint refuses to land them. |
| **Trailer** | A line at the end of a commit message, such as `Mint-PR:` or `Reviewed-by:`, that links a landed commit to its PR and reviewers. |
| **Landing record** | What mint stores about a landing: the revision, approvers, checks and resulting commits. |
| **Trace** | Find the PR, reviews and approvers behind a landed commit. |
| **Verify** | Check that the commits on a branch were landed by mint from an approved PR. |

## Pull requests and reviews

| Term | Meaning |
|------|---------|
| **PR** | Pull request: a proposed change from a source branch to a target branch. In local mode it lives in the git repository, not on GitHub. |
| **Revision** | A numbered version of a PR. New commits on the source branch make a new revision, which needs new approvals. |
| **Interdiff** | The difference between two revisions of the same PR. |
| **Review** | One reviewer's judgement of one revision, by a human or an agent. |
| **Verdict** | The outcome of a review: `approve`, `request-changes`, `comment` or `escalate`. |
| **Thread** | A comment on lines of the diff, with its replies. It can be resolved and reopened. |
| **Outdated** | Said of a line comment when a later revision changed the lines it is about. |
| **Escalation** | A question to a human about a PR, raised by a reviewer that should not decide alone. The PR cannot land until a human who was asked approves it. |

## Policy and checks

| Term | Meaning |
|------|---------|
| **Policy** | The rules a PR must meet before it can land, in `.mint/policy.yaml`. mint uses the copy on the target branch, not the one in the PR. |
| **Advisory** | Said of an approval that is shown but does not count towards the policy. Agent approvals are advisory by default. |
| **Critical area** | Paths, listed in the policy, where an agent must escalate to a human. |
| **Owner** | A person asked to resolve escalations for a critical area. |
| **Required check** | A named check, such as tests, that must have passed on the current revision before the PR can land. mint records the result but does not run the check. |
| **Pre-land check** | A command mint runs itself on the rebased result, just before the target branch moves. If it fails, nothing lands. |

## Factory and agents

| Term | Meaning |
|------|---------|
| **Issue** | A description of work to do, such as a feature or a bug. |
| **Factory** | The part of mint that takes issues through authoring, review, fixes and landing. |
| **Run** | One use of the factory (`mint run`), on the issues you name or on all open issues labelled `factory`. |
| **Actor** | Whoever did something in mint: a human or an agent. |
| **Agent** *(planned)* | An AI worker with one role. The **author** writes the change, the **reviewer** reviews it and the **fixer** handles requested changes and conflicts. The **orchestration agent** coordinates the others and proposes ADRs, and **architect agents** approve them. |
| **ADR** | Architecture decision record: a short document in `docs/adr/` that explains one architecture decision. |

## Storage and modes

| Term | Meaning |
|------|---------|
| **Record** | One stored event, such as "PR opened" or "review submitted". Records are only added, never changed; a PR or issue is the sum of its records. |
| **Ref** | A name in git that points to a commit. Branches are refs; mint keeps each PR and issue in its own ref under `refs/mint/`. |
| **Sync** | Exchange records with other clones through a git remote. mint does this by itself, and it never pushes branches. |
| **Backend** | Where mint keeps issues and PRs: `local` or `github`, set in `.mint/config.yaml`. |
| **Local mode** | Everything is kept in the git repository and works offline. |
| **GitHub mode** *(planned)* | Issues, PRs and reviews are kept on GitHub. |
| **Layout** | The version of the files in `.mint/`. `mint init` updates an older layout. |
| **Managed project** | A repository that uses mint, as opposed to mint's own. |

## Building mint

| Term | Meaning |
|------|---------|
| **Requirement** | A numbered rule for what mint must do (`R-...`), in [`spec/requirements.md`](spec/requirements.md). |
| **Eval rule** | A numbered test of a requirement (`E-...`), in [`spec/eval-rules.md`](spec/eval-rules.md). Evals run only in mint's own repository. |
| **Milestone** | A step of the [plan](plan.md), M1 to M12. |
