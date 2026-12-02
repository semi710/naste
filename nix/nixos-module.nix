{
  config,
  lib,
  pkgs,
  ...
}:
{
  options.services.naste-server = {
    enable = lib.mkEnableOption "naste paste service";

    package = lib.mkOption {
      type = lib.types.package;
      description = "naste-server package";
    };

    port = lib.mkOption {
      type = lib.types.port;
      default = 8080;
      description = "HTTP listen port";
    };

    dataDir = lib.mkOption {
      type = lib.types.path;
      default = "/var/lib/naste-server/data";
      description = "Storage directory for pastes";
    };

    maxPasteSize = lib.mkOption {
      type = lib.types.ints.positive;
      default = 10 * 1024 * 1024;
      description = "Maximum paste size in bytes (default: 10 MB)";
    };

    storageLimit = lib.mkOption {
      type = lib.types.nullOr lib.types.ints.positive;
      default = null;
      description = "Total storage budget in bytes; when exceeded, oldest pastes are evicted (null = unlimited)";
    };

    openFirewall = lib.mkOption {
      type = lib.types.bool;
      default = false;
      description = "Open firewall for the configured port";
    };

    private = {
      user = lib.mkOption {
        type = lib.types.str;
        default = "";
        description = "Username for private pastes (empty = public only)";
      };

      userFile = lib.mkOption {
        type = lib.types.nullOr lib.types.path;
        default = null;
        description = "File containing the username (overrides private.user)";
      };

      pass = lib.mkOption {
        type = lib.types.str;
        default = "";
        description = "Password for private pastes";
      };

      passFile = lib.mkOption {
        type = lib.types.nullOr lib.types.path;
        default = null;
        description = "File containing the password (overrides private.pass)";
      };
    };
  };

  options.programs.naste-client = {
    enable = lib.mkEnableOption "naste CLI client";

    package = lib.mkOption {
      type = lib.types.package;
      description = "naste CLI client package";
    };

    endpoint = lib.mkOption {
      type = lib.types.str;
      description = "Paste server endpoint URL (e.g. http://localhost:8080 or https://paste.semi.sh)";
    };

    private = {
      user = lib.mkOption {
        type = lib.types.str;
        default = "";
        description = "Username for private pastes (empty = public only)";
      };

      userFile = lib.mkOption {
        type = lib.types.nullOr lib.types.path;
        default = null;
        description = "File containing the username (overrides private.user)";
      };

      pass = lib.mkOption {
        type = lib.types.str;
        default = "";
        description = "Password for private pastes";
      };

      passFile = lib.mkOption {
        type = lib.types.nullOr lib.types.path;
        default = null;
        description = "File containing the password (overrides private.pass)";
      };
    };
  };

  config =
    let
      cfg = config.services.naste-server;
      clientCfg = config.programs.naste-client;
    in
    lib.mkMerge [
      (lib.mkIf cfg.enable {
        users.users.naste = {
          isSystemUser = true;
          group = "naste";
          home = cfg.dataDir;
          createHome = true;
        };
        users.groups.naste = { };

        systemd.services.naste-server = {
          description = "naste paste service";
          wantedBy = [ "multi-user.target" ];
          after = [ "network.target" ];

          serviceConfig = {
            Type = "simple";
            User = "naste";
            Group = "naste";
            ExecStart = lib.getExe' cfg.package "naste-server";
            Environment = [
              "NASTE_PORT=${toString cfg.port}"
              "NASTE_DATA_DIR=${cfg.dataDir}"
              "NASTE_MAX_PASTE_SIZE=${toString cfg.maxPasteSize}"
            ]
            ++ lib.optional (cfg.storageLimit != null) "NASTE_STORAGE_LIMIT=${toString cfg.storageLimit}"
            ++ lib.optional (
              cfg.private.user != "" && cfg.private.userFile == null
            ) "NASTE_PRIVATE_USER=${cfg.private.user}"
            ++ lib.optional (
              cfg.private.pass != "" && cfg.private.passFile == null
            ) "NASTE_PRIVATE_PASS=${cfg.private.pass}"
            ++ lib.optional (cfg.private.userFile != null) "NASTE_PRIVATE_USER_FILE=${cfg.private.userFile}"
            ++ lib.optional (cfg.private.passFile != null) "NASTE_PRIVATE_PASS_FILE=${cfg.private.passFile}";
            Restart = "on-failure";
            RestartSec = 5;
            NoNewPrivileges = true;
            ProtectHome = true;
            PrivateTmp = true;
            StateDirectory = "naste-server";
            ReadWritePaths = [ cfg.dataDir ];
          };
        };

        networking.firewall.allowedTCPPorts = lib.optional cfg.openFirewall cfg.port;
      })

      (lib.mkIf clientCfg.enable {
        environment.systemPackages = [ clientCfg.package ];
        environment.variables.NASTE_ENDPOINT = clientCfg.endpoint;
      })

      (lib.mkIf (clientCfg.enable && clientCfg.private.user != "") {
        environment.variables.NASTE_USER = clientCfg.private.user;
      })

      (lib.mkIf (clientCfg.enable && clientCfg.private.userFile != null) {
        environment.variables.NASTE_USER_FILE = clientCfg.private.userFile;
      })

      (lib.mkIf (clientCfg.enable && clientCfg.private.pass != "") {
        environment.variables.NASTE_PASS = clientCfg.private.pass;
      })

      (lib.mkIf (clientCfg.enable && clientCfg.private.passFile != null) {
        environment.variables.NASTE_PASS_FILE = clientCfg.private.passFile;
      })

      {
        assertions = [
          {
            assertion = clientCfg.enable -> clientCfg.endpoint != "";
            message = "programs.naste-client.endpoint must be set when programs.naste-client.enable is true";
          }
        ];
      }
    ];
}
