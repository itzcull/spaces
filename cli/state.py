import hashlib
import json
import os
from pathlib import Path
from tempfile import NamedTemporaryFile


def read_object(path):
    try:
        value = json.loads(path.read_text())
    except (OSError, ValueError) as error:
        raise ValueError(f"Cannot read {path}: {error}") from error
    if not isinstance(value, dict):
        raise ValueError(f"Expected a JSON object in {path}")
    return value


def digest(data):
    return hashlib.sha256(data).hexdigest()


def replace(path, data, mode=0o600):
    with NamedTemporaryFile(dir=path.parent, delete=False) as temp:
        try:
            temp.write(data)
            temp.flush()
            os.fchmod(temp.fileno(), mode)
            os.fsync(temp.fileno())
            os.replace(temp.name, path)
        finally:
            Path(temp.name).unlink(missing_ok=True)


class State:
    def __init__(self, root):
        base = Path(os.environ.get("XDG_STATE_HOME") or Path.home() / ".local/state")
        # A new checkout can reuse an old path. Never reuse its journal.
        if not root.exists():
            self.data = {}
            return
        info = root.stat()
        identity = [str(root), info.st_dev, info.st_ino, getattr(info, "st_birthtime_ns", None)]
        key = digest(json.dumps(identity).encode())
        self.path = base / "spaces" / (key + ".json")
        self.data = read_object(self.path) if self.path.exists() else {}

    def save(self):
        data = json.dumps(self.data, sort_keys=True).encode()
        if not self.path.exists() or self.path.read_bytes() != data:
            self.path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
            replace(self.path, data)
