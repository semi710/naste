{ lib, ... }:
{
  perSystem =
    { pkgs, self', ... }:
    {
      packages.dockerImage =
        let
          binary = self'.packages.naste-server;
        in
        pkgs.dockerTools.buildLayeredImage {
          name = "ghcr.io/semi710/naste-server";
          tag = "latest";
          config = {
            Cmd = [ (lib.getExe' binary "naste-server") ];
            ExposedPorts = {
              "8080/tcp" = { };
            };
            Env = [
              "NASTE_PORT=8080"
              "NASTE_DATA_DIR=/data/paste"
            ];
            User = "1000";
            WorkingDir = "/data/paste";
            Volumes = {
              "/data/paste" = { };
            };
          };
          enableFakechroot = true;
          fakeRootCommands = ''
            mkdir -p data/paste/public data/paste/private data/paste/metadata/public data/paste/metadata/private
            chown -R 1000:1000 data/paste
          '';
        };
    };
}
