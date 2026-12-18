# Spec TODO

Items Lasse wants to come back to. Remove an item once it is decided and the
spec is updated. Other open questions are listed at the end of
[`requirements.md`](requirements.md).

## Repository without `.mint/config.yaml` (R-MODE-02 vs R-NF-05)

Added 2026-12-14 with M1.

- [ ] R-MODE-02 says that with no config file mint uses `local`; R-NF-05
  says every command checks the layout first. M1 refuses every command
  except `mint init` when `.mint/config.yaml` is missing ("mint is not set
  up in this repository: run mint init"). Keep that and reword R-MODE-02,
  or let commands run on defaults without `.mint/`?
