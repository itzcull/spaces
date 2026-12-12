import argparse
import difflib
import fcntl
import json
import os
from pathlib import Path
import subprocess
import sys

from resources import checked, inspect_tree, synchronize, validate_resources
from state import State, read_object
from migrations import migrate, pending_versions, rollback


def resolve(declaration):
    command = ["nix-instantiate", "--eval", "--strict", "--json"]
    if isinstance(declaration, Path):
        command.extend(["--argstr", "inputFile", str(declaration)])
    else:
        command.extend(["--argstr", "input", json.dumps(declaration)])
    if "SPACES_LIB" in os.environ:
        command.extend(["--argstr", "libPath", os.environ["SPACES_LIB"]])
    command.append(str(Path(__file__).parent.parent / "resolve.nix"))
    result = subprocess.run(command, stdout=subprocess.PIPE, text=True)
    if result.returncode:
        raise ValueError(f"Invalid declaration: {declaration}")
    try:
        return json.loads(result.stdout)
    except ValueError as error:
        raise ValueError("Nix returned an invalid space manifest") from error


def load(root, item):
    local = root / "space.json"
    if local.is_symlink():
        raise ValueError("Refusing linked space.json")
    if item.get("manifest") is not None:
        if local.exists():
            raise ValueError("Both host and checkout declare this space")
        return item["manifest"]
    if not local.is_file():
        raise ValueError(f"No declaration at {local}; use init or adopt")
    return resolve(local)


def resolve_target(registry, target):
    item = registry.get(target)
    path = Path(item["root"] if item else target).absolute()
    if path.is_symlink():
        raise ValueError("Refusing a linked space root")
    root = path.resolve()
    if item is None:
        for entry in registry.values():
            registered = Path(entry["root"])
            if registered.resolve() == root or (root.exists() and registered.exists()
                                                  and registered.samefile(root)):
                item = entry
                break
    if item and "home" in item:
        home = Path(item["home"])
        registered = Path(item["root"])
        if registered.resolve() != home.resolve() / registered.relative_to(home):
            raise ValueError(f"Refusing linked host path: {registered}")
    return root, item or {}


def main():
    parser = argparse.ArgumentParser(prog="spaces", description="Maintain agent spaces")
    parser.add_argument("--version", action="version", version="spaces 0.1.0")
    parser.add_argument("command", choices=["list", "inspect", "check", "plan", "init", "adopt", "sync", "migrate", "rollback"])
    parser.add_argument("target", nargs="?", default=".")
    parser.add_argument("--template", action="append")
    parser.add_argument("--directories-only", action="store_true",
                        help="Create missing directories without installing or updating files")
    parser.add_argument("--diff", action="store_true", help="Preview proposed managed text")
    args = parser.parse_args()
    if args.diff and args.command != "plan":
        parser.error("--diff requires plan")
    if args.directories_only and args.command != "sync":
        parser.error("--directories-only requires sync")
    if args.template and args.command not in ("init", "adopt"):
        parser.error("--template requires init or adopt")
    registry = read_object(Path(os.environ["SPACES_REGISTRY"]))
    if args.command == "list":
        for name, item in registry.items():
            print(name, item["root"])
        return 0

    root, item = resolve_target(registry, args.target)
    if args.command in ("init", "adopt"):
        if item.get("manifest") is not None:
            raise ValueError("Space already declared by host")
        declaration = {"templates": args.template or ["base"]}
        manifest = resolve(declaration)
        validate_resources(manifest)
        if args.command == "init":
            root.mkdir(parents=True)
        elif not root.is_dir():
            raise ValueError(f"Not a directory: {root}")
        with (root / "space.json").open("x") as file:
            file.write(json.dumps(declaration, indent=2) + "\n")
        if args.command == "adopt":
            return 0
    else:
        manifest = load(root, item)
        validate_resources(manifest)
    if args.command == "sync" and item.get("manifest") is not None and not root.exists():
        root.mkdir(parents=True)
    if args.command in ("init", "sync", "migrate", "rollback"):
        directory = os.open(root, os.O_RDONLY | os.O_DIRECTORY)
        try:
            fcntl.flock(directory, fcntl.LOCK_EX | fcntl.LOCK_NB)
            return execute(args.command, root, manifest, args.directories_only)
        finally:
            os.close(directory)
    return execute(args.command, root, manifest, show_diff=args.diff)


def show_change(root, relative, status, proposed):
    current = "" if status == "create" else checked(root, relative).read_bytes().decode()
    for line in difflib.unified_diff(current.splitlines(True), proposed.splitlines(True),
                                     fromfile="current/" + relative, tofile="proposed/" + relative):
        print(line, end="" if line.endswith("\n") else "\n\\ No newline at end of file\n")


def execute(command, root, manifest, directories_only=False, show_diff=False):
    state = State(root)
    if command == "rollback":
        rollback(root, manifest, state)
        return 0
    pending = pending_versions(root, manifest, state)
    for number, moves in pending:
        for move in moves:
            print(f"move v{number} {move['from']} -> {move['to']}")
    if pending and command == "sync":
        raise ValueError("Pending moves require explicit migration")
    changes = inspect_tree(root, manifest, state)
    if command == "migrate":
        if any(status == "conflict" for status, _ in changes):
            raise ValueError("Resolve resource conflicts before migration")
        migrate(root, pending, state)
        return 0
    if command in ("init", "sync"):
        synchronize(root, manifest, state, changes, directories_only)
    for status, path in changes:
        if command == "plan" and status == "missing":
            status = "mkdir"
        if directories_only and status in ("create", "update"):
            print(f"Deferred {status} {path}; review with spaces plan at {root}", file=sys.stderr)
        else:
            print(status, path)
        if show_diff and status in ("create", "update"):
            show_change(root, path, status, manifest["files"][path])
    if command == "check":
        return int(bool(changes or pending))


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, OSError) as error:
        print(f"spaces: {error}", file=sys.stderr)
        sys.exit(2)
