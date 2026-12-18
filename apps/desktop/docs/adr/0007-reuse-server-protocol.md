# 0007 · 直接接入现有服务器协议，后端零改动

- 状态：提议
- 日期：2026-12-18
- 关联：ADR-0006；docs/04-api-and-data.md

## 背景

原生客户端需要与浏览器版共用同一台 lumo-server，同频道里浏览器用户与客户端用户要能互通。

## 决策

客户端完全按现有协议接入，**服务器不做任何改动**，协议唯一依据是 [docs/04-api-and-data.md](../../../../docs/04-api-and-data.md)。

已对照服务器代码核实（2026-12-18）：

| 环节 | 浏览器版 | 原生客户端 | 依据 |
| --- | --- | --- | --- |
| 会话 | `lumo_session` Cookie（`HttpOnly`、`Secure`、`SameSite=Lax`） | HTTP 客户端自带 Cookie 存储，照常收发。`SameSite` 只是浏览器的规则，对原生客户端无影响 | `internal/auth/auth.go` |
| CSRF | 双重提交：Cookie `lumo_csrf` 与请求头 `X-Lumo-CSRF` 一致 | `GET /api/session` 的响应体里带 `csrf` 字段，写请求带上同值请求头 | `auth.go` 的 `CSRF` 中间件与 `sessionResp` |
| `/ws` | 浏览器自动带 Origin，按同源校验 | 不发送 Origin 头；coder/websocket 在 Origin 为空时直接放行，鉴权仍靠 Cookie | `coder/websocket@v1.8.16` 的 `authenticateOrigin` |
| LiveKit 信令 | `wss://<站点>/rtc` 经 lumo-server 转发 | LiveKit Rust SDK 连同一地址 | lumo-server 按 `/rtc` 前缀整体转发 |
| 媒体 | UDP 7881 | 相同 | — |

客户端以 `User-Agent: LumoSpeak-Desktop/<版本> (Windows NT <版本>)` 标识自己，"登录设备"列表里可区分。

## 备选方案

| 方案 | 否决原因 |
| --- | --- |
| 为客户端新增一套令牌鉴权接口（Bearer token） | 要改后端，且与现有 CSRF / 会话管理重复；Cookie 方案已经可用 |
| 客户端经过本地代理复用网页 | 等于回到嵌入浏览器 |

## 后果

- 正面：后端零改动；浏览器与客户端用户在同一频道里完全互通；服务器升级只要不破坏协议，客户端无需同步发布。
- 负面：
  - 协议变更必须同时考虑两种客户端。规则：`docs/04` 中任何接口、事件、data topic、参与者属性的变更都要在 PR 里标注"影响客户端"，并在 CI 中运行客户端的协议契约测试（05 §1）。
  - 客户端要自己保存会话 Cookie，必须加密存储（07 §3）。
  - `/ws` 依赖"无 Origin 即放行"的库默认行为；若将来服务器收紧 Origin 校验，需要为客户端留出例外。

## 验证方式

D0：原生原型完成登录 → 拿 csrf → 写请求 → 连 `/ws` 收到 `voice.state` → 用 `rtc-token` 进 LiveKit 房间。
