# How Spaces works

A **space** is a folder tree with its own [declaration](declaration.md).
The [Go application](../internal/app/manifest.go) reads the declaration
from `spaces.json` at the root. A nested space has a separate declaration.

The [snapshot](../internal/app/snapshot.go) records the declaration
for [migration planning](lifecycle.md). A private journal records local
moves. Keeping these separate prevents one checkout from undoing work
that another checkout performed.

See [ADR-0001](decisions/ADR-0001-user-defined-structure.md) for the original
design and [the command reference](commands.md) for current behaviour.
[ADR-0002](decisions/ADR-0002-recursive-folder-types.md) explains why
folder types define their own contents.
