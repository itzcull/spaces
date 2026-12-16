# Spaces and templates

A space is one directory tree for one purpose. Its root owns the declaration.
A template supplies reusable resources. A manifest is the resolved set of
directories and files for one space. A skill describes a task. A policy sets
rules for work. Installing a policy does not enforce permissions.

An external launcher selects the account. Multiple tools can use the same
space. Spaces never copies credentials or interprets a child repository as
configuration.

## Decision: separate the declaration from the machine

**Superseded.** The original Nix library resolved both portable and host
declarations. This required Nix even for a standalone checkout.

## Decision: resolve space.json in Go

The [Go application](../cli/internal/app/config.go) validates declarations and resolves templates
for both checkout and host sources. It rejects two declarations for one
root. The executable embeds templates and skills for offline use. Changes
to bundled assets require a new build.

The [Nix package](../package.nix) builds the CLI.
[Home Manager](../home.nix) checks registration names and root paths,
passes the registry to the CLI and runs directory-only sync.
The flake no longer exports `lib`. If you used `spaces.lib.resolve`,
pass the original declaration as `programs.spaces.instances.<name>.declaration`
or save it as `space.json`. For a legacy declaration, use
`spaces config show ROOT --json | jq '.data'` to inspect the resolved manifest.
See the [declaration tests](../tests/declarations.sh) and
[upgrade fixtures](../tests/compatibility.sh).

The [snapshot](../cli/internal/app/snapshot.go) records portable intent. A machine-local
journal records execution. Combining them would give another checkout
permission to undo work it did not perform. Keep the journal private.

## Decision: let each space define its own structure

**Accepted. Not implemented.** See [ADR-0001](decisions/ADR-0001-user-defined-structure.md).
