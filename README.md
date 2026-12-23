# Kite Postmark plugin

[简体中文](README.zh-CN.md)

Manage Postmark sending domains from Kite. The plugin provides account and
domain reads, a paginated domain list, domain creation, DKIM and Return-Path
verification, and domain deletion.

## Connect Postmark

In Kite, enter the **Account API Token** of the account you want to connect (not
a server token). The account owner and account admins find it on the account's
API Tokens page. The plugin never receives the token: Kite adds it to each
request to `api.postmarkapp.com`.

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
