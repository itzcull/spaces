# ADR-0001: Let each space define its own structure

## Status

Accepted. [ADR-0002](ADR-0002-recursive-folder-types.md) supersedes the folder and
content type model only. See the [declaration reference](../declaration.md)
for current support.

- Date: 2026-12-16
- Decider: Will Cullen
- Confidence: Medium. No real space has used this format yet.

## Context

The goal of the Spaces CLI is to enforce the folder structure, content types
and conventions that a user defines. The CLI must not add its own opinions.

The original declaration had opinions. A versioned space received
five folders, two filename rules, a decision format and three skills. A user
could move the folders but could not remove them. The CLI checked only managed
files and decision records. It ignored a file with an unexpected location,
name or structure.

The CLI has no release and no tags. Its version is 0.6.0-dev. Three private
spaces use it. Each has an unversioned declaration with one field.

A **content type** is the contract for one kind of file. A **template** is one
implementation of a content type.

## Decision drivers

- The user defines all folders, content types and conventions.
- Each file has an explicit content type.
- The user can set filename rules in regex and choose the file extensions.
- The rules work for files that cannot hold metadata, such as PDF files.
- A nested folder can define its own space.
- The CLI supports one format. There are no released users to protect.

## Considered options

| Option | Good | Bad |
| --- | --- | --- |
| **A. Replace the format** | There is one format and one filename. The code for the old formats is removed. | The three existing spaces must convert before they use the new CLI. |
| **B. Add a format and keep the old ones** | Existing spaces continue to work. | Each rule and safety check must support two formats and two filenames. |
| **C. Add optional fields to the current format** | No conversion is necessary. | The default folders, rules and skills stay. |
| **D. A type field in each file** | The type moves with the file. | PDF and CSV files cannot hold it. It does not define folders. |
| **E. No change** | No cost. | The CLI continues to add its own structure and to ignore other files. |

## Decision

We will replace the current format. This is a breaking change. The only
configuration file is `spaces.json`. It has no default folders, content types,
conventions or skills.

```json
{
  "version": 1,
  "name": "studio",
  "folders": {
    "root": {"path": ".", "accepts": ["readme"]},
    "research": {"path": "context/research", "accepts": ["research-note"]},
    "statements": {"path": "finance/statements", "accepts": ["statement"], "subfolders": true}
  },
  "contentTypes": {
    "readme": {"extensions": ["md"], "name": "README"},
    "research-note": {
      "extensions": ["md"],
      "name": "\\d{4}-\\d{2}-\\d{2}-[a-z0-9-]+",
      "requires": {"fields": ["source"], "sections": ["Question", "Findings"]},
      "templates": {
        "standard": {"source": "templates/research-note.md", "filename": "{date}-{slug}"},
        "interview": {"source": "templates/interview.md", "filename": "{date}-interview-{slug}"}
      }
    },
    "statement": {"extensions": ["pdf", "csv"], "name": "\\d{4}-\\d{2}-[a-z]+"}
  },
  "exclude": ["templates", "repos", "scratch"]
}
```

**Old formats.** The CLI does not read, convert or detect space.json. We remove
the unversioned format, the legacy templates and the previous version 1 format.

**Folders.** `folders` maps stable names to paths. `.` is the space root.
`accepts` lists the permitted content types. A type can apply to many folders.
Files in undeclared subfolders are permitted only if `subfolders` is true.

**Content types.** `extensions` lists the permitted extensions. `name` is a
regex that must match the full filename without its extension. `requires` lists
necessary metadata fields and headings for Markdown files. Extra content is
permitted.

**Templates.** Each template has a source file and a `filename` pattern for
new files. A regex cannot reliably generate a name. The template must meet the
contract of its type. A type for imported files needs no template.

**Enforcement.** Each file must be in a declared folder and match exactly one
accepted type. If not, `check` reports drift. `sync` creates missing folders.
It never changes, renames or removes a user's file.

**Exclusions.** `exclude` lists relative paths that the CLI ignores. It also
stops the search for nested spaces. The CLI always skips only `.git` and
`.spaces`.

**Nested spaces.** A folder that contains a spaces.json is a separate space. It
inherits nothing. The checks of the parent stop at that folder.

**Scope.** The format has no `skills`, `repos`, `spaces` or `conventions`
fields. We remove the `skill`, `repo`, `decision` and `meeting` commands, and
the bundled skills. A separate change will install skills and synchronize them
across the locations that each agent harness reads.

## Consequences

Positive:

- The declaration shows every rule that the CLI enforces.
- `check` finds each file that the user did not plan for.

Negative:

- A useful space needs a longer declaration than before.
- The three existing spaces need a new declaration. Until then, the new CLI
  does not recognize them as spaces.
- The CLI no longer links a decision to its replacement, installs skills or
  clones repositories.
- A new file can cause drift until the user declares or excludes it.
- The CLI cannot stop another tool from writing an invalid file. It can only
  report the file afterwards.
- Spaces that share a content type must each repeat it.

Neutral:

- Folder names have no regex rule.
- Regex rules use [Go syntax](https://github.com/google/re2/wiki/Syntax). It
  has no lookahead or backreferences.
- Templates can use `{date}`, `{slug}` and `{number}` in a filename.

## Confirmation

- `sync` creates only the declared folders.
- The CLI contains no code or tests for space.json.
- The [declaration schema](../../cli/schema/space.schema.json) and the CLI
  accept and reject the same test declarations.
- A parent space does not read or change files in a nested space.
- `config validate` rejects a template that does not meet its contract.

## Reevaluation triggers

- Three or more spaces copy the same content type.
- A space must apply a naming rule to folders.
- A space must manage repositories.
