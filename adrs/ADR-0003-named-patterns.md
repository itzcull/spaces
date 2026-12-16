# ADR-0003: Share name patterns within a space

## Status

Accepted. [ADR-0005](ADR-0005-naming-rules.md) supersedes the concept and
field names only. [ADR-0006](ADR-0006-literal-type-names.md) replaces
inline expressions with literal names.

- Date: 2026-12-16
- Decider: Will Cullen

## Context

[ADR-0002](ADR-0002-recursive-folder-types.md#decision) lets both folder
and file types constrain names. When several types use the same regular
expression, each copy must change together. A user needs to define the
rule once without changing existing declarations.

## Decision

Add an optional `patterns` map to version 1 of `spaces.json`. Each key
follows the type key rules. Each value is a nonempty
[Go regular expression](https://pkg.go.dev/regexp/syntax).

A folder or file type can use `pattern` to reference one key. Keep `name`
for inline expressions. Allow neither field, but reject both together.
Reject unknown references and invalid expressions, even in unused patterns.

Apply the same match to the whole folder name or filename without its
extension. The root type checks the space name. References are local to
one declaration. A nested space inherits nothing.

## Considered options

- **Repeat inline expressions.** No format change, but copies can diverge.
- **Interpret some `name` strings as keys.** Adding a key could change
  the meaning of a valid expression such as `slug`.
- **Use a separate reference field.** The reader can distinguish a key
  from an expression without looking it up. Older CLIs reject the new fields.

## Consequences

Keep definitions and references in configuration output and
[snapshots](../docs/lifecycle.md#establish-a-baseline). A change to one
pattern can affect several types. Show that change in `config diff`.
Do not add imports or expression interpolation. [ADR-0004](ADR-0004-type-registry.md)
proposes a separate decision for imports.

## Confirmation

- Check that the [schema and CLI](../schema/schema_test.go) accept named
  patterns and existing inline expressions.
- Check that one rule applies to folder and file names. Reject partial
  matches, unknown keys and conflicting rules.
- Change only the expression. Check that the change appears in `config diff`.
