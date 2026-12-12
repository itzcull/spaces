import hashlib
import json
from pathlib import Path

from resources import checked


def fingerprint(path):
    if path.is_symlink() or path.name.casefold() == ".git":
        raise ValueError(f"Refusing linked or Git content: {path}")
    if path.is_file():
        with path.open("rb") as stream:
            return hashlib.file_digest(stream, "sha256").hexdigest()
    if not path.is_dir():
        raise ValueError(f"Not a regular file or directory: {path}")
    children = [(p.name, fingerprint(p)) for p in sorted(path.iterdir())]
    return hashlib.sha256(json.dumps(children).encode()).hexdigest()


def validate_moves(manifest):
    paths = []
    for moves in manifest["migrations"]:
        for move in moves:
            for relative in (move["from"], move["to"]):
                path = Path(relative.casefold())
                if any(path.is_relative_to(other) or other.is_relative_to(path)
                       for other in paths):
                    raise ValueError(f"Overlapping move at {relative}")
                for key in [*manifest["files"], *manifest["directories"]]:
                    managed = Path(key.casefold())
                    if managed.is_relative_to(path) or (key in manifest["files"]
                                                         and path.is_relative_to(managed)):
                        raise ValueError(f"Move overlaps managed resource: {key}")
                paths.append(path)


def pending_versions(root, manifest, state):
    validate_moves(manifest)
    versions = manifest["migrations"]
    history = state.data.get("history", [])
    if versions[:len(history)] != [entry["moves"] for entry in history]:
        raise ValueError("Applied migrations changed; restore the original declaration")
    pending = []
    for number, moves in enumerate(versions, 1):
        if number <= len(history):
            continue
        completed = []
        for move in moves:
            source = checked(root, move["from"])
            target = checked(root, move["to"])
            if source.exists() == target.exists():
                raise ValueError(f"Expected exactly one of {source} and {target}")
            if source.exists():
                fingerprint(source)
            completed.append(target.exists())
        if all(completed) and not pending:
            history.append({"moves": moves})
        elif any(completed):
            raise ValueError(f"Incomplete or out-of-order migration v{number}")
        else:
            pending.append((number, moves))
    state.data["history"] = history
    return pending
