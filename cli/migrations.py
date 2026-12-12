from resources import checked


def pending_versions(root, manifest, state):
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
            completed.append(target.exists())
        if all(completed) and not pending:
            history.append({"moves": moves})
        elif any(completed):
            raise ValueError(f"Incomplete or out-of-order migration v{number}")
        else:
            pending.append((number, moves))
    state.data["history"] = history
    return pending
