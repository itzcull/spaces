# ADR-0003: Import pinned copies of public types and name patterns

## Status

Proposed. **Do we allow a space to import a reviewed local copy of a
public definition bundle?** This needs a [separate format decision](../ARCHITECTURE.md#how-to-verify-changes).
The current CLI does not support the examples below.

## Context

[ADR-0001](ADR-0001-user-defined-structure.md#consequences) identifies the
cost of copying types between spaces. [ADR-0002](ADR-0002-recursive-folder-types.md#decision)
makes a folder type a reusable layout, but only within one declaration.
The [current schema](../schema/space.schema.json) accepts inline name
expressions, not references to shared patterns.

The [former host registry](https://github.com/itzcull/spaces/commit/e766245d95543899367ecedc7e6659ea66c8aac8)
selected a declaration for a checkout. Keep that feature removed.
Only the local [spaces.json](../internal/app/manifest.go) selects rules.
A publisher must not be able to change a check or a sync by replacing
a file on a server.

## Proposed decision

Use static HTTPS files as the registry. A **bundle** is one JSON file
that exports folder types, file types or named Go regular expressions.
The consumer downloads and reviews the file outside Spaces. Commit the
file and its exact release and SHA-256 digest with the declaration.
Spaces never contacts the publisher. An update requires a new review.

### Fictional publisher and consumer

Birch hosts this bundle at `https://birch.example/notes/1.0.0/types.json`.
`version` identifies the bundle format. `release` identifies its contents.

```json
{
  "version": 1,
  "release": "1.0.0",
  "patterns": {"slug": "[a-z]+(-[a-z]+)*"},
  "types": {
    "notebook": {"kind": "folder", "accepts": ["note"]},
    "note": {"kind": "file", "extensions": ["md"], "namePattern": "slug"}
  }
}
```

The Atlas space saves those exact bytes in `.spaces/types/birch.json`.
The digest includes the final newline. Its proposed `spaces.json` is:

```json
{
  "version": 1,
  "name": "atlas",
  "imports": {
    "birch": {
      "url": "https://birch.example/notes/1.0.0/types.json",
      "release": "1.0.0",
      "sha256": "6866f8e009358efb35e4abb2c48d577060fedec5e5d46ce79e9dd310e763f9c5"
    }
  },
  "root": "home",
  "types": {
    "home": {"kind": "folder", "requires": {"Notes": "birch-notebook"}, "accepts": ["project"]},
    "project": {"kind": "folder", "namePattern": "birch-slug", "accepts": ["birch-note"]}
  }
}
```

`Notes/field-trip.md` and `spring-trip/summary.md` pass.
`Notes/Field Trip.md` and the folder `Spring Trip` fail the same name rule.

### Resolution and trust

- Add optional `imports` to version 1 and allow `namePattern` instead of
  inline `name` on either kind. Reject both together. Keep whole-name
  [matching](../docs/declaration.md#fields). Do not interpolate regex text.
- Use the [type key rules](../docs/declaration.md#fields) for aliases and
  export keys. Prefix each export with its alias and a hyphen. Resolve
  bundle references only inside that bundle, then prefix them too.
  Reject duplicate keys, missing references and any resulting type or
  pattern collision. Never override a local type. Choose another alias
  to resolve a conflict.
- Read only a regular file at `.spaces/types/<alias>.json` under this
  space. Reject symbolic links in the path. The URL records the source,
  not a fetch instruction. Require an exact `major.minor.patch` release
  and verify the digest of the raw bytes before parsing. Reject a release
  mismatch. A matching digest does not prove who wrote the file.
- Bound input size and pattern count and length. Use the [strict decoder](../internal/app/config.go).
  Reject templates, further imports, exclusions and all other unsupported
  fields in bundles. Apply the [existing checks](../internal/app/layout.go)
  for Go regex syntax, child paths, required cycles and expansion limits.
  Fail before writes. Never fall back to another copy or skip a rule.
- Expand imports into ordinary types with inline names for validation,
  matching, [snapshots and comparisons](../internal/app/snapshot.go).
  Keep historical rules independent of the current bundle. Review changes
  to required folders and inspection boundaries before sync. Keep
  [ownership](../docs/ownership.md), nested spaces and
  [explicit moves](../docs/lifecycle.md#change-a-folder-path) unchanged.

## Alternatives and consequences

- **Copy individual rules.** No format change. Consumers must track and
  update related rules themselves.
- **Fetch during resolution.** Less to commit, but a clean checkout needs
  a network connection or a populated cache. Even a check could send
  requests to hosts chosen by a declaration.
- **Commit pinned bundles (proposed).** Checks work offline from a clean
  checkout. The cost is manual updates and one extra file per import.
  Older CLIs reject the new fields. Start with existing space roots.
  For `init` and `adopt`, reject `--config` inputs with imports before
  writing. Add imports after creating the space instead.

## Confirmation if accepted

- Check [schema and CLI agreement](../schema/schema_test.go) for both
  formats. Keep current declarations and inline patterns valid.
- Test the example offline through validation, plan, sync and check.
  Only sync creates `Notes`. A nested space inherits no imports.
- Test missing, altered, linked and oversized bundles, invalid patterns,
  conflicting names and unsafe children. Each failure must leave the
  space unchanged, including during recursive sync.
- Change a pinned release. Check that config diff compares the expanded
  rules with the old snapshot without reading the old bundle.

Revisit explicit downloads if manual updates become a recurring problem.
