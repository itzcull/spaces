# Provision, upgrade and recover a space

## Establish a baseline

For a new space, run init. For an existing directory without space.json,
run `spaces adopt PATH --dry-run`. Check each mapping. An inferred path
matches a folder at the root or under context or knowledge. A default
path does not confirm that your knowledge is there.

If a mapping is wrong or ambiguous, supply a reviewed [configuration](declaration.md)
with `spaces adopt PATH --config INPUT --dry-run`. The preview labels explicit
mappings as configured. To record the baseline, repeat the command without
`--dry-run`. Adoption does not move knowledge or install skills.

For v1, commit space.json and .spaces/snapshot.json. The snapshot contains
resolved defaults. Keep credentials, local machine paths and private
execution state out of committed configuration. For an existing hand-written
v1 file without a snapshot, restore the reviewed snapshot from Git. If none
ever existed, review `spaces config show` **before editing the layout**.
Save that output as .spaces/snapshot.json in a new, trusted directory.
Do not replace an existing baseline to bypass a conflict. If a mapped
directory differs from a populated default path, Spaces can refuse sync
without a snapshot. This check cannot reconstruct earlier custom paths.
Before changing decision filenames or templates, run `spaces config validate`.
Migration generation refuses to discard rules needed to identify a record.

## Change a v1 layout

Stop concurrent writers. Back up the checkout and its matching private
state together. To distinguish drift from a move, try `spaces init ./trial`
in a temporary directory. Enter trial and remove the empty scratch
directory with `rmdir scratch`. Run `spaces plan`. It shows a missing
directory. Run `spaces sync` to restore it. Now change a mapping. For example, change
layout.meetings from meetings to context/meetings. Keep the key stable.
Do not move the folder yourself.

```sh
spaces config diff
spaces migration generate "Organize meetings"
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
the latest layout without replaying obsolete moves. Do not use this option
to repair missing content on an established checkout.

The private journal lives under `$XDG_STATE_HOME/spaces`, normally
`~/.local/state/spaces`. The checkout key uses the path, device and inode.
If a remount detaches the journal, restore the original mount and matching
private state. Do not rename journals to grant authority. If recovery is
uncertain, compare a separate checkout with the backup. See [ownership](ownership.md).

## Upgrade an unversioned space

Keep the original templates, inline files and moves. Do not simply add a
version number. First finish or undo interrupted work with the original
binary and checkout. Old path-only journals do not confer ownership.
Run the replacement binary's plan and check before sync. Resolve any
conflict with the local author. For a Nix host declaration use its candidate
package. Never add a second declaration at the same root.

Legacy moves remain ordered, independent source and destination pairs in
space.json. Append a version rather than editing history. For example:

```json
{"templates":["base"],"migrations":[[{"from":"notes","to":"context/notes"}]]}
```

Use `spaces plan`, then `spaces migrate` after approval. The same recovery
rules apply. Never move managed files, linked paths or nested Git content.

### Practice a legacy upgrade in Bash

Use the candidate binary on your PATH. This example creates a temporary
checkout with no previous journal. It saves the original files and the new
state. After a later edit, rollback must refuse with exit 2.

```bash
(
  set -eu
  umask 077
  lab=$(mktemp -d)
  cd "$lab"
  export XDG_STATE_HOME="$lab/state"
  unset SPACES_REGISTRY
  mkdir -p trial/notes backup
  printf 'original\n' > trial/notes/minutes
  printf '%s\n' '{"templates":[],"migrations":[[{"from":"notes","to":"archive"}]]}' > trial/space.json
  cp -R trial backup/
  spaces plan ./trial
  spaces migrate ./trial
  spaces check ./trial
  cp -R state backup/
  printf 'later edit\n' >> trial/archive/minutes
  if spaces rollback ./trial; then exit 1; else test "$?" = 2; fi
  grep 'later edit' trial/archive/minutes
  cmp backup/trial/notes/minutes <(head -n 1 trial/archive/minutes)
  printf 'Practice files and backups: %s\n' "$lab"
)
```

Review the two versions of the note. Remove only the printed practice
directory when finished. On a real checkout, save the matching private
state **before** a change. A copied directory does not inherit the original
checkout identity. Do not transplant its journal.
