# ADR-0011: Report folder permissions above a declared limit

## Status

Proposed. This needs a [separate format decision](../ARCHITECTURE.md#how-to-verify-changes).
The CLI does not yet support this field.

## Context

A space can contain folders that should not grant access to other users.
A user needs to detect excess permissions without changing
[ownership](../docs/ownership.md) or access. An exact mode would also
flag folders with fewer permissions than the user permits.

## Proposed decision

On macOS and Linux, allow an optional `maxMode` on a version 1 folder type.
Use a string with a leading zero and three octal digits. Each digit lists
allowed read, write and search bits for the owner, group and others, in
that order. Omission means no check. Reject the field on files.

```json
{
  "version": 1,
  "name": "atlas",
  "root": "home",
  "types": {
    "home": {"kind": "folder", "requires": {"Notes": "notes"}},
    "notes": {"kind": "folder", "maxMode": "0700"}
  }
}
```

In `check` and structural `doctor`, compare the
[permission bits](https://pkg.go.dev/io/fs#FileMode.Perm) of each existing
folder of that type, including the root. Report drift (exit 1) if any
observed bit is absent from the limit. For example, `0500` passes the
`0700` limit and `0710` fails. Compare bits, not numeric order.

Report the path, limit and observed mode in text and JSON. If a required
observation fails, report the path and cause (exit 2). Do not guess a
mode. Fail explicitly on unsupported platforms when a rule applies.
Preserve [inspection boundaries](../docs/declaration.md#nested-spaces).
Do not follow links or change how sync creates folders. Never change
permissions or ownership.

## Consequences

Existing declarations stay valid. Older readers reject the new field.
A newly created folder can fail a later check. A pass says nothing about
ownership, special mode bits, access control lists or effective access.
Review those controls separately before relying on isolation.

## Confirmation if accepted

Compare matching, narrower and broader modes in disposable spaces. Include
a numerically smaller mode that grants an extra bit. Verify unreadable
paths, links and nested roots. Compare modes and owners before and after.
