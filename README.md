# Spaces

Spaces is a command-line tool for keeping a workspace organized as it grows.
You define where files belong, how to name them, and what each Markdown
file must contain. Spaces checks those rules against the files on disk.

A **space** is a folder tree with a [`spaces.json`](docs/declaration.md) file
at its root. You choose the layout. For example, you can require a `Research`
folder and a date in each note's filename. You can also require a `source`
field and a `Findings` heading in every note.

- `spaces check` reports missing folders, unexpected files, and notes that
  break your rules. It leaves your files unchanged.
- `spaces plan` previews missing folders and conflicts. `spaces sync` creates
  required folders. It never moves, rewrites, or deletes your files.
- [`spaces open`](docs/commands.md#activation) starts an interactive shell
  with a trusted space's settings. Type `exit` to return to your shell.
- With a [template](docs/declaration.md#creating-files), `spaces content create`
  can start a new note with the required headings and a matching filename.

## Install or update Spaces

Use [Go 1.26 or later](https://go.dev/doc/install) on macOS or Linux.
Make sure the [Go executable directory](docs/install.md#verify-the-installation)
is on your `PATH`.

Run these commands from any directory. Repeat them to update Spaces.

```sh
go install github.com/itzcull/spaces@latest
spaces --version
```

[Go prefers stable releases](https://go.dev/ref/mod#version-queries).
If none exist, `@latest` selects the highest prerelease.

### Install a specific version or downgrade

Choose a tag from the [releases](https://github.com/itzcull/spaces/releases).
For example, to install the first v1 release candidate:

```sh
go install github.com/itzcull/spaces@v1.0.0-rc.1
```

To test unreleased changes, [install from a checkout or `main`](docs/install.md).

## Start a space

Use a new path for this example:

```sh
spaces init ./example
cd example
# Edit spaces.json to declare the folders you need.
spaces config validate
spaces plan
spaces sync
spaces check
```

Without input, `init` declares an empty root folder. To use a
reviewed declaration, run `spaces init ./example --config INPUT` instead.

For a directory without a declaration, preview `spaces adopt PATH --dry-run`.
To record the baseline, repeat the command without `--dry-run`.
If the directory already has `spaces.json`, skip adoption.
Run `spaces plan PATH` before `spaces sync PATH`.
Use `--recursive` to include [nested spaces](docs/declaration.md#nested-spaces).

See [commands](docs/commands.md), [model](docs/model.md),
[declaration](docs/declaration.md),
[ownership](docs/ownership.md) and [recovery](docs/lifecycle.md).

## Browse the [registry](registry/)

The CLI includes the [catalogue](registry/registry.json). These commands
work offline. Inspect a starter before copying it into a new space:

```sh
spaces registry list
spaces registry show agent-skills
spaces init ./example --from agent-skills
```

For an existing directory without a declaration, preview
`spaces adopt ./example --from agent-skills --dry-run`.
Omit `--dry-run` to adopt it. The copy belongs to your project.
Upgrading Spaces does not change it.

To [import a type](docs/declaration.md#import-types) into an existing space,
run `spaces add skill-collection`. This does not change the root rules.
For third-party entries, see [public GitHub registries](registry/#use-a-public-github-registry).

## Check before committing

If the space root is also the Git repository root, run `spaces hooks install`.
The [pre-commit hook](docs/commands.md#git-hooks) checks the working tree,
including unstaged changes and nested spaces. If you already use a hook
manager, add `spaces check --recursive` to it instead.

## Check in GitHub Actions

Replace `FULL_COMMIT_SHA` with a reviewed Spaces commit.

### Verify a workspace in one job

The [verify workflow](.github/workflows/verify.yml) checks out your
repository and checks its layout on Linux. Omit `with` to check only
the repository root. Set `path` relative to that root.

```yaml
on: [push, pull_request]
permissions:
  contents: read
jobs:
  layout:
    uses: itzcull/spaces/.github/workflows/verify.yml@FULL_COMMIT_SHA
    with:
      path: 'example workspace'
      recursive: true
```

### Check a workspace in an existing job

After checkout, use the [check action](.github/actions/check/action.yml)
on Linux or macOS. It builds Spaces from the pinned action source.
It does not need a separate setup step.

```yaml
- uses: itzcull/spaces/.github/actions/check@FULL_COMMIT_SHA
  with:
    path: 'example workspace'
    recursive: 'true'
```

Both interfaces run `spaces check --json` without sync or migrations.
They return the [CLI exit status](docs/commands.md#automation).
By default, both check the local declaration and its [imports](docs/declaration.md#import-types).

To [enforce a built-in definition](registry/#enforce-a-definition) instead,
replace the `recursive` input with `definition: agent-skills`. This uses
the definition from the pinned Spaces commit. To require a specific
import alongside local rules, [verify its binding](registry/#skill-collections)
before running the default check.

### Install the CLI for later steps

Use the [setup action](.github/actions/setup/action.yml) instead of
`check` when you need to run your own commands. It adds the pinned
CLI to `PATH` for the rest of the job.

```yaml
- uses: itzcull/spaces/.github/actions/setup@FULL_COMMIT_SHA
- run: spaces config validate
- run: spaces check --recursive
```

## Upgrade a layout

Follow [the lifecycle and recovery guide](docs/lifecycle.md). Do not
rename folders to match a changed declaration before planning the move.

## Contributing

See the [Go architecture](ARCHITECTURE.md) for the application interface,
adapters and tests. The [architecture decision records](adrs/) explain
why we chose the current design.

The CLI tests use Go 1.26 or later. Python 3 runs test fixtures and the
[skill collection policy](registry/#skill-collections).
Use `bash tests/standalone.sh` for the offline CLI. The layouts, evolution,
guards, remount and tree scripts in [tests](tests/) use Bash, Go and jq.
Use `bash tests/linux.sh` with a local
Alpine Docker image to exercise Linux moves without mounting user files.

Keep one behaviour and its tests in each commit. Use fictional examples.
Do not include real workspace contents in fixtures or logs.

## Publish a release

Push a new version tag such as `v1.0.0` to GitHub.
The [CI workflow](.github/workflows/ci.yml) checks the tagged commit on
macOS and Linux. If all checks pass, it publishes a GitHub release with
generated notes. Use a tag such as `v1.0.0-rc.1` for a prerelease.

## License

[MIT](LICENSE) © 2026 Will Cullen.
