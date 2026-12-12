#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export XDG_STATE_HOME="$tmp/state"
export SPACE_TEST_HOME="$tmp"
activate=$(nix build --offline --impure --no-link --print-out-paths --expr '
  let
    flake = builtins.getFlake (toString ./.);
    pkgs = flake.inputs.nixpkgs.legacyPackages.${builtins.currentSystem};
    home = flake.inputs.home-manager.lib.homeManagerConfiguration {
      inherit pkgs;
      modules = [
        flake.homeModules.default
        {
          home = {
            username = "tester";
            homeDirectory = builtins.getEnv "SPACE_TEST_HOME";
            stateVersion = "26.11";
          };
          programs.spaces.instances = {
            sample = { root = "example"; declaration.directories = [ "reports" ]; };
            local.root = "checkout";
            absent.root = "absent";
          };
        }
      ];
    };
  in pkgs.writeShellScript "activate-spaces" (
    "set -eu\nrun() { \"$@\"; }\n" + home.config.home.activation.syncSpaces.data)
')
mkdir "$tmp/checkout"
echo '{"templates":["maintenance"]}' > "$tmp/checkout/space.json"
"$activate"
[[ -d $tmp/example/reports && ! -e $tmp/absent && -f $tmp/checkout/policies/space.md ]]
"$activate"
echo local > "$tmp/checkout/policies/space.md"
if "$activate"; then exit 1; fi
[[ $(<"$tmp/checkout/policies/space.md") == local ]]
