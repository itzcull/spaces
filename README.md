# Spaces

Define folder and file types in [`spaces.json`](docs/declaration.md).
Spaces validates the declaration and creates missing required folders. Use `spaces check`
to find missing files and unexpected files or folders.

## Start a space

[Install Spaces](docs/install.md) with Go 1.26 or later. From the repository root:

```sh
go install .
spaces --help
```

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

## Upgrade a layout

Follow [the lifecycle and recovery guide](docs/lifecycle.md). Do not
rename folders to match a changed declaration before planning the move.

## Contributing

See the [Go architecture](docs/architecture-plan.md) for the application interface, adapters and tests.

The CLI tests use Go 1.26 or later. Python 3 runs test fixtures only.
Use `bash tests/standalone.sh` for the offline CLI. The layouts, evolution,
guards, remount and tree scripts in [tests](tests/) use Bash, Go and jq.
Use `bash tests/linux.sh` with a local
Alpine Docker image to exercise Linux moves without mounting user files.

Keep one behaviour and its tests in each commit. Use fictional examples.
Do not include real workspace contents in fixtures or logs.
