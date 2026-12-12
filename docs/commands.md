# Commands

Use `spaces COMMAND [TARGET]`. The target is a registered name or a path.
The default is the current directory. Use `./` to force a path. For commands
with a required argument, use `--space NAME` or `--config PATH` to select
the space. Do not combine selectors. An explicit configuration normally
selects the directory containing it. For init and adopt, specify a target
and use `--config` to copy a reviewed input into the root. Repeat
`--template NAME` instead to create an unversioned declaration.

| Space command | Effect |
| --- | --- |
| list | Print registered names and roots. An empty registry has no entries. |
| init | Create a new root, declaration and resources. Refuse an existing root. |
| adopt | Record the layout of an existing directory. Do not move or install content. |
| inspect | Report differences at declared paths. |
| plan | Preview changes. Use --diff in a private terminal to see managed text. |
| check | Report drift without writing. |
| sync | Reconcile directories, skills and repositories. Never execute migrations. |
| doctor | Diagnose readiness and suggest next steps. Do not repair files. |

Only list, plan, sync and check support `--recursive`. Review
`spaces plan --recursive` before creating missing children with
`spaces sync --recursive`. A child owns its own space.json. It does not
inherit parent conventions. Recursive sync checks the tree before writing.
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
| skill | `add ./skills/research` or `add URL --ref REV` registers a source. Git revisions resolve to commits. `list` inspects installed files offline. `sync` installs only skills. `remove NAME` stops management. |
| repo | `add URL [--branch NAME]` uses the remote default unless specified. `list` reads intent. `status` compares against locally known Git refs. `sync` clones or fetches and fast-forwards eligible checkouts. `remove NAME` preserves local work. |
| decision | `create "Title"`, `list`, `show ID` and `supersede OLD --with NEW` operate on [decision records](declaration.md#decisions). |
| migration | `create "Name"`, `generate "Name"`, `list`, `show VERSION`, `plan`, `apply` and `rollback`. See [recovery](lifecycle.md). Top-level migrate and rollback remain aliases. |

Use a credential-free HTTPS, SSH or local file URL. Keep authentication
in Git. A status of clean describes local knowledge only. Sync never
switches a feature branch, rebases, stashes or resets a checkout. Inspect
skips and resolve wrong remotes manually. Review Git skill pins before
sync. An offline plan cannot preview bytes it has not fetched.

## Automation

Use `--json` for a single result on stdout. Read `code`, `items` and, when
present, `data`, `root`, `source` and `error`. A plan can succeed and
report conflicts. Check each item's status before authorizing a write.
Exit 0 means success. Exit 1 reports drift on check or doctor. Exit 2
reports invalid input or a failed operation. Use `--version` for the build.
