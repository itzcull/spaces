{ config, lib, pkgs, ... }:
let
  inherit (lib) types mkOption;
  cfg = config.programs.spaces;
  instance = types.submodule {
    options = {
      root = mkOption { type = types.str; description = "Directory relative to home."; };
      declaration = mkOption {
        type = types.nullOr types.attrs;
        default = null;
        description = "Use null to read spaces.json at runtime.";
      };
    };
  };
  registry = lib.mapAttrs (_: item: {
    home = config.home.homeDirectory;
    root = "${config.home.homeDirectory}/${item.root}";
    inherit (item) declaration;
  }) cfg.instances;
  roots = map (item: lib.toLower item.root) (builtins.attrValues cfg.instances);
  validName = (types.strMatching "[a-z][a-z0-9-]*").check;
  safeRoot = root: lib.all (part:
    !(builtins.elem part [ "" "." ".." ".git" ".spaces" "spaces.json" ])
    && builtins.match "[^[:cntrl:]]+" part != null
  ) (lib.splitString "/" root);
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
        assertion = lib.all validName (builtins.attrNames registry)
          && lib.all safeRoot roots && lib.allUnique roots && lib.all uniqueRoot roots;
        message = "Use simple space names and distinct, non-overlapping roots inside home.";
      }
    ];
    home.packages = [ package ];
    home.activation.syncSpaces = lib.hm.dag.entryAfter [ "writeBoundary" ] (
      lib.concatStrings (lib.mapAttrsToList (key: item:
        let
          command = "run ${package}/bin/spaces sync ${lib.escapeShellArg key} --directories-only";
          root = lib.escapeShellArg item.root;
        in if item.declaration != null then command + "\n" else ''
          if [[ -e ${root}/spaces.json ]]; then
            ${command}
          else
            echo "Skipping ${key}: check out its spaces.json first" >&2
          fi
        ''
      ) registry)
    );
  };
}
