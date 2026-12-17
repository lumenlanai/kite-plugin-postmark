# Kite Postmark plugin

[简体中文](README.zh-CN.md)

Manage Postmark sending domains from Kite. The plugin provides account and
domain reads, a paginated domain list, domain creation, DKIM and Return-Path
verification, and domain deletion.

## Connect Postmark

Use a Postmark Account API Token with access to manage sending domains for
the account you want to connect. Set it as the `token` credential in Kite.
The plugin reads the credential from MCP call metadata and sends it over HTTPS
to `api.postmarkapp.com` in the `X-Postmark-Account-Token` header.

## Build and package

Use Go 1.26.12 or newer. Packaging also requires Make, jq, and zip.

- `make build` creates the local MCP stdio executable at `bin/server`.
- `go test ./...` runs the stdio contract and the tests with a local Postmark
  fixture. Run `make build` first so the contract can launch the executable.
- `make package` writes ZIPs for Linux, macOS, and Windows on amd64 and arm64.
  Each Windows ZIP launches `bin/server.exe`. The `any` ZIP contains the
  manifests and license for inspection.
- `go run ./cmd/release build -dist dist` writes the unsigned release metadata
  and copies `plugin.json` into `dist/`. The official plugin index verifies,
  signs, and publishes the release to the package origin.

## Icon

Kite displays the plugin's initial for this version. Permission to use the
Postmark logo in a third-party integration could not be verified.
