# Spaces architecture in Go

**Migration complete.** Go callers can [plan, check and sync](internal/app/commands.go)
one space or a recursive tree without CLI types. The [in-memory tests](internal/app/spaces_test.go)
show how to supply the ports and read a [report](internal/app/report.go).
Check `Err` before using `Drift`. If a write fails, inspect `Changed`, `Items`
and `NotProcessed` for partial work.

The goals are faster feedback on rules and a reusable application interface.
The application interface stays internal. The [Go module](go.mod) starts at the repository root so developers can [install the CLI](docs/install.md) with `go install`.

## Where each decision belongs

A **port** is a capability the application needs. An **adapter** connects the
application to a caller or provides a capability using an external system.
Use [small Go interfaces defined by the caller](https://go.dev/wiki/CodeReviewComments#interfaces).
Create each package only when the first behaviour needs it.

| Location | Responsibility |
| --- | --- |
| `main.go` | Construct adapters, supply the version and start the CLI. |
| `internal/cli` | Parse flags and translate typed results into text, JSON, stderr and exit codes. |
| `internal/app` | Expose `Plan`, `Check`, `Sync` and `Run`. Define the ports they use. Control ordering, checks before writes and partial results. |
| `internal/resource` | Use values to decide what is allowed. Do not read files, start processes or produce CLI output. |
| `internal/workspace`, `internal/journal` | Perform guarded writes and persist private state. Implement the ports. |

The CLI calls the application. The application imports domain packages, never
adapters. Adapters can import the types they implement or return. Pass concrete
adapters into the application from `main`. Do not add an interface for each
function or a general wrapper around `os` or `exec`.

## Application workflows

| Area | Boundary | Integration checks |
| --- | --- | --- |
| Declarations and targets | [Resolution](internal/app/manifest.go) selects a local `spaces.json` file and [validates the declaration](internal/app/layout.go). | [Standalone](tests/standalone.sh), [guards](tests/guards.sh) |
| Resources and private state | [Sync](internal/app/resources.go) rechecks [paths](internal/workspace/paths.go) before creating folders. The application controls the [root lock](internal/workspace/lock.go). The [journal adapter](internal/journal/store.go) checks checkout identity. | [Ownership](tests/ownership.sh), [remount](tests/remount.sh) |
| Layout and recovery | [Layout matching](internal/app/evolution.go) and [local history](internal/app/migrations.go) determine eligible moves. The [workspace adapter](internal/workspace/migrations.go) executes them. | [Migrations](tests/migrations.sh), [evolution](tests/evolution.sh) |
| Recursive commands | [Tree sync](internal/app/tree.go) finds nested spaces and checks existing roots before writes. The [CLI](internal/cli/presentation.go) converts reports into text, JSON and exit codes. [Main](main.go) supplies adapters. | [Tree](tests/tree.sh), [CLI automation](tests/cli.sh) |

## Activation selectors

[Activation lookup](internal/app/activation.go) is internal. It does not start a
shell or change how [existing commands](docs/commands.md) select a space.

- With no selector, use the nearest enclosing space, as `current` does.
- For an exact directory, use an absolute path, `.` or `..`, or a path that
  starts with `./` or `../`. The folder name can differ from the declared name.
- Otherwise, require a [space name](docs/declaration.md#fields) as the ID.
  For `study`, read only `$SPACES_HOME/study/spaces.json`. If `SPACES_HOME`
  is unset, use `~/spaces`. Require an absolute base directory and an exact
  match between the ID and the declared name. Reject symbolic links at the
  base directory, the named directory or the declaration.

Never scan for a name or try another selector after a failure. See the
[selector tests](tests/activation_test.go).

## How to verify changes

- **Fast feedback:** From the repository root, run `go vet ./... && go test -count=1 ./...`
  for core tests. Keep real filesystem tests in adapter packages.
  Use the same machine and a warm build cache. Record the median wall time of five
  runs and the package test times. Compare equivalent cases, not a pure function
  against the entire shell suite. Aim for under 100 ms of core test execution
  initially. Treat this as a target, not a CI timeout.
- **Every change:** Run the affected Go and shell tests. Keep the existing
  [CI checks](.github/workflows/verify.yml), including `go install .`. Use `go list` to check
  direct imports in CI. Reject CLI, adapter, `os`, `os/exec` and Unix dependencies
  in application and domain packages.
- **If a check fails:** Stop and fix or revert the last change. Use one production
  implementation per behaviour. Never run old and new writes on the same checkout.
  If the change requires a new data format or a different [ownership](docs/ownership.md)
  or [recovery](docs/lifecycle.md) rule, request a separate decision before continuing.
