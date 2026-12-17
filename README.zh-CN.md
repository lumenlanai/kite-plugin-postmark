# 云鸢 Postmark 插件

[English](README.md)

通过云鸢管理 Postmark 发信域名。插件支持查看账号和域名、分页列出域名、创建和删除域名，以及验证 DKIM 和退信地址。

## 连接 Postmark

使用目标账号的 Postmark Account API Token。令牌需有该账号发信域名的管理权限。在云鸢中将它填入 `token` 凭据。插件从 MCP 调用的元数据读取令牌，再通过 HTTPS 请求头 `X-Postmark-Account-Token` 将它发送到 `api.postmarkapp.com`。

## 构建与打包

使用 Go 1.26.12 或更新版本。打包还需要 Make、jq 和 zip。

- `make build` 在 `bin/server` 下生成 MCP stdio 程序。
- `go test ./...` 运行 stdio 契约测试和基于本地 Postmark 桩服务的测试。先执行 `make build`，让契约测试可以启动程序。
- `make package` 为 Linux、macOS 和 Windows 的 amd64 与 arm64 平台生成 ZIP。Windows 包运行 `bin/server.exe`。`any` 包含清单与许可证，供检查包内容时使用。
- `go run ./cmd/release build -dist dist` 生成未签名的发版元数据，并将 `plugin.json` 复制到 `dist/`。官方插件目录负责校验、签名并同步到包源站。

## 图标

本版在云鸢中显示插件首字。Postmark 标志的第三方集成使用许可尚未核实。
