def checked(root, relative):
    path = root
    for part in relative.split("/"):
        path /= part
        if path.is_symlink():
            raise ValueError(f"Refusing linked path: {path}")
        if path != root / relative and path.exists() and not path.is_dir():
            raise ValueError(f"Expected a directory: {path}")
    return path


def inspect_tree(root, manifest):
    changes = []
    for relative in manifest["directories"]:
        try:
            path = checked(root, relative)
        except ValueError:
            changes.append(("conflict", relative))
            continue
        if not path.is_dir():
            changes.append(("conflict" if path.exists() else "missing", relative))
    return changes
