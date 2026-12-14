# Spec TODO

Items Lasse wants to come back to. Remove an item once it is decided and the
spec is updated. Other open questions are listed at the end of
[`requirements.md`](requirements.md).

## Escalation triggers and default critical areas (Q8)

Added 2026-12-14. Affects R-REV-08, R-REV-11, R-POL-02 and eval rules
E-REV-03, E-REV-04 and E-REVA-08 to E-REVA-10.

- [ ] Are these the right triggers for an agent reviewer to escalate to a human?
  - (a) the change touches a configured critical area
  - (b) a finding of `critical` severity
  - (c) the agent's own confidence is below a configured threshold
  - (d) the decision needs judgement, subject-matter expertise or taste
    (product behaviour, UX, naming, architecture direction, trade-offs)
- [ ] Which critical areas should be on by default? Draft candidates:
  - security and auth code
  - secrets and credentials handling
  - mint policy and config (`.mint/policy.toml`, `.mint/config.toml`)
  - data migrations and schema changes
  - anything that deletes data
  - public API surface
  - CI, build and release configuration **(not in the draft list yet)**
  - dependency additions and upgrades **(not in the draft list yet)**
- [ ] What should the default confidence threshold for trigger (c) be, and how
  does an agent report confidence?
- [ ] Who are the default expert owners when the policy names none?
