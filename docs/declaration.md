# Declaration

Use one space.json per root. For a new space, use version 1:

```json
{"version":1,"name":"study"}
```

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
Empty maps add no entries. They do not disable defaults. Use distinct paths.
Do not use .git, .spaces, .agents or space.json for layout paths.
A skill selects a local directory or a Git URL with an immutable ref and
optional subdirectory (path). Only conventions.decisions.skill can replace
a built-in. A repo needs a URL and branch. Description and purpose are optional.
Each child entry is an empty object. Its own declaration controls its contents.

Do not use null, duplicate keys or unknown fields. For an unsupported version,
install a compatible binary. The CLI does not downgrade or rewrite the input.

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
Compose templates by union. Equal definitions can repeat. Different definitions
of a file conflict. Directory and file paths cannot overlap as different types.
