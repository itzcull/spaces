# ADR-0002: Let folder types define their contents

## Status

Accepted. Not yet implemented. See the [declaration reference](../declaration.md)
for the format the CLI accepts today.

- Date: 2026-12-16
- Decider: Will Cullen
- Confidence: Medium. The model covers repeated folders and inspection boundaries.
  Folder identity during moves remains an open question.
- Partially supersedes [ADR-0001](ADR-0001-user-defined-structure.md):
  this decision replaces the separate folder map, file-only types and
  `subfolders` rule. The other decisions still apply.

## Context

A space can require a `repos` folder and check the names of its immediate
children without managing the files inside each repository. Excluding
`repos` skips the folder itself. Extending the parent rules into every
subfolder checks too much.

The [current model](../declaration.md#fields) also requires a separate path
for each declared folder. If several domains share a layout, the user must
repeat that layout for each domain and again for each subdomain.

## Decision

**A space is an instance of a folder type. Each folder type defines its
own contents.** The structure follows from the types, starting at the root.
There is no separate `structure` declaration.

A **type** defines a contract. An **instance** is a file or folder on disk
that must satisfy that contract. The declaration uses one `types` map.
The `root` field names a folder type in that map.

- `kind` selects `file` or `folder` and determines which properties apply.
- Both kinds support a `name` rule. If present, the regular expression must
  match the whole folder name or the whole filename without its extension.
- A file type lists `extensions`. It can define `templates` and require
  Markdown fields and headings as in [ADR-0001](ADR-0001-user-defined-structure.md).
- A folder type defines its immediate children with `requires` and `accepts`.

### Required and additional children

`requires` maps each exact child name to a type. Use a single name, not a
path. Include the extension for a file. The named child must exist and
satisfy that type, including its name rule. A different type cannot satisfy
the requirement.

`accepts` lists types for **additional** children. Each additional child
must match exactly one listed type. The folder need not contain any of them.
Do not repeat a required type in `accepts` unless other instances are allowed.

| Folder declaration | What Spaces checks |
| --- | --- |
| Neither property present | Check the folder itself. Do not inspect its contents. |
| `accepts: []` alone | The folder must be empty. |
| `requires` alone | Only the named children may exist. |
| Both properties | Check the named children and permit matching additional children. |

Exclusions still skip the specified paths. An unmanaged folder differs from
an exclusion: its parent can require it and check its name and kind.
Discovery stops before entering it. A nested space discovered elsewhere
still owns its rules and inherits nothing.

### Example

This example illustrates the decision. It is not input for the current CLI.

```json
{
  "version": 1,
  "name": "studio",
  "root": "workspace",
  "types": {
    "workspace": {
      "kind": "folder",
      "requires": {
        "repos": "repository-collection",
        "design": "domain",
        "research": "domain"
      }
    },
    "repository-collection": {
      "kind": "folder",
      "accepts": ["index", "repository"]
    },
    "repository": {
      "kind": "folder",
      "name": "[a-z][a-z0-9-]*"
    },
    "index": {
      "kind": "file",
      "name": "README",
      "extensions": ["md"]
    },
    "domain": {
      "kind": "folder",
      "name": "[a-z][a-z0-9-]*",
      "requires": {"README.md": "index", "domains": "domain-collection"}
    },
    "domain-collection": {
      "kind": "folder",
      "accepts": ["domain"]
    }
  }
}
```

Both `design` and `research` require the same layout. A subdomain under
`design/domains` follows that layout too. Recursion through `accepts` can
stop at an empty collection. Reject cycles made entirely of required
children: no finite folder tree can satisfy them.

## Considered options

- **Keep the path map and add a boundary flag.** This limits inspection
  but still repeats layouts and gives folders no naming rule.
- **Keep a separate structure tree.** It shows every required path in one
  place, but a folder type alone cannot describe a reusable layout.
- **Let folder types define children.** This lets the user define a layout
  once. To find all required paths, the reader must follow type references.

## Consequences

- `check` can report a missing file or an unexpected folder, even if the
  folder is empty. `sync` creates required folders only. It does not invent
  file contents or create optional children.
- Omitting both child properties stops inspection. An accidental omission
  can hide drift. Review these boundaries when adopting a declaration.
- A type can have many instances. Its key cannot identify a particular
  folder during a [migration](../lifecycle.md#change-a-folder-path).
  Decide how to preserve identity before changing migration behaviour.
  Do not infer a move from a shared type.
- This decision does not introduce minimum or maximum counts for unnamed
  children. It also does not change the rules for moving user content.

## Confirmation

- With the example above, `check` reports a missing `repos` folder.
  After `sync`, an empty `repos` passes.
- `repos/README.md` passes. A file named `repos/notes.txt` or a folder named
  `repos/Bad Name` fails. Nothing inside `repos/project-a` affects the result.
- A missing `research/README.md` fails even if `design/README.md` exists.
  A new domain under `design/domains` must have its own index and collection.
- Validation accepts the example and rejects a file type as the root,
  unknown type references and cycles of required children.

## Reevaluation triggers

Revisit this model if a space needs a minimum or maximum number of
unnamed children, or if repeated types prevent safe folder moves.
