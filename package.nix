{ pkgs, registry ? {} }:
let
  cli = pkgs.buildGoModule {
    pname = "spaces";
    version = "0.1.0";
    src = ./cli;
    vendorHash = "sha256-86aeTe2lVToXeEqz1gXf+UuyF/Qw5eIMcXTlScspAKE=";
  };
  config = pkgs.writeText "spaces.json" (builtins.toJSON registry);
in pkgs.writeShellApplication {
  name = "spaces";
  runtimeInputs = [ pkgs.nix ];
  text = ''
    export SPACES_REGISTRY=${config}
    export SPACES_LIB=${pkgs.path}/lib
    export SPACES_RESOLVER=${./.}/resolve.nix
    exec ${cli}/bin/spaces "$@"
  '';
}
