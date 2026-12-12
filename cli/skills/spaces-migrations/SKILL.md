---
name: spaces-migrations
description: Review proposed changes to space layouts and recover interrupted moves.
---

Compare `spaces config diff` with `spaces plan`. A missing file is drift, not evidence of a rename. Inspect each source, target, affected reference and ownership boundary. Stop for a human decision on splits, merges, conflicts or uncertain identity.

Use installed help to identify supported operations. Before a move, ask the user to back up the tree and stop other writers. Obtain explicit approval for the exact operations. Verify with `spaces check` after applying. A rollback requires separate approval. Never reverse external changes or replace later edits.
