# Declare a space

Put `spaces.json` in the root folder. This is a minimal declaration:

```json
{"version":1,"name":"study","folders":{}}
```

A **content type** describes one kind of file. A **template** describes one
way to create a file of that type. For example:

```json
{
  "version": 1,
  "name": "studio",
  "folders": {
    "root": {"path": ".", "accepts": ["readme"]},
    "notes": {"path": "Work/Research", "accepts": ["note"]},
    "records": {"path": "Finance", "accepts": ["statement"], "subfolders": true}
  },
  "contentTypes": {
    "readme": {"extensions": ["md"], "name": "README"},
    "note": {
      "extensions": ["md"],
      "name": "\\d{4}-\\d{2}-\\d{2}-[a-z0-9-]+",
      "requires": {"fields": ["source"], "sections": ["Findings"]},
      "templates": {
        "standard": {"source": "templates/note.md", "filename": "{date}-{slug}"}
      }
    },
    "statement": {"extensions": ["pdf", "csv"], "name": "\\d{4}-\\d{2}"}
  },
  "exclude": ["templates", "archive/private"]
}
```

## Fields

- Set `version` to 1. Give the space a `name`. You can add a text `description`.
- Supply `folders`, even if it is empty. Each key identifies a folder.
  Keep the key stable if you change the path. Use `.` for the root.
  Folders can contain other declared folders. Give each folder a distinct path.
- Set `accepts` to a list of keys from `contentTypes`. An empty list permits
  no files. Set `subfolders` to true to extend the rule to undeclared subfolders.
- Each type needs one or more `extensions` without a leading dot. Its `name`
  is a [Go regular expression](https://pkg.go.dev/regexp/syntax) for the
  entire filename without the extension. It does not apply to folder names.
- Only types with `"extensions":["md"]` can use `requires`. List metadata
  keys in `fields` and heading names in `sections`.
- Each entry in `templates` gives a relative `source` and a `filename`
  pattern without the extension. Use literal text or the placeholders
  `{date}`, `{slug}` and `{number}`.
- Use `exclude` to ignore relative paths and their descendants. Exclusions
  also stop recursive discovery. Only `.git` and `.spaces` are always skipped.

Use lowercase ASCII letters, digits and hyphens for the space name and the
keys of folders, types and templates. Start with a letter. Use relative paths
with forward slashes. Do not use empty, dot or parent components, control
characters, `.git`, `.spaces` or `spaces.json`. Only a folder path can be `.`.

## Nested spaces

A folder with its own `spaces.json` starts a separate space. It inherits
nothing. Parent commands stop at this boundary. Use `--recursive` with
`list`, `plan`, `check` or `sync` to process each space separately.
Discovery does not follow symbolic links.

## Validation

Map `spaces.json` to the [JSON Schema](../cli/schema/space.schema.json)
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
is more than one choice, specify `--template NAME` or `--folder NAME`.
Use the folder key, not its path.

- `{date}` is today's local date in YYYY-MM-DD format.
- `{slug}` is the lowercase title with punctuation and spaces replaced by hyphens.
- `{number}` starts at 1. It uses the highest number in filenames that match
  this template in this folder, plus one.

The command checks the actual name and template before writing. It never
overwrites a file. Use `--json` to read the path from `data`.

## Checking files

Run `spaces check --json` to see each path and its reason for drift.
The nearest declared folder controls the file. A closer declaration replaces
the rule of its parent. If no rule covers the folder, the reason is
`undeclared_folder`. A file must match exactly one accepted type. Otherwise
the reason is `no_matching_type` or `ambiguous_type`. Matching uses the
exact extension, including compound extensions such as `tar.gz`.
For a type with `requires`, the check reports `missing_field` and
`missing_section` with the required `name`. It reports `invalid_metadata`
instead of field errors if it cannot parse the YAML. It does not print file
contents or read the contents of files without requirements.
The check skips the declaration, symbolic links and empty folders.
`sync` does not repair or remove files.
