{
  description = "Declarative agent spaces";
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  inputs.home-manager = {
    url = "github:nix-community/home-manager";
    inputs.nixpkgs.follows = "nixpkgs";
  };

  outputs = { nixpkgs, ... }:
    let
      eachHost = nixpkgs.lib.genAttrs [
        "aarch64-darwin" "x86_64-darwin" "x86_64-linux" "aarch64-linux"
      ];
    in {
      homeModules.default = ./home.nix;
      packages = eachHost (system: {
        default = import ./package.nix { pkgs = nixpkgs.legacyPackages.${system}; };
      });
      lib = import ./lib.nix { inherit (nixpkgs) lib; };
    };
}
