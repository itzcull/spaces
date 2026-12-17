# ADR-0008: Declare non-secret environment settings in version 1

## Status

Accepted. Optional addition to version 1.

- Date: 2026-12-17
- Decider: Will Cullen

## Context

A space needs portable settings that a user can review with its structure.
A checkout path can change. Reading a declaration must not change the caller's
environment or run code.

## Decision

Allow an optional `environment` object in `spaces.json`. Map each variable
name to a string. Match names against `^[A-Za-z_][A-Za-z0-9_]*$`. Reserve
`SPACE_ROOT`, `SPACE_NAME` and `HOME`. Allow empty strings. Reject nulls,
non-string values and strings that contain a NUL character.

Keep each declaration independent. Store the original strings in snapshots.
Only activation lookup may substitute the selected space's root and name.
Never evaluate shell code. Validation does not grant permission to activate.

## Rationale

A map gives each variable one value. A list of assignments would need rules
for duplicates and quoting. A shell script would require execution to discover
the settings. Keeping the field optional avoids rewriting existing declarations.

## Consequences

Existing declarations remain valid. Older versions reject the new field.
Upgrade all readers before adding it. Configuration output and snapshots can
expose these strings. Never store secrets in the declaration.

## Confirmation

Check the [schema and CLI](../schema/schema_test.go) against the same inputs.
Verify that errors identify invalid settings without printing their values.
Check that moving a space does not require editing the declaration.
