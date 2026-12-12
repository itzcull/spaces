# Legacy layout templates

These templates apply to [unversioned declarations](declaration.md#unversioned-declarations).
For the version 1 layout, see [the declaration reference](declaration.md).

The base template provides repos/ for local checkouts and scratch/ for
temporary work. Exclude both from Git. It creates no child repositories.

Select a knowledge layout without changing existing links:

- domain: decisions/, documents/, meetings/ and domains/ at the root.
- knowledge: decisions/, domain/, meetings/ and journal/ under knowledge/.

The maintenance template supplies the space-maintenance skill under
.agents/skills/ and the space policy under policies/. The space owner decides
how to load these resources in each agent. Preserve existing instructions.
