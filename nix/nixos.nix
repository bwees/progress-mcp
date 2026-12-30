{ self }:
{
  config,
  lib,
  pkgs,
  ...
}:

let
  cfg = config.services.progress-mcp;
in
{
  options.services.progress-mcp = {
    enable = lib.mkEnableOption "live progress cards for AI agents";

    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.default;
      defaultText = lib.literalExpression "progress-mcp";
      description = "The progress-mcp package.";
    };

    user = lib.mkOption {
      type = lib.types.str;
      description = "The user of the agents. The service reads their log files as this user.";
    };

    agentPort = lib.mkOption {
      type = lib.types.port;
      default = 8790;
      description = "Loopback port for MCP and hooks. Do not make it available to other machines.";
    };

    viewPort = lib.mkOption {
      type = lib.types.port;
      default = 8791;
      description = "Loopback port for the card streams.";
    };

    viewUrl = lib.mkOption {
      type = lib.types.str;
      default = "http://127.0.0.1:${toString cfg.viewPort}";
      defaultText = lib.literalExpression ''"http://127.0.0.1:''${toString viewPort}"'';
      example = "https://machine.tailnet.ts.net:8446";
      description = "Origin that browsers use for the card streams.";
    };
  };

  config = lib.mkIf cfg.enable {
    environment.systemPackages = [ cfg.package ];
    systemd.services.progress-mcp = {
      description = "Live progress cards for AI agents";
      wantedBy = [ "multi-user.target" ];
      serviceConfig = {
        ExecStart = lib.escapeShellArgs [
          (lib.getExe cfg.package)
          "-agent-addr=127.0.0.1:${toString cfg.agentPort}"
          "-view-addr=127.0.0.1:${toString cfg.viewPort}"
          "-view-url=${cfg.viewUrl}"
        ];
        User = cfg.user;
        StateDirectory = "progress-mcp";
        StateDirectoryMode = "0700";
        Restart = "always";
        RestartSec = 5;
        CapabilityBoundingSet = "";
        NoNewPrivileges = true;
        PrivateDevices = true;
        ProtectClock = true;
        ProtectControlGroups = true;
        ProtectHome = "read-only";
        ProtectKernelModules = true;
        ProtectKernelTunables = true;
        ProtectSystem = "strict";
        RestrictAddressFamilies = [
          "AF_INET"
          "AF_UNIX"
        ];
        RestrictNamespaces = true;
      };
    };
  };
}
