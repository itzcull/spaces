import argparse
import json
import os
from pathlib import Path
import subprocess
import sys

from resources import inspect_tree


def resolve(declaration):
    if not isinstance(declaration, dict):
        raise ValueError("Expected a declaration object")
    command = ["nix-instantiate", "--eval", "--strict", "--json",
               "--argstr", "input", json.dumps(declaration)]
    if "SPACES_LIB" in os.environ:
        command.extend(["--argstr", "libPath", os.environ["SPACES_LIB"]])
    command.append(str(Path(__file__).parent.parent / "resolve.nix"))
    result = subprocess.run(command, stdout=subprocess.PIPE, text=True)
    if result.returncode:
        raise ValueError("Invalid declaration")
    return json.loads(result.stdout)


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
    return resolve(json.loads(local.read_text()))


def main():
    parser = argparse.ArgumentParser(prog="spaces", description="Maintain agent spaces")
    parser.add_argument("--version", action="version", version="spaces 0.1.0")
    parser.add_argument("command", choices=["list", "inspect", "check", "plan"])
    parser.add_argument("target", nargs="?", default=".")
    args = parser.parse_args()
    registry = json.loads(Path(os.environ["SPACES_REGISTRY"]).read_text())
    if args.command == "list":
        for name, item in registry.items():
            print(name, item["root"])
        return 0

    item = registry.get(args.target, {})
    root = Path(item.get("root", args.target)).absolute()
    if root.is_symlink():
        raise ValueError("Refusing a linked space root")
    root = root.resolve()
    manifest = load(root, item)
    changes = inspect_tree(root, manifest)
    for status, path in changes:
        if args.command == "plan" and status == "missing":
            status = "mkdir"
        print(status, path)
    if args.command == "check":
        return int(bool(changes))


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, OSError) as error:
        print(f"spaces: {error}", file=sys.stderr)
        sys.exit(2)
