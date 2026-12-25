{
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { nixpkgs, ... }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" ];
      forAll = nixpkgs.lib.genAttrs systems;
    in
    {
      devShells = forAll (system:
        let
          pkgs = import nixpkgs { inherit system; };
          guiLibs = with pkgs; [
            libGL
            wayland
            libxkbcommon
            libx11
            libxcursor
            libxrandr
            libxinerama
            libxi
            libxext
            libxxf86vm
          ];
        in
        {
          default = pkgs.mkShell {
            packages = [ pkgs.go pkgs.gcc pkgs.pkg-config ] ++ guiLibs;
            CGO_ENABLED = "1";
            LD_LIBRARY_PATH = pkgs.lib.makeLibraryPath guiLibs;
          };
        });
    };
}
