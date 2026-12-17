# Commands

Use `spaces COMMAND [PATH]`. The default is the current directory.
For commands with a required argument, use `--config PATH` to select
the space. The parent directory of the file is the space root.
Except for `hooks uninstall`, commands require a declaration or create one.
An empty selector is an error.
For init and adopt, specify a target and use `--config INPUT` to copy a
reviewed declaration into the root. For other commands, `--config` selects
a file named `spaces.json`.

| Space command | Effect |
| --- | --- |
| current | Print the declared name of the nearest enclosing space. |
| root | Print the absolute path of the nearest enclosing space. |
| list | Print the selected space name and root path. Use `--recursive` to include nested spaces. |
| init | Create a new root, declaration, snapshot and declared folders. Refuse an existing root. |
| adopt | Record the [baseline](lifecycle.md#establish-a-baseline) without moving or installing content. Use `--dry-run` to preview it. |
| inspect | Report differences at declared paths. |
| plan | Preview missing folders, conflicts and pending moves. |
| check | Report drift without writing. |
| sync | Create missing required folders. Never move or change user files. |
| doctor | Diagnose the selected root. Use `check --recursive` to check child contents. |

Only `current` and `root` search parent directories. They start at PATH or
the current directory and stop at the first `spaces.json`. If that file is
invalid or a symbolic link, the command fails instead of selecting a parent.
Use `--config` to select an exact declaration without searching.

Only list, plan, sync and check support `--recursive`. Use
`spaces plan --recursive` to preview the work for each
[nested space](declaration.md#nested-spaces).
Recursive sync checks the tree before writing.
It is not one transaction. If it stops, inspect each reported root before
retrying. Use `spaces list --recursive .` to select one local tree.

## Configuration and resources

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

Exit 1 reports drift on check or a warning that needs attention on doctor.
Exit 2 reports invalid input or a failed operation. Use `--version` for the build.

### Failure codes

Use `errorCode` when present. Do not parse `error` to decide whether to retry.
If a code is absent or unknown, stop and inspect the failure. Only
`lock_busy` sets `retryable: true`. Check for completed work before retrying.

| Code | Action |
| --- | --- |
| `invalid_selector` | Supply a single nonempty selector. |
| `migration_endpoint`, `migration_history`, `rollback_blocked` | Preserve edits and [review the migration](lifecycle.md#restore-or-roll-back). |
| `resource_conflict` | Review ownership and local edits at the reported path. |
| `child_conflict` | Check the child path, owner and declaration before retrying. |
| `lock_busy` | Wait for the current writer to finish. |
