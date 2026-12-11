# 05 · 部署

## 1. 目标形态

```
docker compose up -d
→ 浏览器打开 https://<VPS_IP>:7881 （自签名证书，确认一次即可）
→ 之后到云服务商套 CDN，回源到 <VPS_IP>:7881，用户改为访问 https://<域名>
```

- **不需要反向代理**：`lumo-server`（Go）本身就是唯一的 HTTP 入口，负责托管网页、提供 API 和 `/ws`，并把 `/rtc` 转发给 LiveKit。
- **只需要一个端口号 7881**：TCP 7881 给 `lumo-server`，UDP 7881 给 LiveKit 传语音。TCP 和 UDP 的端口空间互相独立，不会冲突。
- **语音始终按 IP 直连**：LiveKit 把 VPS 的公网 IP 告诉浏览器，语音包不经过 CDN。
- **机房和线路仍然是语音质量的第一要素。** 玩家在中国大陆、VPS 在海外时，优先选 CN2 GIA、CMI、9929 这类优化线路。
- 资源：2 vCPU / 2 GB 内存足够 20 人以内的语音加音乐 Bot。下行带宽约为 每路人声 40 kbps × 同时说话人数。

## 2. 端口

**对外只有一个端口号 7881：**

| 端口 | 协议 | 服务 | 谁可以访问 |
| --- | --- | --- | --- |
| 7881 | TCP | lumo-server：网页、`/api`、`/ws`、`/rtc` | 所有人；套 CDN 后只放行 CDN 回源 IP |
| 7881 | UDP | LiveKit：语音 | 所有人 |

其余通信（lumo-server ↔ LiveKit、lumo-server ↔ Bot）都在 compose 的内部网络里用服务名互访，**不占用宿主机的任何端口**，也不需要防火墙规则。云服务商的安全组只需要放行 7881/TCP 和 7881/UDP。

> TURN 中转默认关闭。只有遇到封 UDP 的网络时才考虑开启，开启后会多一个端口。

## 3. 首次启动

1. 在 VPS 上准备好 `compose.yaml`、`livekit.yaml` 和 `.env`（`.env` 只需填写 `GH_OWNER`，其余都有默认值）。
2. 执行 `docker compose up -d`。
3. 一次性初始化容器 `lumo-init` 发现 `./data` 为空，于是生成：
   - LiveKit 密钥文件 `data/livekit-keys.yaml`（权限 600）
   - 会话签名密钥
   - 自签名 TLS 证书 `data/tls/`
   - **站长初始化令牌**，输出到日志中
4. 浏览器打开 `https://<VPS_IP>:7881`，确认一次证书警告。
5. 页面会进入"初始化站点"。执行 `docker compose logs lumo-server | grep setup` 取出令牌，填入令牌并创建站长账号。
6. 完成。之后就可以生成邀请码、建房间和频道了。

**用 1Panel 部署：** 容器 → 编排 → 创建编排，粘贴 `deploy/compose.1panel.yaml` 全文。它和 `compose.yaml` 等价，区别只有三点：镜像名和版本直接写死；没有 `.env`，可选项以注释形式写在 `environment` 里；LiveKit 配置通过环境变量 `LIVEKIT_CONFIG` 传入（livekit-server 的 `--config-body`），不需要单独的 `livekit.yaml`。数据在编排目录下的 `./data`，曲库在 `./music`。升级时把三处镜像版本号（如 `v0.1.1`）改成新版本号后重新部署。

**语音连不上（先"连接中…"、十几秒后提示 UDP 7881 不通）时按顺序排查：** ① 用手机流量试，能连就是本机网络或浏览器插件（WebRTC 限制、代理）挡了 UDP；② 服务器上 `tcpdump -ni any udp port 7881` 看包到没到，没到就是云安全组没放行 UDP；③ `livekit` 日志里的公网 IP 不对时，把 `use_external_ip` 改成 `false` 并填 `node_ip`（只填 `node_ip` 会被 STUN 结果覆盖）。

> 如果用 `http://<VPS_IP>:7881` 访问，服务会自动跳转到 HTTPS。原因是**浏览器只在 HTTPS 页面里允许使用麦克风**，用 HTTP 打开时界面能看到，但没法说话。

## 4. 配置文件

实际文件在仓库 `deploy/` 目录（M0 已实现，键名已对照 LiveKit v1.13 源码核实）：

| 文件 | 说明 |
| --- | --- |
| [`deploy/compose.yaml`](../deploy/compose.yaml) | 生产部署：`lumo-init`（一次性）、`lumo-server`、`livekit`；日志轮转 3 × 10 MB；`lumo-server` 带健康检查 |
| [`deploy/livekit.yaml.example`](../deploy/livekit.yaml.example) | 复制为 `livekit.yaml` |
| [`deploy/.env.example`](../deploy/.env.example) | 复制为 `.env`；只有 `GH_OWNER`（GHCR 命名空间）是必填 |
| [`deploy/compose.dev.yaml`](../deploy/compose.dev.yaml) | 容器内开发环境，见 [AGENTS.md](../AGENTS.md) |

要点：

- `lumo-init` 只补齐缺失的文件（`data/livekit-keys.yaml`、`data/secret.key`、`data/tls/`），重复执行不会覆盖。站长初始化令牌 `data/setup-token` 由 `lumo-server` 在站点还没有站长时生成并打印到日志，初始化完成后自动删除。
- LiveKit 通过 `--key-file /data/livekit-keys.yaml` 读取密钥（YAML `lumo: <secret>`）。LiveKit 要求这个文件的 others 权限位为 0，`lumo init` 以 600 权限写出。LiveKit 官方镜像以 root 运行，可以读取。
- `rtc.tcp_port: 0` 关闭 ICE-TCP（LiveKit 只在 `tcp_port != 0` 时监听 TCP；默认值 7881 会与 lumo-server 冲突）。`rtc.udp_port: 7881` 启用单端口 UDP mux，不能同时设置 `port_range_start/end`，否则默认使用 50000–60000 端口段。
- LiveKit webhook 在 M1 启用（`livekit.yaml.example` 中已经写好，处于注释状态）。
- 音乐 Bot（`lumo-bot`，镜像 `lumospeak-bot`）：compose 里已包含，lumo-server 通过 `BOT_INTERNAL_URL: http://lumo-bot:8090` 转发指令；把歌放进部署目录的 `./music/`（只读挂载，支持子目录，不跟随符号链接）。不需要音乐时删掉 `lumo-bot` 服务和 `BOT_INTERNAL_URL` 一行即可。Bot 以 root 启动读取 0600 的密钥文件后立即降到 nobody，`./music` 需要对其他用户可读。
- 网易云点歌默认开启，不需要配置。会员歌曲需要在管理后台“音乐”页扫码登录网易云账号：登录信息由 lumo-server 写进 `data/netease-cookie.txt`（0600，和其他密钥一样不要提交、注意备份安全），Bot 启动时在降权前读取。可选环境变量（写在 `lumo-bot` 的 `environment` 里）：`NETEASE_QUALITY`（`standard|higher|exhigh|lossless|hires`，默认 `exhigh`，拿不到时自动降级）、`NETEASE=off`（关闭网易云）。Bot 需要能访问 `music.163.com`、`interfacepc.music.163.com` 和 `*.music.126.net`；服务器在海外时部分歌曲会被判为地区限制。
- 如果要把 7881 换成别的端口号，compose 的两处 `ports` 和 `rtc.udp_port` 要一起改。
- 不使用 host 网络：只转发一个 UDP 端口，Docker NAT 带来的额外开销只有微秒级，可以忽略。

## 5. 7881/TCP 同时支持 HTTP 和 HTTPS

lumo-server 在 7881 上接受连接后，先查看第一个字节：`0x16` 表示 TLS 握手，交给 HTTPS 处理；其他情况按普通 HTTP 处理。

| 来访方式 | 行为 |
| --- | --- |
| 浏览器 `https://IP:7881` | HTTPS（自签名证书或回源证书） |
| 浏览器 `http://IP:7881` | 308 跳转到 `https://` 同一地址 |
| `/api/hooks/*`（LiveKit webhook，容器内部调用） | 正常服务，不跳转；依靠签名校验防伪造 |
| `/api/healthz`（容器健康检查 `lumo healthcheck`） | 正常服务，不跳转 |
| CDN 以 HTTPS 回源 | 正常服务（**推荐**） |
| CDN 以 HTTP 回源（请求头带 `X-Forwarded-Proto: https`） | 正常服务，不跳转 |

证书来源按优先级：`LUMO_TLS_CERT` / `LUMO_TLS_KEY`（例如 CDN 控制台生成的回源证书）→ 首次启动生成的自签名证书。

## 6. 套 CDN

### 6.1 步骤

1. 在云服务商添加域名，开启代理，边缘证书由 CDN 签发和管理。
2. 回源地址填 `<VPS_IP>`，**回源端口填 7881**，回源协议选：
   - **HTTPS（推荐）**：CDN 和 VPS 之间是加密的。使用自签名证书时选"Full"（不校验证书）；在 CDN 控制台生成回源证书并配置 `LUMO_TLS_CERT` / `LUMO_TLS_KEY` 后，可以选"Full (strict)"。
   - HTTP：也能用，但 CDN 到 VPS 这一段的登录密码、会话 Cookie 和 LiveKit 令牌都是明文传输，不推荐。
3. 确认 CDN 已开启 WebSocket 支持。
4. 在 `.env` 中填写 `LUMO_TRUSTED_PROXIES`（CDN 回源 IP 段）和 `LUMO_CLIENT_IP_HEADER`，然后重启 lumo-server。
5. 把防火墙中 **7881/TCP 改为只放行 CDN 回源 IP 段**；**7881/UDP 保持对所有人开放**。
6. 用户改为访问 `https://<域名>`。前端会自动用当前域名连接 `/api`、`/ws` 和 `/rtc`，无需任何配置。

### 6.2 对语音的影响

- **通话中的延迟和音质：套不套 CDN 完全一样。** 语音包始终直连 `<VPS_IP>:7881/UDP`。
- 进房时信令多经过一跳，通常增加几十毫秒，只发生一次。CDN 节点偶尔重启会导致信令断开，LiveKit 会自动恢复，语音一般不会中断。
- 只有 UDP 一条媒体通道，没有 TCP 和 TURN 兜底：UDP 被封的网络（少数公司网、校园网）进不了语音，家庭宽带不受影响。

### 6.3 真实 IP

访客口令和登录的限流依赖真实客户端 IP：

1. lumo-server 只有在连接来自 `LUMO_TRUSTED_PROXIES` 中的 IP 时，才读取 `LUMO_CLIENT_IP_HEADER` 指定的请求头。
2. 其他来源一律使用 TCP 连接的对端地址，伪造的请求头会被忽略。
3. 不套 CDN 时，这两个变量留空即可。

### 6.4 需要知道的事实

- **CDN 不能隐藏 VPS 的 IP**：WebRTC 必须把公网 IP 告诉客户端。
- CDN 不能缓存 `/api`、`/ws`、`/rtc`（这些响应都带 `Cache-Control: no-store`）；`/_app/immutable/*` 带一年的强缓存，可以放心让 CDN 缓存。
- 使用中国大陆的 CDN 节点时，域名需要 ICP 备案；海外 CDN 在大陆表现不稳定，但只影响网页加载速度，不影响语音。
- 回源端口能否使用 7881 取决于 CDN 产品：国内主流 CDN 普遍支持自定义回源端口；Cloudflare 需要通过 Origin Rules 改写目标端口。

## 7. CI/CD（GitHub Actions）

| 工作流 | 触发条件 | 内容 |
| --- | --- | --- |
| `ci.yml` | PR、推送到 main | 前端 `pnpm lint && pnpm check && pnpm test`；Go 执行 `go vet`、`staticcheck`、`go test ./...` |
| `release.yml` | 推送到 main、`v*` 标签 | 用 buildx 构建 `linux/amd64,linux/arm64` 镜像，推送到 GHCR；标签为 `sha-<short>`、`latest`（main）和 `vX.Y.Z` |

| 镜像 | 构建方式 |
| --- | --- |
| `lumospeak` | Node 阶段构建 SvelteKit → Go 阶段用 `embed` 把静态文件编进二进制 → `gcr.io/distroless/static-debian13`（以 root 运行，以便写入 bind mount 的 `./data`）。同一个镜像同时提供 `server` 和 `init` 两个子命令 |
| `lumospeak-bot`（M4） | Go 静态编译，运行时基于 `debian:stable-slim` 并安装 ffmpeg |

## 8. 运维

```bash
# 升级（顺手删除不再使用的旧镜像，避免越积越多）
docker compose pull && docker compose up -d && docker image prune -f

# 手动备份一次（平时由 lumo-server 每天自动备份）
docker compose exec lumo-server lumo backup
```

- **长期运行不膨胀**：消息、图片、音效、会话、日志、备份都有上限或保留期限，除日志外都能在管理后台调整，规则见 [02-product-spec.md](02-product-spec.md#10-数据保留与存储上限)；清理由 lumo-server 自动完成，不需要配置 cron。
- 自动备份写入 `data/backups/`，默认保留最近 7 份，份数在管理后台的"存储"页调整。建议偶尔把整个 `./data` 复制到 VPS 之外的地方。
- `./data` 中包含数据库、密钥和证书，**不要提交到仓库**。
- 日志：`docker compose logs -f <服务名>`；已经按每个容器 3 × 10 MB 轮转。
- 健康检查：`/api/healthz`。
