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
            modern = { root = "modern"; declaration = { version = 1; name = "modern"; layout.repos = "code"; }; };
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
echo '{"templates":["maintenance"]}' > "$tmp/checkout/space.json"
"$activate"
[[ -d $tmp/modern/code && ! -d $tmp/modern/.agents && ! -d $tmp/modern/.spaces ]]
[[ -d $tmp/example/reports && ! -e $tmp/absent && ! -e $tmp/checkout/policies/space.md ]]
"$activate" sync local
[[ -f $tmp/checkout/policies/space.md ]]
echo '{"templates":[],"policies":{"space":"review first"},"directories":["new"]}' > "$tmp/checkout/space.json"
cp "$tmp/checkout/policies/space.md" "$tmp/original"
"$activate"
[[ -d $tmp/checkout/new ]]
cmp "$tmp/original" "$tmp/checkout/policies/space.md"
"$activate" plan local | grep -q '^update policies/space.md'
"$activate" sync local
[[ $(<"$tmp/checkout/policies/space.md") == "review first" ]]
echo local > "$tmp/checkout/policies/space.md"
if "$activate"; then exit 1; fi
[[ $(<"$tmp/checkout/policies/space.md") == local ]]
