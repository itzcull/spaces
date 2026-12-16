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
authority. It also finds duplicate keys, overlapping paths and conflicting file owners.

## Version 1

The version and name are required. Optional fields:

```json
{
  "version": 1,
  "name": "studio",
  "description": "Product work",
  "layout": {"decisions":"context/decisions","reports":"reports"},
  "spaces": {"engineering":{}}
}
```

The layout maps stable names to relative directories. The defaults are
decisions, meetings, scratch, spaces and repos. Each path defaults to its key.
Empty maps add no entries. Use distinct paths.
Do not use .git, .spaces, .agents or space.json for layout paths.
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

## Unversioned declarations

A legacy space.json is a JSON object. A legacy Nix declaration uses the same fields.
All fields are optional. Unknown keys are errors.

| Field | Value | Default |
| --- | --- | --- |
| templates | List of template names | ["base"] |
| directories | List of paths relative to the root | [] |
| files | Map of relative paths to literal text | {} |
| policies | Map of names to Markdown text | {} |
| migrations | Ordered list of versions, each a nonempty list of moves | [] |

A move has two relative paths: "from" and "to". Append versions. Never edit
applied moves. Commit the declaration, managed text and moved files together
after review. A new clone needs to recognize completed moves by their targets.

Names use lowercase ASCII letters, digits and hyphens, starting with a letter.
If you omit legacy templates, Spaces uses `base`. An empty array selects none.
Compose templates by union. Equal definitions can repeat. Different definitions
of a file conflict. Directory and file paths cannot overlap as different types.
