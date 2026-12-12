{ lib }:
let
  inherit (lib) types mkOption;
  options = {
    directories = mkOption { type = types.listOf types.str; default = []; };
    files = mkOption { type = types.attrsOf types.str; default = {}; };
    skills = mkOption { type = types.attrsOf types.str; default = {}; };
    policies = mkOption { type = types.attrsOf types.str; default = {}; };
  };
  resolve = declaration:
    (lib.evalModules { modules = [ { inherit options; } { config = declaration; } ]; }).config;
in { inherit resolve; }
