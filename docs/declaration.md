# Declaration

Use one space.json per root. For a new space, use version 1:

```json
{"version":1,"name":"study"}
```

## JSON Schema

The [declaration schema](../cli/schema/space.schema.json) describes both
formats for editors. In VS Code, map `space.json` to the schema file with the
[`json.schemas` setting](https://code.visualstudio.com/docs/languages/json#_json-schemas-and-settings).
Do not add `$schema` to space.json. The CLI rejects it as an unknown field.

The schema checks one field at a time. `spaces config validate` is the
authority. It also finds duplicate keys, overlapping paths, conflicting file
owners and missing sources.

## Version 1

The version and name are required. Optional fields:

```json
{
  "version": 1,
  "name": "studio",
  "description": "Product work",
  "layout": {"decisions":"context/decisions","reports":"reports"},
  "conventions": {
    "decisions": {"filename":"{number}-{slug}.md","template":"builtin:decision","skill":"builtin:spaces-decisions"},
    "meetings": {"filename":"{date}-{slug}.md"}
  },
  "skills": {"research":{"source":"./skills/research"}},
  "repos": {"example":{"url":"https://example.org/team/example.git","branch":"main","purpose":"Product source"}},
  "spaces": {"engineering":{}}
}
```

The layout maps stable names to relative directories. The defaults are
decisions, meetings, scratch, spaces and repos. Each path defaults to its key.
Empty maps add no entries. Omit convention strings to use defaults.
Empty filenames, decision template names and decision skill names are invalid. They do not disable defaults. Use distinct paths.
Do not use .git, .spaces, .agents or space.json for layout paths.
A skill selects a local directory or a Git URL with an immutable ref and
optional subdirectory (path). Only conventions.decisions.skill can replace
a built-in. A repo needs a URL and branch. Description and purpose are optional.
Each child entry is an empty object. Its own declaration controls its contents.
A listed child must use its key as its name. See [nested spaces](#nested-spaces).

Do not use null, duplicate keys or unknown fields. For an unsupported version,
install a compatible binary. The CLI does not downgrade or rewrite the input.

## Nested spaces

A folder below a space is a nested space if it contains a space.json. The
parent does not need to list it. Use `--recursive` with list, plan, check or
sync to apply each nested declaration, at any depth. An unlisted space can
have a name that differs from its folder. List a child in `spaces` only if
sync must create it when it is missing.

Discovery does not follow links. It skips .git, .spaces, .agents, unlisted Git
checkouts and the folders for repos and scratch. An invalid nested declaration
stops the command before any write. A parent layout path that enters a nested
space is a conflict.

## Skills

New v1 spaces install [spaces-cli](../cli/skills/spaces-cli/SKILL.md),
[spaces-decisions](../cli/skills/spaces-decisions/SKILL.md) and
[spaces-migrations](../cli/skills/spaces-migrations/SKILL.md) under
`.agents/skills/NAME/`. Additional local sources start with `./`
and must contain SKILL.md. Use `conventions.decisions.skill` to select
a local writing procedure. Remove this setting to restore the default
on the next reviewed sync. If the replacement omits an installed asset,
sync reports it as `retained` and leaves it on disk. Review these files
before using the skill. Distribution copies assets without running them.

If a Git skill is present without local verification, its status is
`unverified`. Sync needs the source to verify the initial installation.
To change the pin, review the new revision and edit the declaration or
remove and re-add the skill. Review the plan before synchronization.

Sync can reuse a pinned Git skill offline when the pin and all recorded
file hashes match. If the installation is missing, changed or unverified,
sync needs the remote. It still checks for conflicts before replacing files.

## Decisions

The CLI allocates the next number above the highest known ID. It starts at
001. Use one `{number}` in the decision filename. Use `{date}` for the
local calendar date and `{slug}` for the lowercase title with separators
converted to hyphens. Both decision and meeting patterns must end in .md.
The default meeting pattern is `{date}-{slug}.md`.
For example, `spaces meeting filename 2028-02-29 "Road Map"` prints
`2028-02-29-road-map.md`. This command does not create a file.

A local Markdown template must include `{number}` and `{title}`. The CLI
adds the record header. Edit the body to record the actual choice.
Only change Status from Proposed to Accepted with the author's approval.
For example, record the choice of a support rotation or a storage engine.
To replace an earlier choice, use `spaces decision supersede 001 --with 003`.
The old record becomes Superseded. The CLI preserves both bodies and links
both records. Use show to verify the links.

If a write stops between records, run `spaces doctor`. Inspect both records.
Repeat the same supersede command to finish. The local journal stores IDs
and hashes of the original and intended records, not the decision bodies.
If either record changed, preserve the edits separately and restore the
reviewed pair from backup before retrying. Do not delete the journal.

Keep the header fields in their
original order. The CLI accepts both Unix and Windows line endings.

Legacy Markdown files that match the configured filename or the original
`001-title.md` format reserve their numbers. Keep dated notes outside the
decision directory. If a date could also be a legacy number, confirm the
record with a decision header or move the note before allocating another ID.

Check and doctor validate IDs and links in both directions. If a replacement
link is inconsistent, inspect both records with `decision show` and repair
the links before creating or superseding decisions.

## Unversioned declarations

A legacy space.json is a JSON object. A legacy Nix declaration uses the same fields.
All fields are optional. Unknown keys are errors.

| Field | Value | Default |
| --- | --- | --- |
| templates | List of template names | ["base"] |
| directories | List of paths relative to the root | [] |
| files | Map of relative paths to literal text | {} |
| skills | Map of names to complete SKILL.md text | {} |
| policies | Map of names to Markdown text | {} |
| migrations | Ordered list of versions, each a nonempty list of moves | [] |

A move has two relative paths: "from" and "to". Append versions. Never edit
applied moves. Commit the declaration, managed text and moved files together
after review. A new clone needs to recognize completed moves by their targets.

Names use lowercase ASCII letters, digits and hyphens, starting with a letter.
If you omit legacy templates, Spaces uses `base`. An empty array selects none.
Compose templates by union. Equal definitions can repeat. Different definitions
of a file conflict. Directory and file paths cannot overlap as different types.
