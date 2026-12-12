# Commands

Use spaces COMMAND [TARGET]. TARGET is a registered name or a path. The
default is the current directory. Use ./ to disambiguate paths from names.

| Command | Result |
| --- | --- |
| list | Print registered names and roots. |
| init | Create a new root and synchronize its resources. |
| adopt | Declare an existing directory without moving content. |
| inspect | Show observed differences at declared paths. |
| plan | Print changes and conflicts without writing. |
| check | Report drift without writing. |
| sync | Apply safe resource changes only. |
| migrate | Apply pending moves. |
| rollback | Undo the most recent local migration. |

Use `spaces plan --diff` in a private terminal to see proposed additions
and updates. Conflicts show paths only. The command does not apply changes.

Home Manager uses `sync --directories-only`. It checks for conflicts and
creates missing declared directories. It does not write files or record
ownership. Review `spaces plan` before running a full `spaces sync`.

Use repeated --template NAME with init or adopt. Output goes to stdout.
Errors go to stderr. Exit 0 on success, 1 for drift on check, 2 for invalid
input, conflicts or failed operations. A plan can show conflicts.
