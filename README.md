# Spaces

Define folder and file types in [`spaces.json`](docs/declaration.md).
Spaces validates the declaration and creates missing required folders. Use `spaces check`
to find missing files and unexpected files or folders.

## Start a space

[Install Spaces](docs/install.md) with Homebrew on Apple Silicon, APT or DNF
on Linux, or Nix on either platform. Each target also has a portable archive.

Alternatively, use Go 1.26 or later to build one executable from a trusted checkout:

```sh
(cd cli && go build -o ../spaces .)
export PATH="$PWD:$PATH"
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

For optional Nix packaging, run `nix run . -- --help` or `nix build`.

See [commands](docs/commands.md), [model](docs/model.md),
[declaration](docs/declaration.md),
[ownership](docs/ownership.md) and [recovery](docs/lifecycle.md).

## Provision with Home Manager

Add `inputs.spaces.url = "git+https://github.com/itzcull/spaces.git";`
to a flake with Git access to the private repository. Pass its output to
your Home Manager configuration:

```nix
{
  imports = [ spaces.homeModules.default ];
  programs.spaces.instances = {
    study = {
      root = "dev/study";
      declaration = {
        version = 1;
        name = "study";
        root = "workspace";
        types.workspace = { kind = "folder"; requires.Notes = "notes"; };
        types.notes = { kind = "folder"; accepts = [ "note" ]; };
        types.note = { kind = "file"; extensions = [ "md" ]; name = "[a-z-]+"; };
      };
    };
    project.root = "dev/project";
  };
}
```

Activation creates missing directories for study from Nix. For project it
reads an existing `spaces.json` at runtime. It skips missing checkouts.
It checks for conflicts but never installs or updates files.
A pending migration blocks sync.
Keep secrets out of Nix declarations. Use relative roots below home.
Use `spaces list` to see the names and paths. From the registered root,
`spaces plan .` and `spaces plan study` agree for study. Do not adopt a
host-defined root.

## Upgrade a layout

Follow [the lifecycle and recovery guide](docs/lifecycle.md). Do not
rename folders to match a changed declaration before planning the move.

## Contributing

See the [Go architecture](docs/architecture-plan.md) for the application interface, adapters and tests.

The CLI tests use Go 1.26 or later. Python 3 runs test fixtures only.
Use `bash tests/standalone.sh` for the offline CLI. The layouts, evolution,
guards, remount and tree scripts in [tests](tests/) use Bash, Go and jq.
The cli, migrations, ownership and declarations scripts also run without Nix.
The home and activation scripts require Nix.
Use `bash tests/linux.sh` with a local
Alpine Docker image to exercise Linux moves without mounting user files.

Keep one behaviour and its tests in each commit. Use fictional examples.
Do not include real workspace contents in fixtures, logs or the Nix store.
