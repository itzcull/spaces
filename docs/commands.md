# Commands

Use `spaces COMMAND [TARGET]`. The target is a registered name or a path.
The default is the current directory. Use `./` to force a path. For commands
with a required argument, use `--space NAME` or `--config PATH` to select
the space. Do not combine or repeat selectors. An explicit configuration selects its
parent directory, even if the directory name matches a registered name.
A missing configuration file or an empty selector is an error.
For init and adopt, specify a target and use `--config` to copy a reviewed input into the root. Repeat
`--template NAME` instead to create an unversioned declaration.

| Space command | Effect |
| --- | --- |
| list | Print registered names and roots. An empty registry has no entries. |
| init | Create a new root, declaration and resources. Refuse an existing root. |
| adopt | Record the [baseline](lifecycle.md#establish-a-baseline) without moving or installing content. Use `--dry-run` to preview it. |
| inspect | Report differences at declared paths. |
| plan | Preview changes. Use --diff in a private terminal to see managed text. |
| check | Report drift without writing. |
| sync | Reconcile directories and files. Never execute migrations. |
| doctor | Diagnose the selected root and its child locations. Use `check --recursive` to check child contents. |

Only list, plan, sync and check support `--recursive`. Review
`spaces plan --recursive --diff` to see the declaration, snapshot and directories that `spaces sync --recursive` will create for each missing child. A child owns its own space.json. It does not
inherit parent conventions. These commands also include every
[nested space](declaration.md#nested-spaces) that the parent does not list.
Recursive sync checks the tree before writing.
It is not one transaction. If it stops, inspect each reported root before
retrying. Use `spaces list --recursive .` to select one local tree.

Home Manager uses `sync --directories-only`. This mode checks local
conflicts but does not install files, record ownership or run Git.

## Configuration and resources

Run `spaces GROUP --help` for command syntax. Edit host declarations at their source.

| Group | Operations |
| --- | --- |
| config | `show` prints effective settings. `validate` checks local inputs. `diff` compares intent with the [snapshot](lifecycle.md). |
| migration | `create "Name"`, `generate "Name"`, `list`, `show VERSION`, `plan`, `apply` and `rollback`. See [recovery](lifecycle.md). Top-level migrate and rollback remain aliases. |

For adoption, `--config` supplies the complete declaration. Even a name-only
input uses default paths instead of inferring paths. Use `--dry-run` first.
Only v1 plans scan Markdown references. Review legacy links manually.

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

- For sync, look for `created` and `updated`. Directory-only sync marks pending file work as `deferred`.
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
