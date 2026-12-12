{
  description = "Declarative agent spaces";
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs = { self, nixpkgs }:
    let
      eachHost = nixpkgs.lib.genAttrs [
        "aarch64-darwin" "x86_64-darwin" "x86_64-linux" "aarch64-linux"
      ];
    in {
      packages = eachHost (system: {
        default = import ./package.nix { pkgs = nixpkgs.legacyPackages.${system}; };
      });
      lib = import ./lib.nix { inherit (nixpkgs) lib; };
    };
}
