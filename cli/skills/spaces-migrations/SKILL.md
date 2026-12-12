---
name: spaces-migrations
description: Review proposed changes to space layouts and recover interrupted moves.
---

Compare `spaces config diff` with `spaces plan`. A missing file is drift, not evidence of a rename. Inspect each source, target, affected reference and ownership boundary. Stop for a human decision on splits, merges, conflicts or uncertain identity.

Run `spaces migration list` and inspect versions with `spaces migration show VERSION`. If authorized to write a proposal, use `spaces migration generate "Name"` for a clear relocation. For manual review use `spaces migration create "Name"`. Review the version and snapshot together. Run `spaces migration plan` before requesting approval for `spaces migration apply`. If the journal indicates interruption, review the local state before proposing `spaces migration rollback`. Before a move, ask the user to back up the tree and stop other writers. Obtain explicit approval for the exact operations. Verify with `spaces check` after applying. Review the links identified in the plan separately. A clean check does not confirm link validity. Ask before editing knowledge. A rollback requires separate approval. Never reverse external changes or replace later edits.

Use the installed command help offline. If you have repository access, see the [command reference](https://github.com/itzcull/spaces/blob/main/docs/commands.md).
