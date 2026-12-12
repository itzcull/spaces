import ctypes
import hashlib
import os
import sys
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


def move_exclusively(source, target):
    # POSIX rename replaces an existing destination. A preflight alone can race.
    libc = ctypes.CDLL(None, use_errno=True)
    paths = (os.fsencode(source), os.fsencode(target))
    if sys.platform == "darwin":
        result = libc.renamex_np(*paths, 4)  # RENAME_EXCL
    elif sys.platform == "linux" and hasattr(libc, "renameat2"):
        result = libc.renameat2(-100, paths[0], -100, paths[1], 1)  # AT_FDCWD, RENAME_NOREPLACE
    else:
        raise ValueError("Exclusive rename unavailable on this system")
    if result:
        code = ctypes.get_errno()
        raise OSError(code, os.strerror(code), str(target))


def migrate(root, pending, state):
    for _, moves in pending:
        before = [fingerprint(checked(root, move["from"])) for move in moves]
        entry = {"moves": moves, "before": before, "incomplete": True}
        state.data["history"].append(entry)
        state.save()
        for move in moves:
            source = checked(root, move["from"])
            target = checked(root, move["to"])
            target.parent.mkdir(parents=True, exist_ok=True)
            move_exclusively(source, target)
        entry["incomplete"] = False
        state.save()


def pending_versions(root, manifest, state):
    validate_moves(manifest)
    versions = manifest["migrations"]
    history = state.data.get("history", [])
    if history and history[-1].get("incomplete"):
        raise ValueError("Interrupted migration; run rollback")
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
