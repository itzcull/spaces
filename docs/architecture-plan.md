# Migrate Spaces to a hexagonal architecture in Go

**Progress:** The first two milestones are complete. Go callers can now
[plan](../cli/internal/app/repositories.go) and [sync](../cli/internal/app/sync.go)
repositories with either the [Git adapter](../cli/internal/git/checkouts.go)
or an [in-memory implementation](../cli/internal/app/sync_test.go).
The CLI still holds the root lock. Next, separate [declarations and targets](#remaining-work-in-order).

The goals are faster feedback on rules and a reusable application interface.
This plan does not add another user interface, publish a Go library or change
stored data. Keep [the Go module](../cli/go.mod) and `go build .` in `cli/`.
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
| `internal/app` | Expose operations such as `PlanRepositories` and `SyncRepositories`. Define the ports they use. Control ordering, checks before writes and partial results. |
| `internal/repository`, later `internal/resource` and other domain packages | Use values to decide what is allowed. Do not read files, start processes or produce CLI output. |
| `internal/git`, `internal/workspace`, `internal/journal` | Inspect checkouts, perform guarded writes and persist private state. Implement the ports. |

The CLI calls the application. The application imports domain packages, never
adapters. Adapters can import the types they implement or return. Pass concrete
adapters into the application from `main`. Do not add an interface for each
function or a general wrapper around `os` or `exec`.

## First milestone: offline repository planning

Use [the CLI output](../cli/repos.go) and the
[command contract](commands.md#automation) as the reference. Each step below
can ship separately. Leave unrelated commands in `package main`.

1. **Record current behaviour.** Run [the repository suite](../tests/repositories.sh).
   Check its assertions against the cases below. Add a CLI example only for a
   missing contract, such as the difference between a reported conflict and a
   failed operation. Record the timing as described below.
2. **Extract the preview decision.** Give `repository.Preview` an observed
   checkout status and conflict details. Return the proposed action, whether
   sync may advance the checkout, and whether the observation indicates drift.
   Use it in the existing planning path. Leave inspection, writes and output in
   place. Test the decision with a table of inputs and expected results.
3. **Extract the read operation.** Give `app.PlanRepositories` declared
   repositories and a read-only `CheckoutInspector`. Return ordered, typed
   findings and an error. Start with an adapter in `package main` that calls
   the existing inspection and conflict checks. Convert between existing and
   new types there. No new package imports `main`. Test the operation from
   `app_test` with an in-memory inspector.
4. **Separate presentation.** Have the CLI translate findings into the existing
   items and text. Move `repo status` and the repository part of `check` one at
   a time. Share observations, not display rules. Keep `repo list` and
   `sync --directories-only` independent of Git. Check [doctor and recursive
   callers](../cli/tree.go) before removing the old result conversion.

| Given | Expected behaviour |
| --- | --- |
| Missing checkout | Plan proposes clone. Check reports drift. Neither creates a directory. |
| Clean checkout or unknown remote counts | Plan reports fetch with `mayFastForward`. It does not fetch. |
| Behind, with no known conflict | Plan proposes fast-forward. Check reports drift. |
| Incoming space declaration or ignored file collision | Plan reports blocked with the path. Sync must refuse before changing any checkout. |
| Dirty or feature branch | Preserve the reason. Do not propose an update or treat it as missing. |

**Decision point:** Continue when a Go caller can get the same findings without
CLI types, Git or disk, and the real CLI still passes the repository suite.
If tests need Git command strings or CLI options, revise the boundary first.

## Second milestone: repository writes

1. Extract the Git and local path operations behind the inspector. Keep
   [Git process settings](../cli/internal/git/run.go) and [path checks](../cli/internal/workspace/paths.go)
   in the real adapters. Test them with temporary local repositories. Share
   representative observations with the in-memory inspector to catch differences.
2. Move the checks for **all** declared repositories into the application before
   the first checkout change. Test that a conflict in the last checkout leaves
   the first missing checkout absent. Keep the existing root lock around the
   operation until the application owns that lock.
3. Move cloning, then updating, in separate commits. Keep staged clones and
   exclusive moves. For an eligible update, fetch and inspect again. Check the
   target revision for conflicts before a guarded fast-forward. Never execute an
   offline preview as permission to write. Test a checkout that changes after
   fetch and an incoming file that would overwrite local work.
4. Route `repo sync`, then general `sync`, through the same operation. Return
   completed work even on error. Verify parent directory creation, skipped and
   failed checkouts, later unprocessed entries and commit IDs. Keep the different
   receipt rules in the CLI. Run the [recursive suite](../tests/tree.sh) too.

## Remaining work, in order

Repeat the read, decide, apply and present sequence for one behaviour per commit.
Move shared code when its first caller needs it. Do not move entire files at once.

| Area | First extraction and checks before moving on |
| --- | --- |
| Declarations and targets | Separate resolution from registry, file and embedded asset reads. Preserve host ownership, legacy inputs and selector errors. Run [standalone](../tests/standalone.sh) and [guards](../tests/guards.sh). |
| Resources and private state | Decide create, update or conflict from desired content, observed content and the saved digest. Recheck ownership at write time. Move locking and journal access behind ports without changing lock scope, checkout identity or save order. Run [ownership](../tests/ownership.sh) and [remount](../tests/remount.sh). |
| Skills, repository edits and decisions | Separate source selection, declaration edits and decision links from installation and persistence. Verify pinned revisions, preserved local files and interrupted links with [skills](../tests/skills.sh), [repositories](../tests/repositories.sh) and [decisions](../tests/decisions.sh). |
| Layout changes and recovery | Separate move eligibility from execution. Keep snapshots separate from local history. Verify interruption, rollback and later edits with [migrations](../tests/migrations.sh), [evolution](../tests/evolution.sh) and [upgrade](../tests/upgrade.sh). |
| Whole commands and recursive trees | Compose the extracted operations for one root, then many. Replace calls that construct synthetic CLI options with typed operations. Preserve discovery, checks before writes and partial results. Verify [tree](../tests/tree.sh) and [CLI automation](../tests/cli.sh). Leave only wiring in `main`. |

## How to verify progress

- **Fast feedback:** From `cli/`, run `go test -count=1 ./internal/repository ./internal/app`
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

Finish when a second Go caller can plan, check and sync through the application
without CLI types, all system access goes through adapters, and the existing CLI
and stored data remain compatible. A public Go API can wait for an external caller.
