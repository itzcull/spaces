# ADR-0004: Import selected types from pinned local bundles

## Status

Proposed. **May a space select types from a reviewed local bundle?** This needs a [separate format decision](../ARCHITECTURE.md#how-to-verify-changes).
The current CLI does not support the examples below.

## Context

[ADR-0001](ADR-0001-user-defined-structure.md#consequences) identifies the
cost of copying types between spaces. [ADR-0002](ADR-0002-recursive-folder-types.md#decision)
makes a folder type a reusable layout, but only within one declaration.
[ADR-0007](ADR-0007-explicit-naming-rule-references.md) defines how types in that declaration
share a naming rule. Neither decision covers reuse across spaces.

The [former host registry](https://github.com/itzcull/spaces/commit/e766245d95543899367ecedc7e6659ea66c8aac8)
selected a declaration for a checkout. Keep that feature removed.
Only the local [spaces.json](../internal/app/manifest.go) selects rules.
A publisher must not be able to change a check or a sync by replacing
a file on a server.

## Proposed decision

A **bundle** is one JSON file that defines folder or file types and
their naming rules. The consumer reviews a local file or downloads a
published release over HTTPS outside Spaces. Commit the
file and its exact release and SHA-256 digest with the declaration.
Spaces never contacts the publisher. An update requires a new review.

### Fictional publisher and two consumers

Birch hosts this bundle at `https://birch.example/notes/1.0.0/types.json`.
`version` identifies the bundle format. `release` identifies its contents.

```json
{
  "version": 1,
  "release": "1.0.0",
  "namingRules": {"slug": "[a-z]+(-[a-z]+)*"},
  "types": {
    "notebook": {"kind": "folder", "accepts": ["note"]},
    "note": {"kind": "file", "extensions": ["md"], "namingRule": {"$ref": "#/namingRules/slug"}}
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
      "types": ["notebook"],
      "url": "https://birch.example/notes/1.0.0/types.json",
      "release": "1.0.0",
      "sha256": "8ab6eb2fadac26ba89c26da6abed8455049546e265c5986f221e7b3f6670b561"
    }
  },
  "root": "home",
  "types": {
    "home": {"kind": "folder", "requires": {"Notes": "birch-notebook"}, "accepts": ["project"]},
    "project": {"kind": "folder", "namingRule": {"$ref": "#/namingRules/birch-slug"}, "accepts": ["birch-note"]}
  }
}
```

`Notes/field-trip.md` and `spring-trip/summary.md` pass.
`Notes/Field Trip.md` and the folder `Spring Trip` fail the same naming rule.

Relay keeps its own copy of the same release. It selects only the file
type. Its root accepts `field-trip.md` but not a `Notes` folder. It does
not register `birch-notebook`. Updating Atlas cannot change Relay.

```json
{
  "version": 1,
  "name": "relay",
  "imports": {
    "birch": {
      "types": ["note"],
      "url": "https://birch.example/notes/1.0.0/types.json",
      "release": "1.0.0",
      "sha256": "8ab6eb2fadac26ba89c26da6abed8455049546e265c5986f221e7b3f6670b561"
    }
  },
  "root": "home",
  "types": {
    "home": {"kind": "folder", "accepts": ["birch-note"]}
  }
}
```

### Resolution and trust

- Add optional `imports` to version 1. Use the same [naming rule references](ADR-0007-explicit-naming-rule-references.md#decision)
  as local types. Leave declarations without imports unchanged. Require
  a nonempty list of distinct type keys per import. Register only those
  types and the types and naming rules they need. Resolve `requires`,
  `accepts` and `namingRule` in the defining bundle. Never resolve a
  missing dependency against the consumer. Keep recursion through
  `accepts` legal. Reject cycles of required children.
- Use the [type key rules](../docs/declaration.md#fields) for aliases and
  export keys. Prefix each registered key and its references with
  the alias and a hyphen.
  Reject duplicate keys, missing references and any resulting type or
  naming rule collision. Never override a local type or naming rule.
  Choose another alias to resolve a conflict.
- Read only a regular file at `.spaces/types/<alias>.json` under this
  space. Reject symbolic links in the path. The URL records the source,
  not a fetch instruction. For a local bundle, omit the URL. Require
  bundle format 1, an exact `major.minor.patch` release
  and a lowercase SHA-256 digest. Verify the raw bytes before parsing.
  Reject a release mismatch. A matching digest does not prove who wrote the file.
- Limit each bundle to 1 MiB, 1,000 definitions and 4 KiB per expression. Use the [strict decoder](../internal/app/config.go).
  Allow only `version`, `release`, `types` and optional `namingRules`.
  Reject templates and further imports. This rules out cross-file cycles.
  Never import identity, metadata or environment settings. Apply the [existing checks](../internal/app/layout.go)
  for Go regex syntax, child paths, required cycles and expansion limits.
  Fail before writes. Never fall back to another copy or skip a rule.
- Expand imports into local types and naming rules for validation,
  matching, [snapshots and comparisons](../internal/app/snapshot.go).
  Keep historical rules independent of the current bundle. Review changes
  to required folders and inspection boundaries before sync. Keep
  [ownership](../docs/ownership.md), nested spaces and
  [explicit moves](../docs/lifecycle.md#change-a-folder-path) unchanged.

## Alternatives and consequences

- **Copy individual rules.** No format change. Consumers must track and
  update related rules themselves.
- **Put a reference on each registered type.** For example,
  `"notes": {"$ref": ".spaces/types/birch.json#/types/notebook"}`
  makes the local name explicit. It still needs a place to record the
  release, digest and names of dependencies. A named import records these
  once per file and leaves [local naming references](ADR-0007-explicit-naming-rule-references.md)
  unchanged. The cost is a generated prefix on each imported key.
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
  formats. Keep [literal names and naming rules](ADR-0007-explicit-naming-rule-references.md) valid.
- Test the example offline through validation, plan, sync and check.
  Only sync creates `Notes`. A nested space inherits no imports.
- Test missing, altered, linked and oversized bundles, invalid naming rules,
  conflicting names and unsafe children. Each failure must leave the
  space unchanged, including during recursive sync.
- Report the source, reference chain and cause in text and JSON. Reject
  a bundle that tries to import another bundle before opening the target.
- Change a pinned release. Check that config diff compares the expanded
  rules with the old snapshot without reading the old bundle.

Revisit explicit downloads if manual updates become a recurring problem.
