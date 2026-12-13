{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.services.fyom;
  settingsFormat = pkgs.formats.yaml { };
  configFile = settingsFormat.generate "fyom-config.yml" cfg.settings;
in
{
  options.services.fyom = {
    enable = lib.mkEnableOption "Fyom media library server";

    package = lib.mkPackageOption pkgs "fyom" { };

    openFirewall = lib.mkOption {
      type = lib.types.bool;
      default = false;
      description = "Open the firewall port for Fyom.";
    };

    dataDir = lib.mkOption {
      type = lib.types.str;
      default = "/var/lib/fyom";
      description = "Data directory for the SQLite database and generated config.";
    };

    settings = lib.mkOption {
      type = settingsFormat.type;
      default = { };
      description = ''
        Fyom configuration in YAML format, written to {dataDir}/fyom.yaml
        at service start. See configs/fyom.yaml in the repository for all
        options; environment variables (FYOM_*) override file values.
      '';
      example = lib.literalExpression ''
        {
          server = {
            host = "0.0.0.0";
            port = 27402;
          };
          auth.jwt_secret = "your-secret-key";
        }
      '';
    };

    environment = lib.mkOption {
      type = lib.types.attrsOf lib.types.str;
      default = { };
      description = "Environment variables to pass to the Fyom service.";
      example = lib.literalExpression ''
        {
          FYOM_AUTH_JWT_SECRET = "your-secret-key";
          FYOM_LOG_LEVEL = "info";
        }
      '';
    };

    environmentFile = lib.mkOption {
      type = lib.types.nullOr lib.types.path;
      default = null;
      description = ''
        Path to a file containing environment variables in KEY=VALUE format.
        Useful for passing secrets without putting them in the Nix store.
      '';
      example = "/run/secrets/fyom.env";
    };
  };

  config = lib.mkIf cfg.enable {
    services.fyom.settings = lib.mkDefault {
      server = {
        host = "0.0.0.0";
        port = 27402;
      };
      database.db_path = "${cfg.dataDir}/fyom.db";
    };

    systemd.services.fyom = {
      description = "Fyom media library server";
      wantedBy = [ "multi-user.target" ];
      after = [ "network.target" ];
      serviceConfig = {
        Type = "simple";
        User = "fyom";
        Group = "fyom";
        Environment = lib.mapAttrsToList (k: v: "${k}=${v}") cfg.environment;
        EnvironmentFile = lib.mkIf (cfg.environmentFile != null) cfg.environmentFile;
        # The server discovers ./fyom.yaml in its working directory.
        ExecStartPre = "${pkgs.coreutils}/bin/cp ${configFile} ${cfg.dataDir}/fyom.yaml";
        ExecStart = lib.getExe cfg.package;
        Restart = "on-failure";
        RestartSec = "5s";
        StateDirectory = "fyom";
        RuntimeDirectory = "fyom";
        WorkingDirectory = cfg.dataDir;
      };
    };

    networking.firewall.allowedTCPPorts = lib.mkIf cfg.openFirewall [
      cfg.settings.server.port
    ];

    users.users.fyom = {
      isSystemUser = true;
      group = "fyom";
      home = cfg.dataDir;
      description = "Fyom service user";
    };

    users.groups.fyom = { };
  };
}
