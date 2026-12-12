# Spaces and templates

A space is one directory tree for one purpose. Its root owns the declaration.
A template supplies reusable resources. A manifest is the resolved set of
directories and files for one space. A skill describes a task. A policy sets
rules for work. Installing a policy does not enforce permissions.

An external launcher selects the account. Multiple tools can use the same
space. Spaces never copies credentials or interprets a child repository as
configuration.

## Decision: separate the declaration from the machine

Keep the reusable definition in Nix and the portable selection in space.json.
A host can supply a complete Nix declaration instead. Reject two owners of one
root. This costs a Nix dependency but lets both interfaces use one resolver.
