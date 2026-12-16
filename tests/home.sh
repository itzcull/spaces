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
    valid = { root = "dev/example"; declaration = { version = 1; name = "sample"; root = "root"; types.root = { kind = "folder"; requires.reports = "reports"; }; types.reports = { kind = "folder"; accepts = []; }; }; };
  local = check builtins.currentSystem;
  in [
    (builtins.all (system: check system { sample = valid; }) (builtins.attrNames flake.packages))
    (!(local { sample = valid; copy = valid; }))
    (!(local { sample = valid; nested.root = "dev/example/child"; }))
    (!(local { "Bad Name" = valid; }))
    (!(local { sample.root = "../example"; }))
    (!(local { sample.root = "/outside"; }))
    (!(local { sample.root = "dev/.GIT/config"; }))
    (!(local { sample.root = "dev/.spaces/backup"; }))
    (!(local { sample.root = "dev/SPACES.JSON"; }))
    (!(local { sample = valid; nested.root = "Dev/Example/child"; }))
  ]
' | jq -e 'all' >/dev/null
