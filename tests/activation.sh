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
            sample = {
              root = "example";
              declaration = {
                version = 1;
                name = "sample";
                folders.reports = { path = "work/reports"; accepts = [ "report" ]; };
                contentTypes.report = { extensions = [ "pdf" ]; name = "[a-z]+"; };
                exclude = [ "private" ];
              };
            };
            local.root = "checkout";
            absent.root = "absent";
          };
        }
      ];
    };
    package = builtins.head (builtins.filter (p: pkgs.lib.getName p == "spaces") home.config.home.packages);
  in pkgs.writeShellScript "activate-spaces" (
    "if (( $# )); then exec ${package}/bin/spaces \"$@\"; fi\n" +
    "set -eu\nrun() { \"$@\"; }\n" + home.config.home.activation.syncSpaces.data)
')
mkdir "$tmp/checkout"
echo '{"version":1,"name":"checkout","folders":{"notes":{"path":"notes","accepts":[]}}}' > "$tmp/checkout/spaces.json"
"$activate"
[[ -d $tmp/example/work/reports && ! -e $tmp/absent && -d $tmp/checkout/notes ]]
[[ ! -e $tmp/example/spaces.json && ! -e $tmp/example/.spaces ]]
"$activate" config show --space sample --json | jq -e '.data.contentTypes.report.extensions==["pdf"]'
rmdir "$tmp/checkout/notes"
echo local > "$tmp/checkout/notes"
if "$activate"; then exit 1; fi
[[ $(<"$tmp/checkout/notes") == local ]]
