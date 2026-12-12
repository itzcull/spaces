#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
nix eval --offline --impure --json --expr '
  let
    flake = builtins.getFlake (toString ./.);
    check = system: instances:
      let result = flake.inputs.home-manager.lib.homeManagerConfiguration {
        pkgs = builtins.getAttr system flake.inputs.nixpkgs.legacyPackages;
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
  local = check builtins.currentSystem;
  in [
    (builtins.all (system: check system { sample = valid; }) (builtins.attrNames flake.packages))
    (!(local { sample = valid; copy = valid; }))
    (!(local { sample = valid; nested.root = "dev/example/child"; }))
    (!(local { sample.root = "../example"; }))
  ]
' | jq -e 'all' >/dev/null
