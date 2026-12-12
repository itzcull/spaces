{ config, lib, pkgs, ... }:
let
  inherit (lib) types mkOption;
  spaces = import ./lib.nix { inherit lib; };
  cfg = config.programs.spaces;
  instance = types.submodule {
    options = {
      root = mkOption { type = types.str; description = "Directory relative to home."; };
      declaration = mkOption {
        type = types.nullOr types.attrs;
        default = null;
        description = "Use null to read space.json at runtime.";
      };
    };
  };
  registry = lib.mapAttrs (_: item: {
    root = "${config.home.homeDirectory}/${item.root}";
    manifest = if item.declaration == null then null else spaces.resolve item.declaration;
  }) cfg.instances;
  roots = map (item: lib.toLower item.root) (builtins.attrValues cfg.instances);
  uniqueRoot = root: lib.all (other: !(lib.hasPrefix (root + "/") other)) roots;
  package = import ./package.nix { inherit pkgs registry; };
in {
  options.programs.spaces.instances = mkOption {
    type = types.attrsOf instance;
    default = {};
    description = "Named spaces on this host.";
  };

  config = lib.mkIf (cfg.instances != {}) {
    assertions = [
      {
        assertion = lib.all spaces.name.check (builtins.attrNames registry)
          && lib.all spaces.safe roots && lib.allUnique roots && lib.all uniqueRoot roots;
        message = "Use simple space names and distinct, non-overlapping roots inside home.";
      }
    ];
    home.packages = [ package ];
  };
}
