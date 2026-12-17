# Provision, upgrade and recover a space

## Establish a baseline

For a new directory, use `spaces init PATH`. For an existing directory
without `spaces.json`, use `spaces adopt PATH --dry-run`. To specify the
[declaration](declaration.md), add `--config INPUT`. Otherwise the declaration
specifies an empty root folder. To record the baseline, repeat the command without
`--dry-run`. Adoption does not move or create user content.

Commit `spaces.json` and `.spaces/snapshot.json` together. Keep credentials,
local machine paths and private execution state out of committed configuration.
For a handwritten declaration, run a full `spaces sync` before changing
paths. It saves the declaration in the private journal. The reviewed snapshot
takes priority for folders it already lists. If a snapshot is missing from
version control, restore it. Do not replace a baseline to bypass a conflict.

## Change a folder path

Stop concurrent writers. Back up the checkout and its matching private
state together. If a declared folder is missing, `spaces sync` creates it.
If a required path changes, edit the declaration first. Do not move the
folder yourself. For example, remove `meetings` from the root requirements.
Require `context` instead. Its folder type must require `meetings`.

`config diff` shows removed and added paths separately. A shared type does
not identify a folder. Use `--move FROM=TO` to pair the old and new paths.
Repeat the option for independent moves. If you change a required folder name
in a shared type, map that child in each existing instance. For example,
use `--move design/notes=design/docs --move research/notes=research/docs`. The first reviewed path identifies the folder
in later versions. To move a folder with its children, map only the parent.
Keep the child names unchanged. The plan shows one move.
If a child also needs a new name, use a separate migration.

```sh
spaces config diff
spaces migration generate "Organize meetings" --move meetings=context/meetings
spaces migration list
spaces migration show 001
spaces migration plan
```

Generation checks both endpoints before recording a move. It refuses
occupied destinations and paths inside other spaces. If an older CLI
recorded an invalid proposal, first verify that it was never applied.
Restore the declaration, snapshot and migration files together from the
same pre-proposal backup. Do not change applied history.

Substitute the actual version. Review the generated snapshot and
.spaces/migrations/001-organize-meetings.json. Review relative Markdown
links manually. Both plan commands report the file, line and column of
affected inline links and single-line reference definitions. The scan
recognizes angle-bracket and percent-encoded paths. It skips fenced code
and same-line code spans. It does not cover every Markdown syntax.
Neither command rewrites links. A clean check does not prove that links resolve.
If a source contains a child space, keep the original mapping. Manage
the child separately.
If the plan is correct and you approve it, run:

```sh
spaces migration apply
spaces plan
spaces sync
spaces check
```

Check the result before editing moved files. Fix affected links and commit
the declaration, snapshot, version and moved knowledge together. Never edit
an applied version. A normal sync cannot apply moves.

For a manual transition, run `spaces migration create "Name"`. Review the
draft. The before and after maps must identify the same resource for each
move. Each operation needs type `move`, resource, from and to. Do not use
this to guess splits or merges. Resolve them manually in a separate backup
and retain stable keys. To finish the draft, set draft to false and update
the snapshot to the reviewed effective configuration. Run migration plan.
A missing, inconsistent or unfinished version blocks execution.

## Restore or roll back

Use `spaces doctor` and `spaces migration list`. A value of `rollback=true`
means the latest local move passed the rollback checks at inspection time.
If later edits block rollback, inspect `rollbackReason` in the JSON result.
The edits can block rollback even when `spaces check` finds no drift.

If an operation was interrupted, preserve the declaration, versions and
private journal.
After reviewing the local changes, use `spaces migration rollback` to
reverse completed steps in one local version. If a destination changed,
stop. Compare it to the backup. Do not overwrite later work or delete state.
After rollback, restore the corresponding declaration and snapshot from
the backup or review the pending move again before applying.

A version satisfied by another checkout is not a local undo point.
If a **new** checkout has no migration endpoints because Git omitted empty
directories, verify the history and use `spaces sync --fresh`. This provisions
the latest layout without replaying obsolete moves. If the checkout already
has a private journal, Spaces rejects `--fresh`. Restore missing content
from a backup instead.

The private journal lives under `$XDG_STATE_HOME/spaces`, normally
`~/.local/state/spaces`. The checkout key uses the path, device and inode.
If a remount detaches the journal, restore the original mount and matching
private state. Do not rename journals to grant authority. If recovery is
uncertain, compare a separate checkout with the backup. See [ownership](ownership.md).
