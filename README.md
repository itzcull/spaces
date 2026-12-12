# Spaces

Use Spaces to define an agent workspace and keep its files in the declared state.
The framework does not manage accounts or credentials.

## Start a space

Run `nix run . -- --help` from a checkout. Nix builds the Go CLI and
supplies the declaration resolver. To use `spaces` in the current shell,
run `nix build`, then `export PATH="$PWD/result/bin:$PATH"`.
For an existing directory, replace init with adopt. Adopt writes only
`space.json`. Run from a trusted directory. Review skills before loading them.

```sh
spaces init ./example --template base --template domain --template maintenance
cd example
spaces plan
spaces sync
spaces check
```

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

Back up the checkout. For a host-defined space, change the Nix declaration
and use the CLI built from that candidate configuration. Do not add a local
declaration. For a checkout, append a version in space.json, for example:

```json
{"templates":["base"],"migrations":[[{"from":"notes","to":"context/notes"}]]}
```

Use independent paths. Do not move a managed resource or a directory
containing Git metadata or links. Run `spaces plan`, then `spaces migrate`.
Review the changes and update links. Run `spaces sync` and `spaces check`.
Use `spaces rollback` before editing the moved files if the result is wrong.
Keep the declaration until rollback finishes. Check Git status before
committing. Local recovery records live under `$XDG_STATE_HOME/spaces`
(default `~/.local/state/spaces`). Do not delete these during a migration.

## Contributing

The CLI tests use Go 1.26 or later. Python 3 runs test fixtures only.
To check upgrade and rollback with a previous build, run
`bash tests/upgrade.sh /path/to/previous/bin/spaces`.

Run `bash tests/declarations.sh`, `bash tests/cli.sh`, `bash tests/ownership.sh`,
`bash tests/migrations.sh`,
`bash tests/home.sh` and `bash tests/activation.sh`.
Keep one behaviour and its tests in each commit. Use fictional examples.
Do not include real workspace contents in fixtures, logs or the Nix store.
