{ pkgs, registry ? {} }:
let
  cli = pkgs.buildGoModule {
    pname = "spaces";
    version = pkgs.lib.removeSuffix "\n" (builtins.readFile ./cli/version.txt);
    src = ./cli;
    nativeCheckInputs = [ pkgs.gitMinimal ];
    vendorHash = "sha256-XCEnfNW0jT9RWi0qjmeiHJ9v1Uyldi9JnVdZaBzPu9w=";
  };
  config = pkgs.writeText "spaces.json" (builtins.toJSON registry);
in pkgs.writeShellApplication {
  name = "spaces";
  text = ''
    export SPACES_REGISTRY=${config}
    exec ${cli}/bin/spaces "$@"
  '';
}
