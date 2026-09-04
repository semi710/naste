{ lib, ... }:
let
  src = lib.cleanSourceWith {
    src = ../.;
    filter =
      path: _type:
      let
        baseName = baseNameOf path;
      in
      !(
        baseName == ".direnv"
        || baseName == ".git"
        || lib.hasPrefix "result" baseName
        || baseName == "tmp-data"
        || baseName == "test-data"
      );
  };
  version = "1.5.0";
  commonArgs = {
    inherit src version;
    vendorHash = null;
    ldflags = [
      "-s"
      "-w"
      "-X main.version=${version}"
    ];
  };
in
{
  perSystem =
    { pkgs, self', ... }:
    {
      packages = {
        default = self'.packages.naste;
        naste-server = pkgs.buildGoModule (
          commonArgs
          // {
            pname = "naste-server";
            subPackages = [ "." ];
            postInstall = ''
              mv $out/bin/nastebin $out/bin/naste-server
            '';
            meta.mainProgram = "naste-server";
          }
        );
        naste = pkgs.buildGoModule (
          commonArgs
          // {
            pname = "naste";
            subPackages = [ "cmd/naste" ];
            meta.mainProgram = "naste";
          }
        );
      };

      apps.naste.program = lib.getExe self'.packages.naste;

      apps.docs =
        let
          env = pkgs.python3.withPackages (
            ps: with ps; [
              mkdocs
              mkdocs-material
            ]
          );
        in
        {
          type = "app";
          program = "${env}/bin/mkdocs";
        };
    };
}
