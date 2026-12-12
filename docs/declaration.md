# Declaration

A local space.json is a JSON object. A Nix declaration uses the same fields.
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
