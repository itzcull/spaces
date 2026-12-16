# Ownership

- `spaces sync` creates missing required folders. It never removes extra paths.
- If a file or symbolic link blocks a required folder, sync stops before writing.
- Sync leaves your files unchanged. Only an explicit [migration](lifecycle.md)
  can move folders. Spaces does not merge folders or move nested spaces.
- Review `spaces plan --recursive` before you sync a tree. Each
  [nested space](declaration.md#nested-spaces) owns its folders.

Local state belongs to the current user and checkout. Do not put it in Git.
The key includes the path, device and directory inode. Where available, new
journals also record directory creation time to reject a reused inode.
Old journals and filesystems without creation time lack this check.
If checkout identity changes after a remount, stop. Restore the original
mount and journal together. Do not rename a journal to claim a replacement
checkout. After replacing a checkout, review the plan before a full sync.
