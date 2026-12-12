{ inputFile ? null, input ? builtins.readFile inputFile, libPath ? <nixpkgs/lib> }:
let spaces = import ./lib.nix { lib = import libPath; };
in spaces.resolve (builtins.fromJSON input)
