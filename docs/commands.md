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
| sync | Reconcile directories, skills and repositories. Never execute migrations. |
| doctor | Diagnose the selected root and its child locations. Use `check --recursive` to check child contents. |

Only list, plan, sync and check support `--recursive`. Review
`spaces plan --recursive --diff` to see the declaration, snapshot, directories
and skills that `spaces sync --recursive` will create for each missing child. A child owns its own space.json. It does not
inherit parent conventions. These commands also include every
[nested space](declaration.md#nested-spaces) that the parent does not list.
Recursive sync checks the tree before writing.
It is not one transaction. If it stops, inspect each reported root before
retrying. Use `spaces list --recursive .` to select one local tree.

Home Manager uses `sync --directories-only`. This mode checks local
conflicts but does not install files, record ownership or run Git.

## Configuration and resources

Run `spaces GROUP --help` for command syntax. Add and remove change the
editable declaration only. Files left after removal may still be visible
to agents. Host declarations must be edited at their source.

| Group | Operations |
| --- | --- |
| config | `show` prints effective settings. `validate` checks local inputs. `diff` compares intent with the [snapshot](lifecycle.md). |
| meeting | `filename YYYY-MM-DD TITLE` prints the configured name without writing a note. |
| skill | `add ./skills/research` or `add URL --ref REV [--path DIR]` registers a source. Use `--path bundles/coach` to select the `coach` skill inside a Git repository. Git revisions resolve to commits. `list` inspects installed files offline. `sync` installs only skills. `remove NAME` stops management. |
| repo | `add URL [--branch NAME]` uses the remote default unless specified. `list` reads intent. `status` compares against locally known Git refs. `sync` clones or fetches and fast-forwards eligible checkouts. `remove NAME` preserves local work. |
| decision | `create "Title"`, `list`, `show ID` and `supersede OLD --with NEW` operate on [decision records](declaration.md#decisions). |
| migration | `create "Name"`, `generate "Name"`, `list`, `show VERSION`, `plan`, `apply` and `rollback`. See [recovery](lifecycle.md). Top-level migrate and rollback remain aliases. |

Use a credential-free HTTPS, SSH or local file URL. Keep authentication
in Git. A status of clean describes local knowledge only. In an offline plan,
`fetch` means sync may find new commits and advance the checkout.
`fast-forward` means local Git records already show new commits. If an
ignored file blocks an update, the plan reports `blocked` and `conflictPath`.
Preserve that file outside the checkout before you retry. If the incoming
revision adds a root `space.json`, manage that checkout as a separate
space instead. Sync never
switches a feature branch, rebases, stashes or resets a checkout. Inspect
skips and resolve wrong remotes manually. Review Git skill pins before
sync. An offline plan cannot preview bytes it has not fetched.

For adoption, `--config` supplies the complete declaration. Even a name-only
input uses default paths instead of inferring paths. Use `--dry-run` first.
Store decision templates outside the records directory. Before changing
filename rules, give each legacy record a verified decision header. Check
the snapshot and run `config validate` before generating a migration.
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

- For sync, look for `created` and `updated`. Directory-only sync marks pending file work and all unchecked repositories as `deferred`.
- Recursive sync errors can include the failing `root` and `phase` (`discovery`, `preflight` or `execution`). A failed repository operation reports `failed` and marks later checkouts `not_processed`.
- General sync omits clean repositories. Use `repo sync` for a complete repository receipt. Doctor can exit 0 with advisory warnings for dirty or feature branches. Missing checkouts cause drift.
- For a dirty repository, `tracked` and `untracked` indicate which kinds of changes are present. An absent flag means false.
- For repositories, check `skipped` and the reason in `status`. An `advanced` result includes the commit IDs `before` and `after`.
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
| `invalid_decision`, `invalid_decision_link` | Review [decision IDs and links](declaration.md#decisions). |
| `migration_endpoint`, `migration_history`, `rollback_blocked` | Preserve edits and [review the migration](lifecycle.md#restore-or-roll-back). |
| `resource_conflict` | Review ownership and local edits at the reported path. |
| `child_conflict` | Check the child path, owner and declaration before retrying. |
| `repo_clone`, `repo_fetch`, `skill_fetch` | Verify the remote and branch or pinned commit. |
| `repo_ignored_conflict` | Preserve the ignored file at `details.conflictPath` under `details.path` before updating Git. |
| `lock_busy` | Wait for the current writer to finish. |
