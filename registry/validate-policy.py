"""Check the collection's policy against the trusted registry checkout."""

import hashlib
import json
import os
import re
import sys
from pathlib import Path

BUNDLE = Path("types/skill-collection/2.0.0.json")


def verify_bundle(revision: str, publisher: str) -> dict:
    if not re.fullmatch("[0-9a-f]{40}", revision):
        sys.exit("Pin the registry to a full commit SHA")
    published = (Path(__file__).resolve().parent / BUNDLE).read_bytes()
    expected = {
        "types": ["skill-collection"],
        "release": BUNDLE.stem,
        "sha256": hashlib.sha256(published).hexdigest(),
        "url": f"https://raw.githubusercontent.com/{publisher}/{revision}/registry/{BUNDLE}",
    }
    local = Path(".spaces/types/registry.json")
    if local.resolve() != Path.cwd() / local or not local.is_file():
        sys.exit("Expected a regular .spaces/types/registry.json without symbolic links")
    if local.stat().st_size != len(published) or local.read_bytes() != published:
        sys.exit("Local bundle differs from the pinned registry release")

    return expected


def check_collection() -> None:
    skills = Path("skills")
    if skills.is_symlink() or not skills.is_dir():
        sys.exit("Expected a real skills directory")
    if os.path.lexists(skills / "spaces.json"):
        sys.exit("The collection cannot be a nested space")

    total = 0
    with os.scandir(skills) as entries:
        for count, entry in enumerate(entries, start=1):
            if count > 1024:
                sys.exit("Too many entries in skills/")
            if entry.name == ".gitkeep" and entry.is_file(follow_symlinks=False):
                continue
            if entry.name.startswith(".") or not entry.is_dir(follow_symlinks=False):
                sys.exit(f"Expected a skill directory at {entry.path!r}")
            directory = Path(entry.path)
            if os.path.lexists(directory / "spaces.json"):
                sys.exit(f"A skill cannot be a nested space: {entry.path!r}")
            path = directory / "SKILL.md"
            # A path lookup alone accepts skill.md on case-insensitive volumes.
            with os.scandir(directory) as children:
                if not any(
                    child.name == path.name and child.is_file(follow_symlinks=False)
                    for child in children
                ):
                    sys.exit(f"Expected a regular file at {str(path)!r}")
            size = path.stat().st_size
            if size > 256 * 1024:
                sys.exit(f"{str(path)!r} exceeds the SKILL.md size limit")
            total += size
            if total > 16 * 1024 * 1024:
                sys.exit("Combined SKILL.md size exceeds the collection limit")


def check_policy(revision: str, publisher: str) -> None:
    expected = verify_bundle(revision, publisher)
    declaration = Path("spaces.json")
    if declaration.is_symlink() or not declaration.is_file():
        sys.exit("Expected a regular spaces.json")
    if declaration.stat().st_size > 1024 * 1024:
        sys.exit("spaces.json exceeds 1 MiB")
    try:
        config = json.loads(declaration.read_text(encoding="utf-8"))
    except (ValueError, OSError) as error:
        sys.exit(f"Cannot read spaces.json: {error}")
    if config.get("imports", {}).get("registry") != expected:
        sys.exit("Pin imports.registry to the workflow's skill-collection release")
    root = config["types"][config["root"]]
    if root.get("requires", {}).get("skills") != "registry-skill-collection":
        sys.exit("The root must require skills as registry-skill-collection")
    for excluded in config.get("exclude", []):
        path = Path(excluded)
        if path.parts and path.parts[0].casefold() == "skills" and excluded != "skills/.gitkeep":
            sys.exit("Do not exclude skills or its contents")

    check_collection()


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit("Usage: validate-policy.py COMMIT_SHA OWNER/REPOSITORY")
    try:
        check_policy(sys.argv[1], sys.argv[2])
    except (KeyError, TypeError, AttributeError):
        sys.exit("Invalid declaration. Run spaces config validate.")
