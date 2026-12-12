#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
nix eval --offline --impure --json --expr '
  let
    flake = builtins.getFlake (toString ./.);
    pkgs = flake.inputs.nixpkgs.legacyPackages.${builtins.currentSystem};
    check = instances:
      let result = flake.inputs.home-manager.lib.homeManagerConfiguration {
        inherit pkgs;
        modules = [
          flake.homeModules.default
          {
            home = { username = "tester"; homeDirectory = "/home/tester"; stateVersion = "26.11"; };
            programs.spaces.instances = instances;
          }
        ];
      };
      in (builtins.tryEval result.activationPackage.drvPath).success;
    valid = { root = "dev/example"; declaration.directories = [ "reports" ]; };
  in [
    (check { sample = valid; })
    (!(check { sample = valid; copy = valid; }))
    (!(check { sample = valid; nested.root = "dev/example/child"; }))
    (!(check { sample.root = "../example"; }))
  ]
' | jq -e 'all' >/dev/null
