---
name: spaces-cli
description: Inspect, provision or verify a Spaces workspace.
---

Identify the selected root with `spaces config show --json`. Read `spaces --help` and the relevant command help. Use declared paths. For an inspection request, stop after `spaces inspect` and `spaces check`. Exit 1 indicates drift. Exit 2 indicates a failed operation.

Before writing, run `spaces plan --json`. Review proposed files with `spaces plan --diff` in a private terminal. Report conflicts by path and stop. Use spaces-migrations for moves. Ask for authorization before running `spaces sync`. Verify with `spaces check`. Report skipped resources. Do not commit, push or change account profiles.

Use the installed command help offline. If you have repository access, see the [command reference](https://github.com/itzcull/spaces/blob/main/docs/commands.md).
