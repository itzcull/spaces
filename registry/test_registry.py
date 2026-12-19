import hashlib
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

REGISTRY = Path(__file__).resolve().parent
REVISION = "a" * 40
PUBLISHER = "example/registry"


class PublishedLayouts(unittest.TestCase):
    def test_starter_uses_the_published_skill_types(self):
        starter = json.loads((REGISTRY / "spaces/agent-skills/spaces.json").read_bytes())
        bundle = json.loads((REGISTRY / "types/skill-collection/2.0.0.json").read_bytes())
        for key, rule in bundle["types"].items():
            self.assertEqual(starter["types"][key], rule)


class CollectionPolicy(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.skills = self.root / "skills"
        self.skills.mkdir()
        bundle = Path("types/skill-collection/2.0.0.json")
        data = (REGISTRY / bundle).read_bytes()
        self.local = self.root / ".spaces/types/registry.json"
        self.local.parent.mkdir(parents=True)
        self.local.write_bytes(data)
        self.pin = {
            "url": f"https://raw.githubusercontent.com/{PUBLISHER}/{REVISION}/registry/{bundle}",
            "release": "2.0.0",
            "sha256": hashlib.sha256(data).hexdigest(),
            "types": ["skill-collection"],
        }
        self.config = {
            "version": 1,
            "name": "sample",
            "imports": {"registry": self.pin},
            "root": "repo",
            "types": {"repo": {"kind": "folder", "requires": {"skills": "registry-skill-collection"}}},
            "exclude": ["docs", "skills/.gitkeep"],
        }

    def policy(self):
        (self.root / "spaces.json").write_text(json.dumps(self.config))
        return subprocess.run(
            [sys.executable, "-I", REGISTRY / "validate-policy.py", REVISION, PUBLISHER],
            cwd=self.root, capture_output=True, text=True,
        )

    def test_allows_repository_specific_exclusions(self):
        result = self.policy()
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_rejects_a_modified_bundle_even_with_an_updated_digest(self):
        data = self.local.read_bytes() + b"\n"
        self.local.write_bytes(data)
        self.pin["sha256"] = hashlib.sha256(data).hexdigest()
        self.assertIn("Local bundle differs", self.policy().stderr)

    def test_requires_the_workflow_revision(self):
        self.pin["url"] = self.pin["url"].replace(REVISION, "main")
        self.assertIn("imports.registry", self.policy().stderr)

    def test_rejects_an_unused_bundle(self):
        self.config["types"]["repo"].pop("requires")
        self.assertIn("root must require skills", self.policy().stderr)

    def test_rejects_hidden_skills(self):
        for path in ("skills/hidden", "Skills", "SKILLS/hidden"):
            with self.subTest(path=path):
                self.config["exclude"] = [path]
                self.assertIn("Do not exclude", self.policy().stderr)

    def test_rejects_an_independent_space_at_the_collection_root(self):
        (self.skills / "spaces.json").write_text("{}")
        self.assertIn("nested space", self.policy().stderr)

    def test_rejects_a_linked_collection(self):
        self.skills.rmdir()
        self.skills.symlink_to(self.root)
        self.assertIn("real skills directory", self.policy().stderr)

    def test_rejects_a_different_type_from_the_same_bundle(self):
        self.pin["types"] = ["skill"]
        self.assertIn("imports.registry", self.policy().stderr)

    def test_rejects_a_different_publisher(self):
        self.pin["url"] = self.pin["url"].replace(PUBLISHER, "other/registry")
        self.assertIn("imports.registry", self.policy().stderr)

    def test_allows_plain_instructions_and_arbitrary_support_files(self):
        directory = self.skills / "sample"
        directory.mkdir()
        (directory / "LICENSE").touch()
        (directory / "more").mkdir()
        (directory / "more" / "file.xyz").touch()
        (directory / "SKILL.md").write_text("Just text.")
        result = self.policy()
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_requires_a_regular_file_with_the_exact_name(self):
        directory = self.skills / "sample"
        directory.mkdir()
        self.assertIn("SKILL.md", self.policy().stderr)
        (directory / "skill.md").touch()
        self.assertIn("SKILL.md", self.policy().stderr)
        (directory / "skill.md").unlink()
        (directory / "SKILL.md").symlink_to(self.local)
        self.assertIn("SKILL.md", self.policy().stderr)

    def test_rejects_a_linked_skill(self):
        (self.root / "SKILL.md").touch()
        (self.skills / "sample").symlink_to(self.root)
        self.assertNotEqual(self.policy().returncode, 0)

    def test_rejects_a_skill_that_starts_a_nested_space(self):
        directory = self.skills / "sample"
        directory.mkdir()
        (directory / "SKILL.md").touch()
        (directory / "spaces.json").write_text("{}")
        self.assertIn("nested space", self.policy().stderr)

    def test_rejects_oversized_instructions(self):
        directory = self.skills / "sample"
        directory.mkdir()
        (directory / "SKILL.md").write_bytes(b"x" * (256 * 1024 + 1))
        self.assertIn("size limit", self.policy().stderr)
