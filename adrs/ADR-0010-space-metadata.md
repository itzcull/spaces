# ADR-0010: Store space metadata as literal strings

## Status

Proposed. This needs a [separate format decision](../ARCHITECTURE.md#how-to-verify-changes).
The CLI does not yet support this field.

## Context

A launcher needs a colour and a session label for each space. These are
display settings. Putting them in the [environment](ADR-0008-declared-environment.md)
would pass them to every child process. A separate file would require
another rule for finding the correct space.

## Proposed decision

Allow an optional top-level `metadata` map in version 1. Use the existing
[type key rules](../docs/declaration.md#fields). Accept strings, including
empty strings. Reject duplicate keys, nulls, NUL characters and other value
types. Do not assign a meaning to any key.

```json
{
  "version": 1,
  "name": "atlas",
  "root": "home",
  "metadata": {"color": "#336699", "session-label": "Field notes"},
  "types": {"home": {"kind": "folder"}}
}
```

Keep the literal strings in configuration output, comparisons and
[snapshots](../internal/app/snapshot.go). Never expand, execute, export or
inherit them. Metadata cannot change folder ownership.

For a single string, use `spaces get PROPERTY [TARGET]`. Use the
[activation selectors](../docs/commands.md#activation) without activation.
Use dot-separated object keys, for example `metadata.color`. Read only
the selected declaration, never host variables. Print the string and a
newline or return it in JSON `data`. Return 0 even for an empty string.
Return 1 for a missing property and 2 for an invalid declaration, selector
or non-string result. Give each failure a distinct reason.

## Consequences

Arbitrary JSON would support richer data but would require rules for arrays
and non-string output. Revisit this limit when a consumer needs structured
values. Existing declarations stay valid. Older readers reject the new field.
Do not store secrets. Even a metadata edit changes the
[approval digest](ADR-0009-activation-trust.md).

## Confirmation if accepted

Check schema and CLI agreement. Query missing and empty values from a
nested directory. Verify that a child space cannot see its parent's labels.
Confirm that shell expressions remain literal and do not affect activation.
