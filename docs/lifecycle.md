# Lifecycle

Create a new root with init. For an existing root use adopt: it writes only
space.json. Review plan before sync. Check for differences after sync.
A second sync must leave the tree unchanged.

Each appended migration is one version. Version zero has no moves. Apply
pending versions explicitly, in order. Never infer moves from removed paths.
Use separate paths for each move. Back up the tree and stop other writers.
Update references in the same reviewed change as the move.

Record intent before moving files. If interrupted, roll back the unfinished
version before continuing. Rollback reverses one version, not later edits or
resource synchronization. Reject changed destinations. Never migrate during
Home Manager activation.

A version already applied elsewhere is not a local undo point. If a newer
version exists, do not undo an earlier one. If the tree no longer matches
the recorded moves, stop and compare it with the backup.

Before upgrading from path-only journals, finish or undo any interrupted
migration using the original CLI and original checkout. The new CLI leaves
old records intact but cannot trust them for automatic rollback. Keep the
backup until the new checkout passes check.
