# Spaces registry

The [catalogue](registry.json) lists complete [space declarations](../schema/space.schema.json)
and the current releases of [type bundles](../schema/bundle.schema.json).
See the [catalogue schema](../schema/registry.schema.json).
Each space in `spaces/NAME/spaces.json` is self-contained. A bundle in
`types/NAME/VERSION.json` supplies types to [import](../docs/declaration.md#import-types)
into an existing space. Add a new release instead of changing a published file.

## Go projects

The [go-project starter](spaces/go-project/spaces.json) checks a single
module root. It requires `go.mod` but does not create it or run Go.
It allows `go.sum`, Go source, Markdown and subdirectories. It does not
inspect subdirectory contents.

## Use a public GitHub registry

Publish the same `registry/` layout at the repository root. Use a unique
name for each entry. A type bundle must export its catalogue name.
The CLI reads the catalogue and the selected JSON file. It does not
clone the repository, follow redirects or run publisher code.

Use a full lowercase commit SHA or a version ref such as `v2.0.0`.
Spaces [resolves version refs](https://docs.github.com/en/rest/commits/commits#get-a-commit)
once per command. A ref can move. Review the `source` in the JSON output.
Use that commit for installation. For example:

```sh
ref=39fe090226b5ab0a0e6cc0b4553eef905ff57183
spaces registry list "itzcull/spaces#$ref"
spaces registry show "itzcull/spaces/skill-collection#$ref" --json
spaces add "itzcull/spaces/skill-collection#$ref" ./existing
spaces init ./new --from "itzcull/spaces/agent-skills#$ref"
```

`add` records the commit URL, release and digest in the
[import](../docs/declaration.md#import-types). Commit both files.
For a starter, review the declaration before copying it. Keep its source
in the adoption commit. The project owns the copy.
Neither operation grants [activation trust](../docs/commands.md#activation).

Only explicit GitHub selectors use the network. Requests have a 15-second
timeout and a 1 MiB response limit. Checks never fetch imports or definitions.

## Enforce a definition

Use `spaces check --definition agent-skills PATH` to enforce the built-in
definition instead of the project's copy. Do not combine this with
`--config` or `--recursive`. The check rejects links and nested spaces
at managed boundaries. It ignores local declarations and migration history.

For named checks only, the catalogue can map a folder type to one regular
filename under `requiredFiles.DEFINITION`. This checks the exact name
without restricting the other contents of that folder. Adoption copies
only the space declaration, not these extra rules.

## Skill collections

The [agent-skills definition](spaces/agent-skills/spaces.json) is a starter
layout for a repository with a `skills/` directory. Its skill types match
[skill-collection 2.0.0](types/skill-collection/2.0.0.json).
Use the bundle instead if your repository needs different root rules.

The [Agent Skills directory specification](https://agentskills.io/specification#directory-structure)
permits arbitrary files alongside a regular `SKILL.md`. Requiring that file
in the declaration would reject extensionless siblings. The [collection policy](validate-policy.py)
checks the exact filename, not its contents. A passing check does not establish
that a skill is safe to use.

For repositories that import `skill-collection` as `registry`, require
`"skills": "registry-skill-collection"` on the root type. Never exclude any
path under `skills/` except `skills/.gitkeep`. From the consumer checkout,
run the following against a separate, trusted Spaces checkout:

```sh
python3 -I "$SPACES/registry/validate-policy.py" "$(git -C "$SPACES" rev-parse HEAD)" itzcull/spaces
spaces check
```

Pin the checkout independently of the declaration. Use a 10-minute CI timeout.
The policy limits the declaration to 1 MiB, the collection to 1,024 entries,
each `SKILL.md` to 256 KiB and all such files together to 16 MiB.
