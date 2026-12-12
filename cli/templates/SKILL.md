---
name: space-maintenance
description: Check a Space for missing resources, local conflicts or pending layout changes.
---

# Space maintenance

Run `spaces plan .` at the space root. Report conflicts without changing
local content. If the user requested provisioning and the plan is safe,
run `spaces sync .`, then `spaces check .`. Ask before moving knowledge
or rolling back a migration. Follow [the local policy](../../../policies/space.md).
