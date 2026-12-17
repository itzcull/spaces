# ADR-0009: Require local approval before activating a space

## Status

Accepted.

- Date: 2026-12-17
- Decider: Will Cullen
- Related: [Declared environment](ADR-0008-declared-environment.md)

## Context

A checkout can change after review. A name or path alone cannot identify the
reviewed checkout. Copying the parent environment can also carry credentials
and shell settings into a different space.

## Decision

Require explicit `spaces trust` approval. Use `spaces untrust` to revoke it.
Keep one private approval per canonical root outside the checkout. Bind it to
the root, the checkout identity and a digest of the exact declaration bytes.
Store no environment values. A missing or mismatched approval must stop
activation before process creation. Never prompt or grant trust on open.

Pass only `HOME`, `PATH`, `TERM`, `LANG` and `LC_CTYPE` from the parent.
Protect these names and the space variables. Reject overrides of shell
startup and dynamic loader controls at activation. Use the system
`/bin/bash --noprofile --norc -i` independently of the declaration.

## Rationale

An approval in the checkout could arrive with unreviewed content. An approval
by name could cover multiple checkouts. A list of inherited variables to
exclude would have to anticipate every credential provider.

## Consequences

Even a formatting edit changes the digest. Users must approve the new bytes.
The shell does not load personal startup scripts. Some tools may need settings
that the shell no longer inherits. This policy reduces mistakes. It does not
restrict filesystem access or protect against processes running as the user.

## Confirmation

Use disposable checkouts. Check replacement, edits and revocation. Verify that
rejected requests start no shell. Compare two simultaneous shells after startup
and check the caller's directory and environment after exit.
