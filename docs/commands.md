# Commands

For `get` and [activation](#activation), use a selector instead of PATH or `--config`.
For other commands, use `spaces COMMAND [PATH]`. The default is the current directory.
For commands with a required argument, use `--config PATH` to select
the space. The parent directory of the file is the space root.
The [registry](../registry/) commands and `check --definition NAME` do
not require a local declaration. Other commands require one or create one,
except for `hooks uninstall` and `untrust` by path.
An empty selector is an error.
For init and adopt, specify a target and use `--from NAME` or `--config INPUT` to copy a
reviewed declaration into the root. For other commands, `--config` selects
a file named `spaces.json`.

| Space command | Effect |
| --- | --- |
| registry list | List built-in entries or specify a [GitHub registry](../registry/#use-a-public-github-registry). |
| registry show NAME | Print the selected JSON without installing it. |
| add TYPE | [Import a type](declaration.md#import-types) into an existing space. |
| current | Print the declared name of the nearest enclosing space. |
| root | Print the absolute path of the nearest enclosing space. |
| list | Print the selected space name and root path. Use `--recursive` to include nested spaces. |
| init | Create a new root, declaration, snapshot and declared folders. Refuse an existing root. |
| adopt | Record the [baseline](lifecycle.md#establish-a-baseline) without moving or installing content. Use `--dry-run` to preview it. |
| inspect | Report differences at declared paths. |
| plan | Preview missing folders, conflicts and pending moves. |
| check | Report drift without writing. Use `--definition NAME` to [enforce built-in rules](../registry/#enforce-a-definition). |
| sync | Create missing required folders. Never move or change user files. |
| doctor | Diagnose the selected root. Use `check --recursive` to check child contents. |

`current` and `root` search parent directories. They start at PATH or
the current directory and stop at the first `spaces.json`. If that file is
invalid or a symbolic link, the command fails instead of selecting a parent.
Use `--config` to select an exact declaration without searching.

Only list, plan, sync and check support `--recursive`. Use
`spaces plan --recursive` to preview the work for each
[nested space](declaration.md#nested-spaces).
Recursive sync checks the tree before writing.
It is not one transaction. If it stops, inspect each reported root before
retrying. Use `spaces list --recursive .` to select one local tree.

## Activation

Run `spaces open [TARGET]` to start interactive Bash at a trusted root.
Type `exit` to return to the original directory and environment. Changing
directories inside the shell does not activate another space. Opening a
space does not run sync or install anything.

Use `spaces trust [TARGET]` to approve a space after you review its
`spaces.json`. Use `spaces untrust [TARGET]` to revoke approval.
Neither command starts a shell. Both print the absolute root on success.

Run `spaces env [TARGET]` to inspect the approved settings without starting
a shell. It shows only `SPACE_NAME`, `SPACE_ROOT` and the resolved declaration
values. Each line contains a name, `=` and a JSON string, in name order.
Do not evaluate this text as shell code. For scripts, read the string map
in `data` from `spaces env [TARGET] --json`.

Run `spaces exec [TARGET] -- PROGRAM [ARG...]` to run one program at the
approved root. For example, `spaces exec study -- pwd` prints the root.
Use an absolute path, a path relative to the root, or a name on the parent's
`PATH`. Spaces passes each argument after the program name unchanged.
It does not start a shell. Your calling shell still processes unquoted text.

Run `spaces doctor --env [TARGET]` to compare the current environment with
the approved settings. This check does not start a process or change files.
It reports each missing or mismatched key and a corrective action, without
printing values. With `--json`, read `items[].key`, `reason` and `action`.
The result in `data` is:

- `matching` (exit 0): both space variables and all declared settings match.
- `inactive` (exit 1): both space variables are absent.
- `conflicting` (exit 1): at least one space variable is present but the
  environment does not match.

If approval is missing or stale, the check stops before comparison (exit 2).
A match does not prove that files or accounts are isolated.

All activation commands use these selectors:

- With no selector, use the nearest enclosing space, as `current` does.
- For an exact directory, use an absolute path, `.` or `..`, or a path that
  starts with `./` or `../`. The folder name can differ from the declared name.
- Otherwise, require a [space name](declaration.md#fields) as the ID.
  For `study`, read only `$SPACES_HOME/study/spaces.json`. If `SPACES_HOME`
  is unset, use `~/spaces`. Require an absolute base directory and an exact
  match between the ID and the declared name. Reject symbolic links at the
  base directory, the named directory or the declaration.

Never scan for a name or try another selector after a failure.
If the declaration is broken, revoke approval with an exact path.

For example, with the default base directory:

```sh
spaces config show ~/spaces/study
spaces trust study
spaces open study
# In the child shell:
echo "$SPACE_NAME: $SPACE_ROOT"
exit
# Back in the parent shell:
spaces untrust study
```

[Approval](../adrs/ADR-0009-activation-trust.md) applies only to the exact
declaration bytes and checkout. Review and approve again after an edit,
move or replacement. Spaces needs a filesystem that reports the directory
creation time. It keeps approval digests in `$XDG_STATE_HOME/spaces/approvals`
(default `~/.local/state/spaces/approvals`). Keep this directory private and
outside all spaces. Do not commit or copy approvals.
The child does not inherit `XDG_STATE_HOME` or `SPACES_HOME`. If you use
custom locations, supply them to the diagnostic command in the child
or use an exact target path and the original state directory.

`open` runs `/bin/bash --noprofile --norc -i` with the [declared settings](declaration.md#environment).
It skips personal startup scripts and Readline settings. Bash uses no history
file unless you declare `HISTFILE`. If you do, use a private, untracked file.
The parent must provide an absolute `HOME`.

Only `HOME`, `PATH`, `TERM`, `LANG` and `LC_CTYPE` pass from the parent.
Activation protects these names and rejects [overrides](../internal/app/activation.go) of
shell startup, loader and state location settings. This check applies to
activation, not to structural validation. Approval is not a filesystem sandbox.

## Configuration and resources

Run `spaces get PROPERTY [TARGET]` to read a string from the selected
`spaces.json`. For example, use `spaces get metadata.color study --json`.
Use [activation selectors](#activation) without granting trust. Separate
object keys with dots. Spaces validates the declaration but does not
expand variables, query the host environment for values or activate a shell.

- Exit 0: read the string on stdout or in JSON `data`. An empty string
  prints one newline.
- Exit 1: a key is missing. JSON reports `missing_property` in `items[].reason`.
- Exit 2: the declaration, selector or property path is invalid, or the
  value is not a string. Arrays and keys containing dots are not supported.

Run `spaces GROUP --help` for command syntax.

| Group | Operations |
| --- | --- |
| content | `create TYPE "Title" [--template NAME] [--folder PATH]` creates a file and returns its relative path. See [templates](declaration.md#creating-files). |
| config | `show` prints effective settings. `validate` checks local inputs. `diff` compares intent with the [snapshot](lifecycle.md). |
| migration | `create "Name"`, `generate "Name" --move FROM=TO`, `list`, `show VERSION`, `plan`, `apply` and `rollback`. See [recovery](lifecycle.md). Top-level migrate and rollback remain aliases. |

## Git hooks

Run these commands at the space root in the main Git working tree:

```sh
spaces hooks install
spaces hooks uninstall
```

Installation requires a valid `spaces.json` and Git 2.31 or later.
It adds a [pre-commit hook](https://git-scm.com/docs/githooks#_pre_commit)
that runs `spaces check --recursive` from the repository root. Git must
be able to find `spaces` on `PATH`. A failed check stops the commit.
The check reads files on disk, including unstaged and untracked files.
It does not check a separate copy of the staged files.

The hook is local to the clone. Linked working trees share it.
Both commands use the default `.git/hooks` directory. They refuse a
custom hooks directory, a symbolic link, or a hook you changed.
If another tool manages your hooks, add `spaces check --recursive`
to that tool instead.

You can repeat either command. Uninstall removes only the unchanged
Spaces hook. It works even if you removed or broke `spaces.json`.

## Automation

`open` and `exec` pass standard input, output and error directly to the
child. Neither supports `--json`. Both return the child's exit status or
2 if selection, approval or launch fails. If a signal terminates the child
while Spaces is waiting, Spaces returns 128 plus the signal number.
Spaces does not forward signals sent only to its own process ID.
For terminal interrupts, the terminal signals the foreground process group.

Read `outcome` on the command and on each recursive result. The values are
`success` (0), `drift` (1), `failure` (2) and `partial` (2). Partial means
the CLI recorded changes before a failure. A failure does not guarantee
that nothing changed. Inspect the affected paths before you retry.
If migration application fails, inspect `data.completed` for completed
destinations. Check migration history before trying rollback.

For a failure, `recovery` suggests an action. For example,
`review_local_changes` refers to `details.path`. For `review_endpoints`,
check `details.resource`, `details.from` and `details.to` when present.
Treat unknown actions as `inspect_failure`. Never execute a recovery
string as a command.

Use `--json` for a single result on stdout. Read `code`, `items` and, when
present, `data`, `root`, `source` and `error`. A plan can succeed and
report conflicts. Check each item's status before authorizing a write.
Exit 0 means the command succeeded. It does not mean every resource is current.

- For sync, `created` identifies a folder that the command created.
- Recursive sync errors can include the failing `root` and `phase` (`discovery`, `preflight` or `execution`).
- If recursive sync stops during execution, inspect each root in `items`. The optional `notProcessed` array lists later roots that did not run.
- For rollback, `data.version` identifies the version. `data.restored` lists paths already restored. Always check the exit code before treating a partial result as success.

Exit 1 reports drift on check, a warning on doctor or a missing property on get.
Exit 2 reports invalid input or a failed operation. Use `--version` for the build.

### Failure codes

Use `errorCode` when present. Do not parse `error` to decide whether to retry.
If a code is absent or unknown, stop and inspect the failure. Only
`lock_busy` sets `retryable: true`. Check for completed work before retrying.

| Code | Action |
| --- | --- |
| `invalid_import` | Review the [bundle](declaration.md#import-types). Check `details.source`, `details.chain` and `details.reason`. |
| `invalid_selector` | Supply a single nonempty selector. |
| `migration_endpoint`, `migration_history`, `rollback_blocked` | Preserve edits and [review the migration](lifecycle.md#restore-or-roll-back). |
| `resource_conflict` | Review ownership and local edits at the reported path. |
| `child_conflict` | Check the child path, owner and declaration before retrying. |
| `lock_busy` | Wait for the current writer to finish. |
