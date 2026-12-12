{ pkgs, registry ? {} }:
let
  config = pkgs.writeText "spaces.json" (builtins.toJSON registry);
in pkgs.writeShellApplication {
  name = "spaces";
  runtimeInputs = [ pkgs.nix ];
  text = ''
    export SPACES_REGISTRY=${config}
    export SPACES_LIB=${pkgs.path}/lib
    exec ${pkgs.python3}/bin/python3 -B ${./.}/cli/spaces.py "$@"
  '';
}
