{ pkgs, registry ? {} }:
let
  cli = pkgs.buildGoModule {
    pname = "spaces";
    version = pkgs.lib.removeSuffix "\n" (builtins.readFile ./cli/version.txt);
    src = ./cli;
    vendorHash = "sha256-PogPMzmnzOhUyiwWhBAAaUDBtD/zeeGrCZ2bwmaqXF4=";
  };
  config = pkgs.writeText "spaces.json" (builtins.toJSON registry);
in pkgs.writeShellApplication {
  name = "spaces";
  text = ''
    export SPACES_REGISTRY=${config}
    exec ${cli}/bin/spaces "$@"
  '';
}
