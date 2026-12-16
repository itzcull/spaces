# ADR-0006: Use literal names for exact matches

## Status

Accepted. [ADR-0007](ADR-0007-explicit-naming-rule-references.md)
supersedes the bare key syntax in this decision and example. The literal
meaning of `name` still applies.

- Date: 2026-12-17
- Decider: Will Cullen
- Supersedes the inline expression decision in [ADR-0005](ADR-0005-naming-rules.md)
  and the earlier meaning of a type's `name` in [ADR-0003](ADR-0003-named-patterns.md)
  and [ADR-0002](ADR-0002-recursive-folder-types.md).

## Context

A user who specifies `"name": "v1.0"` expects exactly that name.
As a [Go regular expression](https://pkg.go.dev/regexp/syntax), the dot
also matches the letter in `v1x0`. A name such as `draft[` is not even
a valid expression. Guessing from punctuation cannot distinguish intent.

## Decision

- On a type, `name` means a nonempty, case-sensitive literal. Never
  interpret it as an expression or a reference. The space name is unchanged.
- For a pattern, define a Go regular expression in `namingRules` and
  select its key with `namingRule`, even for a single use. Reject
  `patterns` and `pattern` in declarations.
- Allow neither field or exactly one. Compare the entire folder name,
  the entire filename without its extension, or the space name for the root.
  Use the same rule when checking required children and generated names.

### Example

The folder name includes a literal dot. Only the file type accepts a
range of names.

```json
{
  "version": 1,
  "name": "studio",
  "root": "workspace",
  "namingRules": {"number": "[0-9]+"},
  "types": {
    "workspace": {"kind": "folder", "requires": {"v1.0": "release"}},
    "release": {"kind": "folder", "name": "v1.0", "accepts": ["report"]},
    "report": {"kind": "file", "extensions": ["pdf"], "namingRule": "number"}
  }
}
```

## Consequences

One-off expressions need a key. Readers can now tell which names are
exact without knowing regular expression syntax. Keeping version 1
means the CLI cannot detect old inline expressions by their version.
Users must review declarations and [baselines](../docs/lifecycle.md#establish-a-baseline)
before upgrading. Do not infer moves or rewrite user files.

## Confirmation

Test punctuation in literal file and folder names, including text that
cannot compile as a regular expression. Verify whole-name matching for
rules, rejection of conflicting fields, and [schema agreement](../schema/schema_test.go).
