# Spaces architecture in Go

**Migration complete.** Go callers can [plan, check and sync](../cli/internal/app/commands.go)
one space or a recursive tree without CLI types. The [in-memory tests](../cli/internal/app/spaces_test.go)
show how to supply the ports and read a [report](../cli/internal/app/report.go).
Check `Err` before using `Drift`. If a write fails, inspect `Changed`, `Items`
and `NotProcessed` for partial work.

The goals are faster feedback on rules and a reusable application interface.
The application interface stays internal. The migration keeps the stored data formats. Keep [the Go module](../cli/go.mod) and `go build .` in `cli/`.
Both [packaging](../packaging/build.sh) and [Nix](../package.nix) use that layout.

## Where each decision belongs

A **port** is a capability the application needs. An **adapter** connects the
application to a caller or provides a capability using an external system.
Use [small Go interfaces defined by the caller](https://go.dev/wiki/CodeReviewComments#interfaces).
Create each package only when the first behaviour needs it.

| Location under `cli/` | Responsibility |
| --- | --- |
| `main.go` | Construct adapters, supply embedded assets and start the CLI. |
| `internal/cli` | Parse flags and translate typed results into text, JSON, stderr and exit codes. |
| `internal/app` | Expose `Plan`, `Check`, `Sync` and `Run`. Define the ports they use. Control ordering, checks before writes and partial results. |
| `internal/repository`, `internal/resource` | Use values to decide what is allowed. Do not read files, start processes or produce CLI output. |
| `internal/git`, `internal/workspace`, `internal/journal` | Inspect checkouts, perform guarded writes and persist private state. Implement the ports. |

The CLI calls the application. The application imports domain packages, never
adapters. Adapters can import the types they implement or return. Pass concrete
adapters into the application from `main`. Do not add an interface for each
function or a general wrapper around `os` or `exec`.

## Repository planning and writes

[Repository planning](../cli/internal/app/repositories.go) uses the
[preview rules](../cli/internal/repository/preview.go) without fetching.
[Sync](../cli/internal/app/sync.go) checks all declared checkouts before
the first write. It checks again after each fetch. The [Git adapter](../cli/internal/git/checkouts.go)
stages clones and guards fast-forwards. See the [in-memory tests](../cli/internal/app/sync_test.go)
and [repository suite](../tests/repositories.sh).

| Given | Expected behaviour |
| --- | --- |
| Missing checkout | Plan proposes clone. Check reports drift. Neither creates a directory. |
| Clean checkout or unknown remote counts | Plan reports fetch with `mayFastForward`. It does not fetch. |
| Behind, with no known conflict | Plan proposes fast-forward. Check reports drift. |
| Incoming space declaration or ignored file collision | Plan reports blocked with the path. Sync must refuse before changing any checkout. |
| Dirty or feature branch | Preserve the reason. Do not propose an update or treat it as missing. |

## Application workflows

| Area | Boundary | Integration checks |
| --- | --- | --- |
| Declarations and targets | [Resolution](../cli/internal/app/manifest.go) combines registry entries, checkout files and [supplied templates](../cli/internal/app/config.go). | [Standalone](../tests/standalone.sh), [guards](../tests/guards.sh) |
| Resources and private state | [Sync](../cli/internal/app/resources.go) rechecks [ownership](../cli/internal/resource/file.go) before updates. The application controls the [root lock](../cli/internal/workspace/lock.go). The [journal adapter](../cli/internal/journal/store.go) checks checkout identity. | [Ownership](../tests/ownership.sh), [remount](../tests/remount.sh) |
| Skills, repositories and decisions | [Skill selection and declaration edits](../cli/internal/app/skills.go) use [Git sources](../cli/internal/git/sources.go). [Decision links](../cli/internal/app/decisions.go) retain recovery information until both records match. | [Skills](../tests/skills.sh), [repositories](../tests/repositories.sh), [decisions](../tests/decisions.sh) |
| Layout and recovery | [Layout matching](../cli/internal/app/evolution.go) and [local history](../cli/internal/app/migrations.go) determine eligible moves. The [workspace adapter](../cli/internal/workspace/migrations.go) executes them. | [Migrations](../tests/migrations.sh), [evolution](../tests/evolution.sh), [upgrade](../tests/upgrade.sh) |
| Recursive commands | [Tree sync](../cli/internal/app/tree.go) finds nested spaces and checks existing roots before writes. The [CLI](../cli/internal/cli/presentation.go) converts reports into text, JSON and exit codes. [Main](../cli/main.go) supplies adapters and assets. | [Tree](../tests/tree.sh), [CLI automation](../tests/cli.sh) |

## How to verify changes

- **Fast feedback:** From `cli/`, run `go test -count=1 ./internal/repository ./internal/resource ./internal/app`
  for core tests. Keep real Git and filesystem tests in adapter packages.
  Use the same machine and a warm build cache. Record the median wall time of five
  runs and the package test times. Compare equivalent cases, not a pure function
  against the entire shell suite. Aim for under 100 ms of core test execution
  initially. Treat this as a target, not a CI timeout.
- **Overall cost:** Separately time `bash tests/repositories.sh` from the root
  before and after the pilot. Adding Go tests does not make the shell suite faster.
  Remove a redundant shell case only when a Go test covers its rule and another
  test still covers its real adapter and CLI contract.
- **Every change:** Run the affected Go and shell tests. Keep the existing
  [CI checks](../.github/workflows/verify.yml), including packaging and previous
  version compatibility. Use `go list` to check
  direct imports in CI. Reject CLI, adapter, `os`, `os/exec` and Unix dependencies
  in application and domain packages.
- **If a check fails:** Stop and fix or revert the last change. Use one production
  implementation per behaviour. Never run old and new writes on the same checkout.
  If the change requires a new data format or a different [ownership](ownership.md)
  or [recovery](lifecycle.md) rule, request a separate decision before continuing.
