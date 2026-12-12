# Spaces

Use Spaces to define an agent workspace and keep its files in the declared state.
The framework does not manage accounts or credentials.

## Start a space

From a checkout, run `nix build` and put `result/bin` on PATH.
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

Activation creates study from Nix. For project it reads an existing
`space.json` at runtime. It skips missing checkouts. It does not clone,
pull, migrate or remove repositories. A pending migration blocks sync.
Keep secrets out of Nix declarations. Use relative roots below home.
Use `spaces list` to see the names and paths.

## Upgrade a layout

Back up the checkout. Append a version in space.json, for example:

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

Run `bash tests/declarations.sh`, `bash tests/cli.sh`, `bash tests/migrations.sh`,
`bash tests/home.sh` and `bash tests/activation.sh`.
Keep one behaviour and its tests in each commit. Use fictional examples.
Do not include real workspace contents in fixtures, logs or the Nix store.
