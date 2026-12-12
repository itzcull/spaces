{ lib }:
let
  inherit (lib) types mkOption;
  name = types.strMatching "[a-z][a-z0-9-]*";
  safe = path:
    lib.all (part: !(builtins.elem (lib.toLower part) [ "" "." ".." ".git" "space.json" ])
      && builtins.match "[^[:cntrl:]]+" part != null) (lib.splitString "/" path);
  relative = types.addCheck types.str safe;
  templates = import ./templates.nix;
  options = {
    templates = mkOption { type = types.listOf name; default = []; };
    directories = mkOption { type = types.listOf relative; default = []; };
    files = mkOption { type = types.attrsOf types.str; default = {}; };
    skills = mkOption { type = types.attrsOf types.str; default = {}; };
    policies = mkOption { type = types.attrsOf types.str; default = {}; };
  };
  validate = cfg:
    let
      files = builtins.attrNames cfg.files;
      paths = cfg.directories ++ files;
      blocks = file: lib.any (lib.hasPrefix (file + "/")) paths
        || builtins.elem file cfg.directories;
    in if !(lib.all name.check (builtins.attrNames cfg.skills ++ builtins.attrNames cfg.policies))
      then throw "Invalid skill or policy name"
      else if !(lib.all safe files) || lib.any blocks files
      then throw "Unsafe or conflicting space paths" else cfg;
  resolve = declaration:
    let
      selected = declaration.templates or [];
      template = key: { config = templates.${key} or (throw "Unknown template: ${key}"); };
      cfg = (lib.evalModules {
        modules = [ { inherit options; } { config = declaration; } ] ++ map template selected;
      }).config;
    in validate (cfg // { directories = lib.unique cfg.directories; });
in { inherit resolve; }
