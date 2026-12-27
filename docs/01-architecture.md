# 01 · 架构

## 1. 设计原则

1. **媒体面交给成熟的 SFU，自研精力花在控制面和体验上。** SFU 只转发数据包、不转码，单个包在服务器内的停留时间不到 1 ms。语音延迟主要由网络路径、抖动缓冲和编码参数决定，跟后端用什么语言关系不大。
2. **一个端口号、零反代；语音永远按 IP 直连。** TCP 7881 由 lumo-server 独占（网页、API、`/ws`、LiveKit 信令 `/rtc`），UDP 7881 由 LiveKit 传语音。compose 启动后访问 `https://<VPS_IP>:7881` 即可使用，之后可以套 CDN 回源到 7881；语音包不经过 CDN（见 [05-deployment.md](05-deployment.md#6-套-cdn)）。
3. **单机、少依赖。** 不用 Redis，不用 Postgres，不用消息队列。SQLite 加进程内状态足以支撑几十人的规模。
4. **易用优先。** 任何功能都不应该让第一次来的访客需要看说明。

## 2. 总体结构

```
                         ┌──────────────────────── VPS ────────────────────────┐
浏览器 ─HTTPS/WSS─(CDN?)─►│ :7881/TCP  lumo-server (Go)                         │
                         │  ├─ /            静态前端（embed 进二进制）          │
                         │  ├─ /api/*       API                                 │
                         │  ├─ /ws          聊天、在线状态 (WebSocket)          │
                         │  └─ /rtc         ─► LiveKit 信令（compose 内部网络） │
                         │                                                     │
浏览器 ══UDP══(按 IP 直连)═►│ :7881/UDP  LiveKit 语音媒体（单端口复用）           │
                         │                                                     │
                         │ lumo-server ◄── webhook ── LiveKit                  │
                         │ lumo-server ──  RoomService API ──► LiveKit         │
                         │ lumo-bot ──  作为参与者加入房间 ──► LiveKit         │
                         │ lumo-server ──  内部 HTTP 指令 ──► lumo-bot         │
                         │ SQLite、密钥、证书 (volume: ./data)                 │
                         └─────────────────────────────────────────────────────┘
```

## 3. 组件职责

| 组件 | 职责 | 不负责 |
| --- | --- | --- |
| **LiveKit** | WebRTC 信令、SFU 转发、拥塞控制、TURN、说话者检测 | 账号、权限判定、持久化 |
| **lumo-server** | 唯一 HTTP 入口：托管前端、HTTP/HTTPS 同端口识别、TLS（自签名或回源证书）、转发 `/rtc` 信令；注册登录、会话、社区/频道、访客房间、签发 LiveKit 令牌、文字聊天、在线状态推送、音效板文件、Bot 指令转发 | 转发任何音视频 |
| **lumo-bot** | 以 `bot:dj` 身份进入房间，解码音源并发布立体声 Opus 轨道，维护播放队列；音源为本地曲库、直链和网易云（直接调用网易云接口：搜索、取播放地址、歌单、歌词、扫码登录） | 混音（客户端各自处理音量和闪避）；保存网易云登录信息（由 lumo-server 写入数据目录） |
| **web** | 全部界面、设备管理、音频处理（降噪、语音激活、音量、闪避）、音效板本地播放、30 秒回放 | — |

## 4. 技术选型与理由

### 4.1 媒体：LiveKit（自托管）

- 用 Go 编写（基于 Pion），单个二进制，Docker 部署方便。
- 开黑相关能力开箱即用：**Opus**、**DTX**（静音时几乎零带宽）、**RED 冗余编码**（丢包时语音不断续）、自适应码率、说话者检测、单端口 UDP 复用、内置 TURN。
- 有官方 JS 客户端 SDK 和 Go server SDK，Bot 和 API 都可以直接使用。
- 备选方案：Rust（str0m）或 mediasoup 自研 SFU。对小团队来说收益很小，工作量却大很多，因此不采用。前端把 LiveKit 封装在 `lib/rtc/` 一层里，将来要换实现时只需改这一层。

### 4.2 后端：Go

- 和 LiveKit server SDK 是同一种语言，API 与 Bot 可以共享代码和工具链。
- 镜像小（distroless 加静态二进制，大约 15 MB），编译快。
- 依赖控制在最少：
  - 路由：`net/http`（Go 1.22+ 的模式路由）
  - SQLite：`modernc.org/sqlite`（纯 Go，无需 cgo），查询代码用 `sqlc` 生成
  - WebSocket：`github.com/coder/websocket`
  - 密码哈希：`golang.org/x/crypto/argon2`（argon2id）
  - LiveKit：`github.com/livekit/server-sdk-go`、`github.com/livekit/protocol`
  - 迁移：`goose`（SQL 文件内嵌进二进制）
  - `/rtc` 转发：`net/http/httputil.ReverseProxy`（原生支持 WebSocket 升级）

### 4.3 前端：SvelteKit SPA

- Svelte 5 的 runes 提供细粒度响应式，没有虚拟 DOM。几十个电平指示每帧刷新也不会触发整树重渲染。
- `adapter-static` 加 `ssr = false`，构建产物是纯静态文件，通过 `embed` 编进 lumo-server 二进制，部署时只有一个镜像；带哈希的资源可以被 CDN 长期缓存。
- UI 层用 **shadcn-svelte**（底座是 Bits UI，组件源码拷入仓库）、**Tailwind**、**Lucide** 图标。
- 实时语音相关的小部件（说话光环、电平条、信号格）自研，用 CSS 变量加 `requestAnimationFrame` 驱动，不经过组件状态。
- 音频处理放在 **AudioWorklet** 中（`lumo-gate`）。降噪默认用 RNNoise：直接实例化 `@jitsi/rnnoise-wasm` 0.2.1 里的 `rnnoise.wasm`（112 KB，锁定精确版本，只在选了“增强”时才下载），不用它的 emscripten 胶水代码，因为那段代码在音频线程里跑不起来。RNNoise 每帧输出的人声概率同时用来驱动语音激活门限。选 RNNoise 时关闭浏览器自带降噪，回声消除和自动增益保留。降噪全部在客户端完成，服务器没有额外开销。

## 5. 媒体链路与延迟预算

目标：国内同区域口到耳延迟 **< 120 ms**，跨区域 **< 200 ms**。

| 环节 | 典型值 | 优化手段 |
| --- | --- | --- |
| 采集 + 浏览器处理 | 10–20 ms | 关闭不必要的处理链 |
| RNNoise 降噪 | 19.3 ms | 模型固有 1 帧（10 ms）加对齐 128 样本渲染量子的最小缓冲 448 样本（9.3 ms）；选“基础”或“关闭”时为 0 |
| Opus 编码帧 | 20 ms | 浏览器默认值，不强改 |
| 上行网络 | RTT/2 | **VPS 机房和线路是最大变量** |
| SFU 转发 | < 1 ms | — |
| 下行网络 | RTT/2 | 同上 |
| 抖动缓冲 | 20–80 ms | 浏览器自适应；RED 降低丢包后的缓冲膨胀 |
| 播放 | 10–20 ms | — |

### 编码参数（默认值）

| 轨道 | 声道 | 码率 | DTX | RED |
| --- | --- | --- | --- | --- |
| 人声（标准） | 单声道 | 32 kbps | 开 | 开 |
| 人声（高清） | 单声道 | 48 kbps | 开 | 开 |
| 音乐 Bot | 立体声 | 128 kbps | 关 | 开 |
| 屏幕共享 | 视频 simulcast（3 层） | 自适应 | — | — |

### 传输优先级

默认只有 **UDP 7881 直连** 一条媒体通道：TCP 7881 让给了 lumo-server，TURN 默认关闭。家庭宽带基本都能走 UDP；少数封 UDP 的网络会进不了语音，需要时可以单独开启 TURN（见部署文档的端口表）。

## 6. 状态归属

| 状态 | 真实来源 | 说明 |
| --- | --- | --- |
| 账号、社区、频道、消息、访客房间 | SQLite | 持久化 |
| 谁在哪个语音房间 | LiveKit → webhook → lumo-server 内存 | API 重启后通过 `ListParticipants` 重建 |
| 谁正在说话、麦克风状态 | LiveKit 房间内事件 | 只在已进入房间的客户端可见 |
| 频道列表里的语音成员 | lumo-server 通过 `/ws` 推送 | 未进房间也能看到谁在 |
| 播放队列 | lumo-bot 内存 | 重启后清空（可接受） |
| 个人偏好（音量、设备、按键） | 浏览器 localStorage | 不上传 |

## 7. 仓库结构

```
LumoSpeak/
├─ apps/web/                 SvelteKit 前端
│  └─ src/lib/{rtc,audio,stores,components,api}/
├─ services/server/          Go：API + 前端托管 + /rtc 转发
│  ├─ cmd/lumo/
│  └─ internal/{auth,bootstrap,config,httpx,lk,ratelimit,store,webui,…}/
├─ services/bot/             Go 音乐机器人（M4）
│  ├─ cmd/lumo-bot/
│  └─ internal/{dj,ncm}/      dj：房间、队列、推流；ncm：网易云客户端
├─ deploy/
│  ├─ compose.yaml
│  ├─ compose.dev.yaml
│  ├─ livekit.yaml.example
│  └─ .env.example
├─ docs/
├─ .github/workflows/        ci.yml、release.yml
├─ scripts/hostenv.sh        宿主机运行工具链时把缓存限制在 .cache/
├─ Dockerfile                lumospeak 镜像
├─ Makefile                  web / server / check 等统一入口
├─ go.work
└─ AGENTS.md
```
