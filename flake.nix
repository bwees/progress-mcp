{
  description = "Live progress bars in the chat for the background jobs of AI agents";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs =
    { self, nixpkgs }:
    let
      inherit (nixpkgs) lib;
      packages = lib.genAttrs [ "aarch64-darwin" "aarch64-linux" "x86_64-linux" ] (system: {
        default = nixpkgs.legacyPackages.${system}.callPackage ./nix/package.nix {
          version = self.shortRev or "dev";
        };
      });
    in
    {
      inherit packages;
      nixosModules.default = lib.modules.importApply ./nix/nixos.nix { inherit self; };
    };
}
