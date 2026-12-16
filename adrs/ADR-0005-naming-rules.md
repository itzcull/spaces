# ADR-0005: Call shared name checks naming rules

## Status

Accepted. Implementation pending. See the [declaration guide](../docs/declaration.md#name-patterns)
for the syntax the CLI supports today.

- Date: 2026-12-17
- Decider: Will Cullen
- Supersedes [ADR-0003](ADR-0003-named-patterns.md) for the concept and field names only.

## Context

A user wants to enforce a naming convention such as kebab case across
folders and files. The word `pattern` describes how Spaces matches text.
It does not say what Spaces checks. The declaration also uses a
[filename pattern](../docs/declaration.md#files) to generate a name.
A user needs to distinguish generating a name from checking it.

## Decision

Use **naming rule** for a requirement that a folder name or file stem must
meet. Define shared rules in `namingRules` instead of `patterns`. Select
one on a folder or file type with `namingRule` instead of `pattern`.

Keep `name` for inline regular expressions. Never interpret an inline
expression as a rule key. Keep the [matching and validation rules](ADR-0003-named-patterns.md#decision)
unchanged, including the restriction against using both forms on one type.

## Rationale

- **Naming rule** identifies what Spaces checks and makes enforcement
  explicit. A regular expression describes how Spaces enforces the rule.
- **Naming convention** describes the practice, but can suggest guidance
  rather than a requirement.
- **Name pattern** identifies the subject, but still leaves the reader to
  infer whether Spaces generates or checks the name.

## Consequences

The field names are longer. In return, a reader can tell what a type
requires without looking up the expression. The [registry proposal](ADR-0004-type-registry.md)
uses the same terms for local and imported rules.

The [current schema](../schema/space.schema.json) uses the previous field
names. Before changing the CLI, account for declarations and
[snapshots](../docs/lifecycle.md#establish-a-baseline) that use those names.

## Confirmation

Check that the schema and CLI agree on the new fields. Verify that a
folder and a file can share one naming rule. Verify that an existing
inline `name` still matches the same names even when its text equals a rule key.
