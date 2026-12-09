# LumoSpeak

浏览器里的低延迟开黑语音。小范围自用，追求连接质量、好看、好玩、好上手。

- 注册用户：自己的社区、频道、文字聊天、音效板、音乐机器人。
- 临时访客：拿到 **房间号 + 密码**（或一条链接）就能直接进语音，无需注册。
- 部署：一台 VPS 上执行 `docker compose up -d`，打开 `https://<VPS_IP>:7881` 即可使用；对外只需一个端口号 7881（TCP + UDP），之后可直接套 CDN 回源到 7881。镜像由 GitHub Actions 构建并推送到 GHCR。

## 文档

| 文档 | 内容 |
| --- | --- |
| [docs/01-architecture.md](docs/01-architecture.md) | 总体架构、技术选型、媒体链路与延迟预算 |
| [docs/02-product-spec.md](docs/02-product-spec.md) | 功能需求：账号、访客房间、语音、聊天、音效板、音乐 Bot |
| [docs/03-ui-design.md](docs/03-ui-design.md) | 界面布局、深色主题配色、组件映射、交互细节 |
| [docs/04-api-and-data.md](docs/04-api-and-data.md) | 数据模型、HTTP/WS 接口、LiveKit 令牌与权限 |
| [docs/05-deployment.md](docs/05-deployment.md) | docker compose、端口、域名、CDN 策略、CI/CD |
| [docs/06-roadmap.md](docs/06-roadmap.md) | 里程碑与验收标准 |
| [AGENTS.md](AGENTS.md) | 容器化开发约定（给协作者和 AI 助手） |

## 技术栈速览

| 层 | 选型 |
| --- | --- |
| 媒体转发 | LiveKit（WebRTC SFU，自托管） |
| 后端 | Go lumo-server（API + 内嵌前端 + `/rtc` 信令转发，SQLite） |
| 音乐 Bot | Go（LiveKit server SDK + ffmpeg） |
| 前端 | SvelteKit（SPA 模式）+ TypeScript + Tailwind + shadcn-svelte |
| 交付 | Docker Compose + GitHub Actions + GHCR |

## 快速部署

```bash
# 本机：把部署文件拷到 VPS 上的一个空目录
scp deploy/compose.yaml <vps>:lumospeak/compose.yaml
scp deploy/livekit.yaml.example <vps>:lumospeak/livekit.yaml
scp deploy/.env.example <vps>:lumospeak/.env

# VPS：镜像在 ghcr.io/alumos/lumospeak；仓库私有时镜像也是私有的，需要先登录一次
echo <PAT(read:packages)> | docker login ghcr.io -u Alumos --password-stdin
cd lumospeak && docker compose up -d
docker compose logs lumo-server | grep setup   # 取站长初始化令牌
```

然后打开 `https://<VPS_IP>:7881`，确认一次证书警告，填入令牌即可。安全组放行 7881/TCP 和 7881/UDP。

## 状态

M0（骨架）代码完成：同端口 HTTP/HTTPS、`/rtc` 转发、站长初始化、登录、空壳主界面、compose 与 CI。进度见 [docs/06-roadmap.md](docs/06-roadmap.md)。
