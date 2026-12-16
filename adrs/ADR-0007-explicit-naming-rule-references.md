# ADR-0007: Write naming rules inline and reference shared rules explicitly

## Status

Accepted. Breaking change to version 1.

- Date: 2026-12-17
- Decider: Will Cullen
- Supersedes [ADR-0006](ADR-0006-literal-type-names.md) only for how a type
  supplies a naming rule. Literal names and whole-name matching still apply.

## Context

[ADR-0006](ADR-0006-literal-type-names.md#decision) requires a key even
for a rule that only one type uses. To understand that type, the reader
must find the expression elsewhere. Allowing inline rules makes a bare
string ambiguous: `slug` is both a valid key and a valid expression.

## Decision

On a file or folder type, a `namingRule` string is always a nonempty
[Go regular expression](https://pkg.go.dev/regexp/syntax). To reuse a
rule, supply an object with exactly one field: `$ref`.

Accept only the local [JSON Pointer fragment](https://www.rfc-editor.org/rfc/rfc6901#section-6)
`#/namingRules/<key>`. The key must exist in this declaration's
`namingRules` map. Its value must be an expression string. Reject other
targets, extra fields and reference chains. Never fetch a reference.

Keep `name` for exact text. Reject a type with both `name` and `namingRule`.
Omit both to allow any name.

```json
{
  "version": 1,
  "name": "studio",
  "root": "home",
  "namingRules": {"slug": "[a-z]+(-[a-z]+)*"},
  "types": {
    "home": {"kind": "folder", "accepts": ["project", "index"]},
    "index": {"kind": "file", "extensions": ["md"], "name": "README"},
    "project": {"kind": "folder", "namingRule": {"$ref": "#/namingRules/slug"}, "accepts": ["note", "invoice"]},
    "note": {"kind": "file", "extensions": ["md"], "namingRule": {"$ref": "#/namingRules/slug"}},
    "invoice": {"kind": "file", "extensions": ["pdf"], "namingRule": "INV-[0-9]{6}"}
  }
}
```

## Rationale

- **Look up a key first.** Adding a shared rule could change the meaning
  of an existing string without changing the type.
- **Reserve a string prefix.** A pointer would be shorter, but some
  expressions would need an escape convention.
- **Use an object.** References take more space, but the JSON value alone
  tells the reader whether to look up a rule. All strings remain available
  for expressions.

## Consequences

An old `"namingRule": "slug"` now matches only the text `slug`. Validation
cannot infer the old intent. Review [declarations and snapshots](../docs/declaration.md#upgrade-existing-declarations)
before writing. The [registry proposal](ADR-0004-type-registry.md) is a
separate decision.

## Confirmation

Check both forms through the [schema and CLI](../schema/schema_test.go).
A string must keep its meaning when a rule with the same key exists.
Reject invalid expressions, malformed references and missing keys before
writes. Preserve both forms in configuration output and snapshots.
