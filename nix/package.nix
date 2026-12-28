{
  buildGoModule,
  go_1_27,
  lib,
  version,
}:

buildGoModule.override { go = go_1_27; } {
  pname = "progress-mcp";
  inherit version;
  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      ../go.mod
      ../go.sum
      ../main.go
      ../internal
    ];
  };
  vendorHash = "sha256-Iu3Pm6MVSVM9HaoLZ5b35jsuijpvWaELFcqsXTFPjJ8=";
  env.CGO_ENABLED = "0";
  ldflags = [ "-X main.version=${version}" ];
  __darwinAllowLocalNetworking = true;
  meta.mainProgram = "progress-mcp";
}
