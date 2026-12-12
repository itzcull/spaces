{ pkgs, registry ? {} }:
let
  cli = pkgs.buildGoModule {
    pname = "spaces";
    version = "0.6.0-dev";
    src = ./cli;
    vendorHash = "sha256-86aeTe2lVToXeEqz1gXf+UuyF/Qw5eIMcXTlScspAKE=";
  };
  config = pkgs.writeText "spaces.json" (builtins.toJSON registry);
in pkgs.writeShellApplication {
  name = "spaces";
  text = ''
    export SPACES_REGISTRY=${config}
    exec ${cli}/bin/spaces "$@"
  '';
}
