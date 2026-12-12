import hashlib
import json
import os
from pathlib import Path
from tempfile import NamedTemporaryFile


def digest(data):
    return hashlib.sha256(data).hexdigest()


def replace(path, data):
    with NamedTemporaryFile(dir=path.parent, delete=False) as temp:
        try:
            temp.write(data)
            temp.flush()
            os.fsync(temp.fileno())
            os.replace(temp.name, path)
        finally:
            Path(temp.name).unlink(missing_ok=True)


class State:
    def __init__(self, root):
        base = Path(os.environ.get("XDG_STATE_HOME") or Path.home() / ".local/state")
        self.path = base / "spaces" / (digest(os.fsencode(root)) + ".json")
        self.data = json.loads(self.path.read_text()) if self.path.exists() else {}

    def save(self):
        data = json.dumps(self.data, sort_keys=True).encode()
        if not self.path.exists() or self.path.read_bytes() != data:
            self.path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
            replace(self.path, data)
