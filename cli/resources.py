import os
from pathlib import Path
import unicodedata

from state import digest, replace


def path_key(relative):
    return Path(unicodedata.normalize("NFD", relative.casefold()))


def validate_resources(manifest):
    # Nix lowercases ASCII only. Mac volumes can also equate Unicode spellings.
    paths = [*manifest["files"], *manifest["directories"]]
    keys = {path_key(path) for path in paths}
    parents = {parent for key in keys for parent in key.parents}
    if len(keys) != len(paths) or any(path_key(file) in parents for file in manifest["files"]):
        raise ValueError("Conflicting resource paths after Unicode normalization")


def checked(root, relative):
    path = root
    for part in relative.split("/"):
        path /= part
        if path.is_symlink():
            raise ValueError(f"Refusing linked path: {path}")
        if path.is_dir() and os.path.lexists(path / ".git"):
            raise ValueError(f"Refusing child repository: {path}")
        if path != root / relative and path.exists() and not path.is_dir():
            raise ValueError(f"Expected a directory: {path}")
    return path


def inspect_tree(root, manifest, state):
    changes = []
    for relative in manifest["directories"]:
        try:
            path = checked(root, relative)
        except ValueError:
            changes.append(("conflict", relative))
            continue
        if not path.is_dir():
            changes.append(("conflict" if path.exists() else "missing", relative))
    for relative, text in manifest["files"].items():
        try:
            path = checked(root, relative)
        except ValueError:
            changes.append(("conflict", relative))
            continue
        if not path.exists():
            changes.append(("create", relative))
        elif not path.is_file():
            changes.append(("conflict", relative))
        else:
            data = path.read_bytes()
            if text.encode() != data:
                owned = state.data.get("files", {}).get(relative) == digest(data)
                changes.append(("update" if owned else "conflict", relative))
    return changes


def synchronize(root, manifest, state, changes, directories_only):
    if any(status == "conflict" for status, _ in changes):
        raise ValueError(f"Conflicting resources: {changes}")
    files = manifest["files"]
    for action, relative in changes:
        path = checked(root, relative)
        if action == "missing":
            path.mkdir(exist_ok=True, parents=True)
        elif directories_only:
            continue
        elif action == "create":
            path.parent.mkdir(exist_ok=True, parents=True)
            with path.open("xb") as output:
                output.write(files[relative].encode())
        elif action == "update":
            if digest(path.read_bytes()) != state.data["files"][relative]:
                raise ValueError(f"File changed during synchronization: {path}")
            replace(path, files[relative].encode(), path.stat().st_mode & 0o777)
    if directories_only:
        return
    if files or "files" in state.data:
        state.data["files"] = {key: digest(text.encode()) for key, text in files.items()}
    if "files" in state.data or state.data.get("history"):
        state.save()
