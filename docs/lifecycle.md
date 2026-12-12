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
