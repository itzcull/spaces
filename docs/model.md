# How Spaces works

A **space** is a folder tree with its own [declaration](declaration.md).
The [Go application](../cli/internal/app/manifest.go) reads the declaration
from `spaces.json` or the host registry. It rejects two declarations for
the same root. A nested space has a separate declaration.

The [Nix package](../package.nix) builds the CLI.
[Home Manager](../home.nix) checks registration names and root paths,
passes the registry to the CLI and runs directory-only sync.

The [snapshot](../cli/internal/app/snapshot.go) records the declaration
for [migration planning](lifecycle.md). A private journal records local
moves. Keeping these separate prevents one checkout from undoing work
that another checkout performed.

See [ADR-0001](decisions/ADR-0001-user-defined-structure.md) for the original
design and [the command reference](commands.md) for current behaviour.
[ADR-0002](decisions/ADR-0002-recursive-folder-types.md) describes the accepted
folder type model. The CLI does not support it yet.
