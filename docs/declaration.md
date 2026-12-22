# Declare a space

Put `spaces.json` in the root folder. This is a minimal declaration:

```json
{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","accepts":[]}}}
```

## Fields

`root` names a folder type in `types`. Its instance is the space root.
Set `version` to 1 and give the space a `name`. You can add a text
`description`. Use lowercase letters, digits and hyphens for the space name
and the keys of types, naming rules and templates. Start with a lowercase letter.

```json
{
  "version": 1,
  "name": "studio",
  "root": "workspace",
  "types": {
    "workspace": {
      "kind": "folder",
      "requires": {"README.md": "index", "Research": "notes", "repos": "projects"}
    },
    "index": {"kind": "file", "extensions": ["md"], "name": "README"},
    "notes": {"kind": "folder", "accepts": ["note"]},
    "note": {
      "kind": "file",
      "extensions": ["md"],
      "namingRule": "\\d{4}-\\d{2}-\\d{2}-[a-z0-9-]+",
      "requires": {"fields": ["source"], "sections": ["Findings"]},
      "templates": {
        "standard": {"source": "templates/note.md", "filename": "{date}-{slug}"}
      }
    },
    "projects": {"kind": "folder", "accepts": ["index", "repository"]},
    "repository": {"kind": "folder", "namingRule": "[a-z][a-z0-9-]*"}
  },
  "exclude": ["templates", "scratch"]
}
```

### Space metadata

Use [metadata](../adrs/ADR-0010-space-metadata.md) for non-secret labels.
For example, add `"metadata": {"color": "#336699", "session-label": "Field notes"}`.
Use type keys and string values. Empty strings are valid. NUL characters
are not. Metadata remains literal in configuration and snapshots. It does
not set variables or pass to nested spaces. Upgrade readers before use.

### Environment

Use the optional [environment map](../adrs/ADR-0008-declared-environment.md)
for non-secret settings. Upgrade all readers before adding it. Older versions
reject the field.

```json
{
  "version": 1,
  "name": "study",
  "root": "workspace",
  "environment": {
    "PROJECT_DIR": "${SPACE_ROOT}/field notes",
    "PROJECT_LABEL": "${SPACE_NAME}",
    "PREFIX": ""
  },
  "types": {"workspace": {"kind": "folder"}}
}
```

Start a variable name with an ASCII letter or underscore. Continue with
ASCII letters, digits or underscores. Do not set `SPACE_ROOT`, `SPACE_NAME`
or `HOME`. Use string values. An empty string is valid. A NUL character is not.

[Activation lookup](commands.md#activation) supplies
`SPACE_ROOT` (the absolute root directory) and `SPACE_NAME` (the declared
name), even if you omit `environment`. It replaces only the exact text
`${SPACE_ROOT}` and `${SPACE_NAME}` in a single pass. It leaves other text,
such as `${HOME}`, `$SPACE_NAME` and `$(command)`, unchanged. It does not
read those variables or run a shell.

Configuration output and snapshots keep the declared strings. Validation
does not set variables or run commands. Nested spaces do not inherit settings.

### Naming rules

Each type has a `kind`: `file` or `folder`. Both kinds can restrict names.

- For one exact name, set `name` to a nonempty, case-sensitive string.
  For example, `"name": "v1.0"` matches `v1.0` but not `v1x0`.
- For an inline rule, set `namingRule` to a nonempty
  [Go regular expression](https://pkg.go.dev/regexp/syntax).
- To share a rule, define the expression in `namingRules`. Set `namingRule`
  to an object with one field: `"$ref": "#/namingRules/<key>"`.
- To allow any name, omit both fields. Do not use both on one type.

```json
{
  "version": 1,
  "name": "studio",
  "root": "workspace",
  "namingRules": {"slug": "[a-z]+(-[a-z]+)*"},
  "types": {
    "workspace": {"kind": "folder", "accepts": ["project"]},
    "project": {"kind": "folder", "namingRule": {"$ref": "#/namingRules/slug"}, "accepts": ["note"]},
    "note": {"kind": "file", "namingRule": {"$ref": "#/namingRules/slug"}, "extensions": ["md"]}
  }
}
```

Spaces matches the entire folder name or filename without its extension.
The root type checks the space name. In this example, `field-trip/day-one.md`
passes. The folder `field-trip2` and the file `field-trip/day-one2.md` fail.

`"namingRule": "slug"` is an inline expression. It matches only `slug`,
even when a shared rule has that key. Only a `$ref` object selects a shared
rule. The key must exist in the effective declaration. Spaces rejects external
naming rule references, references to other fields and chains of references.
Spaces checks every shared expression, even if no type uses it.

#### Upgrade existing declarations

These [literal name](../adrs/ADR-0006-literal-type-names.md) and
[explicit reference](../adrs/ADR-0007-explicit-naming-rule-references.md)
changes keep `version` at 1. Review each type before running `sync`.
A bare key can still pass validation with a different meaning.

1. For a shared rule, replace `"namingRule": "slug"` or `"pattern": "slug"`
   with `"namingRule": {"$ref": "#/namingRules/slug"}`. If your declaration
   uses `patterns`, rename that map to `namingRules`.
2. If a type used `name` for an expression, move it to `namingRule`.
   For an exact name, keep `name` and remove any regex escaping.
3. Apply the same conversion to the [reviewed snapshot](lifecycle.md#establish-a-baseline)
   if present. Preserve its original rules and paths. Do not copy the
   current declaration over it or edit the private journal.
4. Run `spaces config validate`, `spaces config diff` and `spaces check`.
   Review unexpected differences before any writes.

If the private journal contains `patterns` or `pattern`, the CLI rejects
that sync baseline. It does not convert the journal. Stop and preserve the
checkout and its [matching journal](lifecycle.md#restore-or-roll-back).
Do not delete the journal to bypass this check.

### Import types

Use a [type bundle](../schema/bundle.schema.json) to reuse reviewed types
across spaces. See the [two complete examples](../adrs/ADR-0004-type-registry.md#fictional-publisher-and-two-consumers).
Upgrade all readers first. Add imports after `init` or `adopt`.

For a built-in type, inspect `spaces registry show skill-collection`.
Run `spaces add skill-collection [PATH]` to perform steps 1 and 2 offline.
The alias defaults to `registry`. Use `--alias NAME` to select another.
The command refuses existing aliases and files. If the declaration write
fails, review the new bundle before retrying. To use the default import,
reference `registry-skill-collection` in step 3.

1. Review a local bundle or download a release outside Spaces. Save the
   exact bytes as `.spaces/types/ALIAS.json` in each space. Use a type key
   for the alias. Do not use links.
2. Under `imports.ALIAS`, list selected type keys in `types`. Record the
   exact `release` and lowercase `sha256` of the file, including any final
   newline. For an external release, record the HTTPS source in `url`.
   Spaces never fetches it. A digest does not authenticate the publisher.
3. Refer to each selected type as `ALIAS-key`. Spaces adds its dependencies
   with the same prefix. Bundle references resolve only within the bundle.
   Choose another alias if a name conflicts.
4. Run `spaces config validate`, `spaces config show`, `spaces plan` and
   `spaces check`. Commit the bundle and declaration together.

For updates, review the new file and repeat these steps. Use `config diff`
to compare the expanded rules with the saved baseline. If folders moved,
follow the [migration procedure](lifecycle.md#change-a-folder-path).
Review [activation approval](commands.md#activation) after edits.

### Folders

- `requires` maps exact child names to types. Include file extensions. Do
  not use paths. Each named child must match its assigned type.
- `accepts` lists types for additional children. Each must match exactly
  one listed type. Use `accepts: []` to permit no additional children.
- If you omit both properties, Spaces checks the folder itself but stops
  before inspecting its contents. In the example, Spaces checks
  `repos/README.md` and the name of `repos/my-project`. It does not scan
  inside `my-project`.
- Reuse a folder type at many paths. A type can refer to itself through
  `accepts`, but a chain of required children cannot form a cycle.
- `sync` creates required folders, including those inside existing accepted
  folders. It never creates a required file or an optional child.

#### Folder permissions

On macOS and Linux, add `"maxMode": "0700"` to a folder type to permit
only owner access. Use a leading zero and three octal digits for owner,
group and others. See [the permission rule](../adrs/ADR-0011-folder-permissions.md).
Omit the field to skip the check. Upgrade readers before adding it.

`check` and `doctor` report any permission bit outside the limit, including
on the root. With a limit of `0700`, `0500` passes but `0501` fails. JSON
findings include `path`, `reason` (`excess_permissions`), `expected` and
`observed`. Excess permissions return 1. A failed observation returns 2.

Spaces never changes permissions or ownership. After sync, check new
folders. Review owners, special bits and access control lists separately.
A passing check does not prove isolation.

### Files

List `extensions` without leading dots. Only types with
`"extensions":["md"]` can use `requires`. List metadata keys in `fields`
and heading names in `sections`. Each entry in `templates` gives a relative
`source` and a `filename` pattern without the extension. Use literal text or
the placeholders `{date}`, `{slug}` and `{number}`.

### Exclusions

Use `exclude` to ignore relative paths and their descendants. This also
stops recursive discovery. Use forward slashes. Do not use empty, dot or
parent components, control characters, `.git`, `.spaces` or `spaces.json`.
Spaces always skips `.git` and `.spaces`.

## Nested spaces

A folder with its own `spaces.json` starts a separate space. It inherits
nothing. Parent commands stop at this boundary. Use `--recursive` with
`list`, `plan`, `check` or `sync` to process each space separately.
Discovery does not follow symbolic links or enter unmanaged folders.

## Validation

Map `spaces.json` to the [JSON Schema](../schema/space.schema.json)
in your [editor settings](https://code.visualstudio.com/docs/languages/json#_json-schemas-and-settings).
Do not add a `$schema` field. Run `spaces config validate` in the root.
The CLI also checks duplicate keys, folder path conflicts, type references
and Go regex syntax. For each template, the CLI checks that the source
is a regular file in this space. It checks the required Markdown structure.
It tests the filename with `2006-01-02`, `example` and `1` for the date,
slug and number. This sample cannot prove that every title will match.

For Markdown, put metadata in a YAML mapping between two lines of `---` at
the start of the file. Required fields are top-level keys. A key can have
an empty value. Match the exact heading text at any level. Headings in
code blocks do not count. For example, save this as `templates/note.md`
for the declaration above:

```markdown
---
source:
---
## Findings
```

## Creating files

With the example above, run `spaces sync` and then
`spaces content create note "Project costs"`. The command copies the template
without changing its contents. It uses the first listed extension. If there
is more than one choice, specify `--template NAME` or `--folder PATH`.
Use the relative path of the folder instance, or `.` for the root.

- `{date}` is today's local date in YYYY-MM-DD format.
- `{slug}` is the lowercase title with punctuation and spaces replaced by hyphens.
- `{number}` starts at 1. It uses the highest number in filenames that match
  this template in this folder, plus one.

The command checks the actual name and template before writing. It never
overwrites a file. Use `--json` to read the path from `data`.

## Checking files

Run `spaces check --json` to see each path and its reason for drift.
If you removed one required folder and added another, the result also has an
item with `"kind": "ambiguous"`. [Review the change](lifecycle.md#change-a-folder-path)
before you sync. The check still reports each path that breaks the current rules.
The parent folder type determines the rules for each child. A required
file can be missing (`missing_file`) or have the wrong kind (`wrong_kind`).
An additional child can match no type (`no_matching_type`) or multiple
types (`ambiguous_type`). Matching uses the
exact extension, including compound extensions such as `tar.gz`.
For a type with `requires`, the check reports `missing_field` and
`missing_section` with the required `name`. It reports `invalid_metadata`
instead of field errors if it cannot parse the YAML. It does not print file
contents or read the contents of files without requirements.
The check skips the declaration and symbolic links. It checks empty folders.
`sync` does not repair or remove files.
