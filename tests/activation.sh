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
                root = "root";
                types.root = { kind = "folder"; requires.work = "work"; };
                types.work = { kind = "folder"; requires.reports = "reports"; };
                types.reports = { kind = "folder"; accepts = [ "report" ]; };
                types.report = { kind = "file"; extensions = [ "pdf" ]; name = "[a-z]+"; };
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
echo '{"version":1,"name":"checkout","root":"root","types":{"root":{"kind":"folder","requires":{"notes":"notes"}},"notes":{"kind":"folder","accepts":[]}}}' > "$tmp/checkout/spaces.json"
"$activate"
[[ -d $tmp/example/work/reports && ! -e $tmp/absent && -d $tmp/checkout/notes ]]
[[ ! -e $tmp/example/spaces.json && ! -e $tmp/example/.spaces ]]
"$activate" config show --space sample --json | jq -e '.data.types.report.extensions==["pdf"]'
rmdir "$tmp/checkout/notes"
echo local > "$tmp/checkout/notes"
if "$activate"; then exit 1; fi
[[ $(<"$tmp/checkout/notes") == local ]]
