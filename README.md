# Spaces

Use Spaces to define an agent workspace and keep its files in the declared state.
The framework does not manage accounts or credentials.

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
spaces config show
spaces plan
spaces check
spaces decision create "Use Go"
spaces decision show 001
```

For an existing directory **without** a declaration, preview the mappings
with `spaces adopt PATH --dry-run`. If they match your layout, run
`spaces adopt PATH`. Review the declaration and snapshot. Run `spaces plan PATH --diff`.
If you approve the changes, run `spaces sync PATH` and `spaces check PATH`.
For an existing space.json, skip adoption. Review any code or skills before
trusting a space. Use Git for Git sources. Local operations need no agent,
Nix installation or cloud account.

For optional Nix packaging, run `nix run . -- --help` or `nix build`.

See [commands](docs/commands.md), [model](docs/model.md),
[templates](docs/templates.md), [declaration](docs/declaration.md),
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
      declaration.templates = [ "base" "knowledge" ];
    };
    project.root = "dev/project";
  };
}
```

Activation creates missing directories for study from Nix. For project it
reads an existing `space.json` at runtime. It skips missing checkouts.
It checks for conflicts but never installs or updates files. It does not
clone, pull, migrate or remove repositories. A pending migration blocks sync.
Keep secrets out of Nix declarations. Use relative roots below home.
Use `spaces list` to see the names and paths. From the registered root,
`spaces plan .` and `spaces plan study` agree for study. Do not adopt a
host-defined root.

## Review template updates

Use the same Spaces revision as the space maintainer. Before changing a
checkout, review the proposed text in a private terminal:

```sh
spaces plan project --diff
spaces sync project
spaces check project
```

Run sync only after approving the plan. If the plan reports a conflict,
stop. Compare the local file with its source and save any local edits.
For a fresh clone with older committed templates, first build the matching
reviewed revision. Use its CLI to check and sync the matching files. Then
plan the new revision, review the diff and sync explicitly. Commit reviewed
template changes with the space. Never force ownership by deleting local
files. If the old and new versions use different state formats, first run
the new CLI with the matching template contents, or reconcile the files
manually in a separate checkout.

## Upgrade a layout

Follow [the lifecycle and recovery guide](docs/lifecycle.md). Do not
rename folders to match a changed declaration before planning the move.

## Contributing

See the [Go architecture migration plan](docs/architecture-plan.md) for the proposed changes to the CLI and tests.

The CLI tests use Go 1.26 or later. Python 3 runs test fixtures only.
To check upgrade and rollback with a previous build, run
`bash tests/upgrade.sh /path/to/previous/bin/spaces`.

Use `bash tests/standalone.sh` for the offline CLI. The layouts, skills,
repositories, decisions, evolution, guards, remount and tree scripts in
[tests](tests/) cover v1 behavior. They use Bash, Go, jq and local Git.
The cli, migrations, ownership and declarations scripts also run without Nix.
The home and activation scripts require Nix.
Run `bash tests/compatibility.sh CANDIDATE PREVIOUS`
with absolute executable paths. Use `bash tests/linux.sh` with a local
Alpine Docker image to exercise Linux moves without mounting user files.

Keep one behaviour and its tests in each commit. Use fictional examples.
Do not include real workspace contents in fixtures, logs or the Nix store.
