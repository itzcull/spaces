# Ownership

- Create missing declared directories. Never prune extra paths.
- Manage a file only after creating it or observing an exact match during sync.
  Update it only if its bytes still match the last synchronized copy.
- Leave local instructions, specialized skills, knowledge, child repositories
  and secrets alone. A different file at a managed path is a conflict.
- Reject links in managed paths, paths outside the root and Git metadata.
  Never merge directories. Stop before writes if any planned target conflicts.

Local state belongs to the current user and checkout. Do not put it in Git.
The key includes the path, device and directory inode. Where available, new
journals also record directory creation time to reject a reused inode.
Old journals and filesystems without creation time lack this check.
If checkout identity changes after a remount, stop. Restore the original
mount and journal together. Do not rename a journal to claim a replacement
checkout. After replacing a checkout, review the plan before a full sync.
Match the committed files to the template before claiming them. Updates
preserve ordinary permission bits.
Recursive sync also applies declarations that the parent does not list. They
can install skills and clone repositories. First review `plan --recursive`.
Only synchronize trusted declarations. Review changes to skills and policies
as carefully as executable code.
