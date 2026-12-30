---
name: postmark
description: Manage Postmark sending domains and verify DKIM and return-path records through the Postmark plugin.
---

# Postmark sending domains

Tools exposed with the `postmark_` single-underscore prefix:
`postmark_get_account`, `postmark_list_resources`, `postmark_get_domain`,
`postmark_create_domain`, `postmark_verify_dkim`,
`postmark_verify_return_path`, `postmark_delete_domain`.

Below, the short tool names are used. When calling a tool, use the full name
shown in the current tool list: the open-source core uses the single-underscore
`postmark_` prefix (for example `postmark_get_account`), while the ecosystem
unified gateway may show the same tools with a double-underscore `postmark__`
prefix (for example `postmark__get_account`).

## 中文

先读后写：创建或删除域名前，先用 `get_domain` 或 `list_resources` 查清目标域名。

- `get_account`：查看账号下的发信域名概况。
- `list_resources`：查看发信域名列表。`kind` 可以省略、留空或填 `mail_domain`；分页时把上一页返回的 `next` 作为 `cursor` 传入。
- `get_domain`：按 `domainId` 查看单个发信域名及验证状态。
- `create_domain`：创建发信域名。创建后，按返回结果配置 DKIM 与 Return-Path 的 DNS 记录，再用 `verify_dkim`、`verify_return_path` 分别验证。
- `verify_dkim`、`verify_return_path`：仅接收 `domainId`，触发对应 DNS 记录校验（非破坏性写操作）。
- `delete_domain`：删除发信域名。调用前会先预览待删域名，必须由用户本人确认后才会删除。

## English

Read before you write: look up the target domain with `get_domain` or
`list_resources` before creating or deleting it.

- `get_account`: view the sending domains summary for the account.
- `list_resources`: list sending domains. `kind` may be omitted, empty, or
  `mail_domain`; pass the previous page's `next` value as `cursor` to paginate.
- `get_domain`: view one sending domain and its verification state by
  `domainId`.
- `create_domain`: create a sending domain. Then configure the returned DKIM
  and Return-Path DNS records and verify them separately with `verify_dkim` and
  `verify_return_path`.
- `verify_dkim`, `verify_return_path`: accept only `domainId` and trigger the
  matching non-destructive DNS verification.
- `delete_domain`: delete a sending domain. It first previews the domain to be
  deleted, and requires the user's own confirmation before deleting.
