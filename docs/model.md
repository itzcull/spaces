# Spaces and templates

A space is one directory tree for one purpose. Its root owns the declaration.
A template supplies reusable resources. A manifest is the resolved set of
directories and files for one space. A skill describes a task. A policy sets
rules for work. Installing a policy does not enforce permissions.

An external launcher selects the account. Multiple tools can use the same
space. Spaces never copies credentials or interprets a child repository as
configuration.

## Decision: separate the declaration from the machine

**Superseded for runtime resolution.** Keep the reusable definition in Nix and the portable selection in space.json.
A host can supply a complete Nix declaration instead. Reject two owners of one
root. This costs a Nix dependency but lets both interfaces use one resolver.

## Decision: resolve space.json in the CLI

**Implemented on the standalone branch.** The previous approach required
Nix even when no host configuration was present. Use the [Go resolver](../cli/config.go)
for both checkout and host declarations. Embed templates and skills in
the executable. This makes offline operation possible. Changes to bundled
assets now require a new build. Keep the exported Nix library for legacy
consumers. Verify both interfaces against [compatibility fixtures](../tests/compatibility.sh).

The [snapshot](../cli/snapshot.go) records portable intent. A machine-local
journal records execution. Combining them would give another checkout
permission to undo work it did not perform. Keep the journal private.
