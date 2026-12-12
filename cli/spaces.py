import argparse
import json
import os
from pathlib import Path
import sys


def main():
    parser = argparse.ArgumentParser(prog="spaces", description="Maintain agent spaces")
    parser.add_argument("--version", action="version", version="spaces 0.1.0")
    parser.add_argument("command", choices=["list"])
    args = parser.parse_args()
    registry = json.loads(Path(os.environ["SPACES_REGISTRY"]).read_text())
    if args.command == "list":
        for name, item in registry.items():
            print(name, item["root"])
        return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, OSError) as error:
        print(f"spaces: {error}", file=sys.stderr)
        sys.exit(2)
