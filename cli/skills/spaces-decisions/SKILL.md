---
name: spaces-decisions
description: Draft or supersede an operational, business or engineering decision in a space.
---

Use `spaces config show` and `spaces --help` to find the local template and available commands. Ask what choice the author made, which alternatives they considered and why they preferred this option. Ask for missing rationale. Record context, drivers, costs, consequences and sources. Leave unknown facts as open questions.

Keep a draft Proposed until the author confirms acceptance. Preserve historical text. If the choice replaces another decision, identify both records and obtain confirmation before linking them. Never allocate numbers yourself.

Run `spaces decision list` to find prior choices. Use `spaces decision create "Title" --json` and edit the body at the returned path. Keep the metadata intact. For an approved replacement, use `spaces decision supersede 001 --with 003` with the actual IDs. Verify both links with `spaces decision show ID`.

Use the installed command help offline. If you have repository access, see the [command reference](https://github.com/itzcull/spaces/blob/main/docs/commands.md).
