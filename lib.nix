{ lib }:
let
  inherit (lib) types mkOption;
  name = types.strMatching "[a-z][a-z0-9-]*";
  safe = path:
    lib.all (part: !(builtins.elem (lib.toLower part) [ "" "." ".." ".git" "space.json" ])
      && builtins.match "[^[:cntrl:]]+" part != null) (lib.splitString "/" path);
  relative = types.addCheck types.str safe;
  templates = import ./templates.nix;
  move = types.submodule {
    options = {
      from = mkOption { type = relative; };
      to = mkOption { type = relative; };
    };
  };
  options = {
    migrations = mkOption { type = types.listOf (types.nonEmptyListOf move); default = []; };
    templates = mkOption { type = types.listOf name; default = []; };
    directories = mkOption { type = types.listOf relative; default = []; };
    files = mkOption { type = types.attrsOf types.str; default = {}; };
    skills = mkOption { type = types.attrsOf types.str; default = {}; };
    policies = mkOption { type = types.attrsOf types.str; default = {}; };
  };
  validate = cfg:
    let
      files = map lib.toLower (builtins.attrNames cfg.files);
      paths = (map lib.toLower cfg.directories) ++ files;
      blocks = file: lib.any (lib.hasPrefix (file + "/")) paths;
    in if !(lib.all name.check (builtins.attrNames cfg.skills ++ builtins.attrNames cfg.policies))
      then throw "Invalid skill or policy name"
      else if !(lib.all safe files) || !(lib.allUnique paths) || lib.any blocks files
      then throw "Unsafe or conflicting space paths" else cfg;
  resolve = declaration:
    let
      selected = declaration.templates or [ "base" ];
      template = key: { config = templates.${key} or (throw "Unknown template: ${key}"); };
      cfg = (lib.evalModules {
        modules = [ { inherit options; } { config = declaration; } ] ++ map template selected;
      }).config;
      skills = lib.mapAttrs' (key: lib.nameValuePair ".agents/skills/${key}/SKILL.md") cfg.skills;
      policies = lib.mapAttrs' (key: lib.nameValuePair "policies/${key}.md") cfg.policies;
      derived = skills // policies;
      conflict = key: value: cfg.files ? ${key} && cfg.files.${key} != value;
      manifest = cfg // {
        directories = lib.unique cfg.directories;
        files = cfg.files // derived;
      };
    in if lib.any (key: conflict key derived.${key}) (builtins.attrNames derived)
       then throw "Multiple owners of a managed file"
       else removeAttrs (validate manifest) [ "skills" "policies" "templates" ];
in { inherit resolve name safe; }
