<div align="center">

# LumoSpeak

**浏览器里的低延迟开黑语音**

自托管 · 单端口 · 一条 `docker compose up`

[![CI](https://github.com/Alumos/LumoSpeak/actions/workflows/ci.yml/badge.svg)](https://github.com/Alumos/LumoSpeak/actions/workflows/ci.yml)
[![Release](https://github.com/Alumos/LumoSpeak/actions/workflows/release.yml/badge.svg)](https://github.com/Alumos/LumoSpeak/actions/workflows/release.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-7F77DD.svg)](LICENSE)
[![Image](https://img.shields.io/badge/ghcr.io-alumos%2Flumospeak-1D9E75?logo=docker&logoColor=white)](https://github.com/Alumos/LumoSpeak/pkgs/container/lumospeak)

[English](README.md) · **简体中文**

</div>

---

LumoSpeak 是一个面向游戏开黑和朋友小圈子的自托管语音平台。媒体转发交给成熟的 WebRTC SFU（[LiveKit](https://livekit.io)），网页、API 和信令转发由一个 Go 程序统一提供。整套服务部署在一台 VPS 上，对外只占用**一个端口号**。

> [!NOTE]
> 当前版本 v0.4.3：计划中的功能（M0–M5、M7 改版）已全部实现，另有 RNNoise 降噪、音乐机器人支持网易云、毛玻璃界面与房间壁纸；v0.4.3 修复经 CDN 时断线后被拦截或限流就不再重进、必须刷新的问题。等待服务器上验收。进度见[路线图](#路线图)。

## 特性

- **为延迟而设计**：Opus + DTX + RED 冗余编码，语音经单个 UDP 端口直连 VPS，默认不绕行 TURN。目标是同区域口到耳延迟低于 120 ms。
- **压住键盘声**：RNNoise 降噪在浏览器里运行（服务器零开销），语音激活要听到人声才开麦，敲键盘、点鼠标不会把声音发出去。
- **壁纸与毛玻璃**：每个房间一张壁纸，面板是毛玻璃；每个人都能自己调模糊和不透明度，站长设置默认值和壁纸来源（也可以关掉）。手机上同样好用。
- **单端口、无需反向代理**：`7881/tcp` 承载网页、API、WebSocket 和 LiveKit 信令，同一端口自动识别 HTTP 和 HTTPS；`7881/udp` 承载语音。
- **可以套 CDN**：CDN 只回源到 `7881/tcp`，语音始终走 UDP 直连，通话质量不受影响。
- **访客免注册**（M2）：给语音频道生成一个口令（可加密码）或一条链接，朋友 20 秒内就能开口说话。
- **管理后台**（M7）：`/admin` 管理用户、房间与频道、访客口令和站点设置；能看到谁在语音里、延迟和 IP，可以移出、拖动换频道。
- **好玩**（M4）：音效板、带自动闪避的音乐机器人（网易云搜索 / 链接 / 歌单、扫码登录，本地曲库，直链）、飘屏表情。
- **存储有上限**：每一类会增长的数据都有保留期限或上限，可以在管理后台调整，`data/` 目录不会随运行年限无限膨胀。
- **轻量**：SQLite，不需要 Redis 和 Postgres；distroless 镜像约 15 MB，支持 amd64 和 arm64。

## 快速部署

准备一台装有 Docker Compose v2 的 Linux VPS，并在防火墙或安全组中放行 `7881/tcp` 和 `7881/udp`。

```bash
mkdir lumospeak && cd lumospeak
curl -fsSL https://raw.githubusercontent.com/Alumos/LumoSpeak/main/deploy/compose.yaml -o compose.yaml
curl -fsSL https://raw.githubusercontent.com/Alumos/LumoSpeak/main/deploy/livekit.yaml.example -o livekit.yaml
curl -fsSL https://raw.githubusercontent.com/Alumos/LumoSpeak/main/deploy/.env.example -o .env
docker compose up -d
docker compose logs lumo-server | grep setup_token
```

浏览器打开 `https://<VPS_IP>:7881`，确认一次自签名证书警告，填入初始化令牌并创建站长账号即可。用 `http://` 访问会自动跳转到 HTTPS，因为浏览器只在安全上下文中允许使用麦克风。

### 1Panel

容器 → 编排 → 创建编排，把 [`deploy/compose.1panel.yaml`](deploy/compose.1panel.yaml) 的全部内容粘贴进去即可，不需要 `.env` 和 `livekit.yaml`。站长初始化令牌在 `lumo-server` 容器日志里搜索 `setup_token`。

### 升级

```bash
docker compose pull && docker compose up -d && docker image prune -f
```

## 配置

除 `GH_OWNER` 外全部可选，`.env.example` 已经填好了 `GH_OWNER`。

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `TAG` | `latest` | 镜像标签：`latest`、`sha-<short>` 或 `vX.Y.Z` |
| `LIVEKIT_TAG` | `v1.13.11` | 固定的 LiveKit 版本 |
| `LUMO_PUBLIC_HOSTS` | — | 额外写入自签名证书的 IP 和域名 |
| `LUMO_TLS_CERT` / `LUMO_TLS_KEY` | — | 使用自己的证书，例如 CDN 回源证书 |
| `LUMO_TRUSTED_PROXIES` | — | CDN 回源 IP 段，只信任来自这些地址的真实 IP 请求头 |
| `LUMO_CLIENT_IP_HEADER` | — | 例如 `CF-Connecting-IP` |

套 CDN 的步骤见[部署文档](docs/05-deployment.md#6-套-cdn)。

## 架构

```
浏览器 ──HTTPS/WSS──(CDN?)──► :7881/tcp  lumo-server (Go)
                               ├─ /          内嵌的 SvelteKit SPA
                               ├─ /api, /ws  API 与实时事件
                               └─ /rtc  ───► LiveKit 信令（compose 内部网络）
浏览器 ══UDP（直连）═════════► :7881/udp  LiveKit SFU
```

| 层 | 选型 |
| --- | --- |
| 媒体 | LiveKit（自托管 WebRTC SFU） |
| 服务端 | Go：`net/http`、SQLite（`modernc.org/sqlite`）、goose、sqlc |
| 前端 | SvelteKit（SPA）、Svelte 5、TypeScript、Tailwind CSS、shadcn-svelte |
| 交付 | Docker Compose、GitHub Actions、GHCR |

设计文档位于 [`docs/`](docs/)：[架构](docs/01-architecture.md)、[产品需求](docs/02-product-spec.md)、[界面](docs/03-ui-design.md)、[接口与数据](docs/04-api-and-data.md)、[部署](docs/05-deployment.md)、[路线图](docs/06-roadmap.md)。

## 开发

所有工具链都在容器里运行，本机不需要安装 Node.js 或 Go。

```bash
docker compose -f deploy/compose.dev.yaml up -d        # 后端 + LiveKit + Vite
# 浏览器打开 http://localhost:5173
docker compose -f deploy/compose.dev.yaml run --rm go-dev make go-check
```

如果本机已经装有 Go 1.27 和 Node.js 24+，可以用 `scripts/hostenv.sh make check` 运行同样的检查，所有缓存都会留在仓库的 `.cache/` 里。开发约定见 [AGENTS.md](AGENTS.md)。

## 路线图

| 里程碑 | 内容 | 状态 |
| --- | --- | --- |
| M0 · 骨架 | 单端口服务、站长初始化、compose、CI/CD | ✅ 完成 |
| M1 · 能说话 | 社区、语音频道、试音页、说话光环 | ✅ 代码完成（待 VPS 实测通话） |
| M2 · 访客直连 | 房间口令、访客链接、限流 | ✅ 代码完成（待 VPS 实测通话） |
| M3 · 好用 | 文字聊天、独立音量、网络统计、设置、数据保留 | ✅ 代码完成（待 VPS 实测通话） |
| M4 · 好玩 | 音效板、带闪避的音乐机器人 | ✅ 代码完成（待 VPS 实测通话） |
| M5 · 进阶 | 聊天图片、屏幕共享、30 秒回放、空间音频 | ✅ 代码完成（待 VPS 实测通话） |
| M6 · 桌面版 | 全原生 Windows 客户端（Rust）：低内存、低延迟、全局按键说话、托盘、迷你窗 | 2026-12-18 重新提出，立项评审中，见 [apps/desktop](apps/desktop/) |
| M7 · 改版 | 房间栏与频道分组、临时频道、头像与房间图标、管理后台、回声测试、快速切频道 | ✅ 代码完成（待 VPS 实测通话） |

## 参与贡献

欢迎提交 Issue 和 Pull Request。提交 PR 前请先运行 `make check`（或在容器里运行同样的命令），改动请与 `docs/` 中的设计文档保持一致。

## 许可证

[MIT](LICENSE) © 2026 Alumos
