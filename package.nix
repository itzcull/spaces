{ pkgs, registry ? {} }:
let
  cli = pkgs.buildGoModule {
    pname = "spaces";
    version = pkgs.lib.removeSuffix "\n" (builtins.readFile ./cli/version.txt);
    src = ./cli;
    nativeCheckInputs = [ pkgs.gitMinimal ];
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
