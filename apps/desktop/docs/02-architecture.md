# 02 · 架构设计

> 版本 0.2 · 2026-12-18：按全原生方案（ADR-0006）重写。依据 ADR-0003、0006～0011（均为"提议"）。SDK 与库的 API 名称已对照当日版本源码核实；标 `UNCONFIRMED` 的在 D0 确认。

## 1. 总览

```
┌───────────────────────────────── lumospeak.exe（单进程）─────────────────────────────────┐
│                                                                                          │
│  界面层（ADR-0010）   主窗口 · 迷你窗 · 悬浮层 · 托盘                                       │
│        │  ▲ 状态快照（只读）                                                               │
│        ▼  │ 意图（Intent）                                                                │
│  核心层 lumo-core     状态仓库 + 归约器 + 副作用调度                                         │
│        │                                                                                 │
│  ┌─────┴──────┬──────────────┬───────────────┬───────────────┬─────────────┐             │
│  │ lumo-client │ lumo-rtc     │ lumo-audio    │ lumo-input    │ lumo-win     │             │
│  │ HTTP + /ws  │ LiveKit SDK  │ WASAPI + DSP  │ Raw Input     │ DPAPI、Mica、 │             │
│  │ 会话 / csrf │ 房间生命周期  │ 降噪 / 混音    │ 按键状态机    │ 单实例、自启  │             │
│  └─────┬──────┴──────┬───────┴───────────────┴───────────────┴─────────────┘             │
└────────┼─────────────┼───────────────────────────────────────────────────────────────────┘
         │ HTTPS / WSS │ WSS 信令（/rtc）+ UDP 7881 媒体
         ▼             ▼
   lumo-server ──▶ LiveKit / lumo-bot（全部不改动，ADR-0007）
```

原则：

- **单进程、无浏览器内核**。三个窗口共享同一份状态，不需要跨进程通信。
- **界面只读状态、只发意图**，不直接调用网络或音频（ADR-0010 设计约束），换界面框架不影响其余部分。
- **实时路径不经过界面线程**：按键 → 音频门限、远端音频 → 混音 → 声卡，都在专用线程内完成。

## 2. 代码组织

`apps/desktop/` 是一个独立的 Cargo workspace（不并入仓库根目录的 `go.work` 体系）：

| crate | 内容 | 平台 |
| --- | --- | --- |
| `lumo-proto` | 协议类型：HTTP 请求 / 响应、`/ws` 事件、LiveKit data topic 载荷、参与者属性（`lumo.dj`、`replay`）。与 `docs/04-api-and-data.md` 一一对应 | 无关 |
| `lumo-client` | HTTP 客户端（`reqwest` + `rustls-platform-verifier`）、Cookie 与 csrf 管理、`/ws` 客户端（`tokio-tungstenite`）、重连与退避 | 无关 |
| `lumo-rtc` | 封装 `livekit`：进出房、令牌预取、发布参数、订阅、data 消息、属性、统计、断开原因与重进规则 | 无关 |
| `lumo-audio` | DSP（门限、闪避检测、混音、声像、重采样、回放环形缓冲）为平台无关部分；`wasapi` 设备后端在 `cfg(windows)` 下 | 混合 |
| `lumo-input` | 扫描码 → `KeyboardEvent.code` 映射、按下状态机（无关）；Raw Input / 低级钩子后端（`cfg(windows)`） | 混合 |
| `lumo-core` | 应用状态、意图、归约器、副作用调度；不依赖界面框架 | 无关 |
| `lumo-ui` | 界面实现（Slint 的 `.slint` 文件与适配代码，或 D0 选定的框架） | 混合 |
| `lumo-win` | DPAPI、Mica / DWM 属性、窗口样式（点击穿透）、托盘补充、单实例、开机自启、系统通知 | Windows |
| `lumospeak`（bin） | `main`：Velopack 钩子 → 装配 → 运行 | Windows |

平台相关代码只存在于 `lumo-win` 与各 crate 的 `cfg(windows)` 后端中，为将来的 macOS / Linux 留出替换点。

## 3. 线程模型

| 线程 | 职责 | 约束 |
| --- | --- | --- |
| 界面线程 | 界面框架事件循环、窗口、托盘 | 不做 IO；只在状态变化或动画进行时出帧 |
| tokio 运行时（2 个工作线程） | HTTP、`/ws`、LiveKit SDK、配置读写、更新检查 | 工作线程数固定为 2，控制内存与唤醒 |
| 阻塞池（上限 2） | 图片解码、壁纸预模糊、WebP 压缩 | 有界队列，超出丢弃最旧的预取任务 |
| 音频采集线程 | WASAPI 采集 → 降噪 → 门限 → `NativeAudioSource` | MMCSS "Pro Audio"；实时规则（04 §5） |
| 音频播放线程 | 环形缓冲 → 混音 → WASAPI 输出 | 同上 |
| 远端音频接收任务 | 每条远端音轨一个，`NativeAudioStream` → 环形缓冲 | 在 tokio 中运行，只做搬运 |
| 输入线程 | 隐藏窗口 + 消息循环，`WM_INPUT` → 按键状态机 | 实时规则；不调用任何异步 API |

线程间通信：

- 控制参数（音量、声像、闭麦、按键说话、门限）：界面 / 核心 → 实时线程，用原子量或 `ArcSwap` 发布，实时线程每个周期读一次。
- 实时事件（说话翻转、电平、欠载计数）：实时线程 → 核心，用有界无锁环形缓冲（`rtrb`），满了丢弃并计数。
- 其他：`tokio::sync::mpsc`，界面更新经框架提供的"投递到事件循环"接口（如 Slint 的 `invoke_from_event_loop`）。

## 4. 状态与数据流

```
意图（界面点击 / 托盘菜单 / 全局按键 / 定时）
   └▶ lumo-core：归约器更新 AppState ─▶ 发出副作用（调用 client / rtc / audio）
                       ▲                                   │
                       └──────── 事件（HTTP 响应、/ws、LiveKit、音频）◀┘
AppState 变化 ─▶ 计算差异 ─▶ 只把变化的部分推给界面模型
```

- `AppState` 是唯一事实来源：站点、会话用户、房间 / 频道树、在线成员、当前语音状态、聊天会话、音乐状态、设置。
- 高频值（电平、说话中）**不进 AppState**：实时线程写原子量，界面只在动画帧读取；说话状态"开 / 关"翻转时才作为事件进入核心，用于频道树、托盘、悬浮层。
- 设置分两类：本机设置（按键、设备、音量、外观、小窗）存 `%APPDATA%\LumoSpeak\settings.toml`；账号数据（显示名、头像）以服务器为准。

## 5. 与服务器的交互（ADR-0007）

### 5.1 站点探测与会话

```
站点地址 ─▶ 规范化为 https 源（debug 构建允许 http://localhost）
        ─▶ GET /api/healthz  必须为 {"status":"ok","version":…}；version 低于最低要求 → 提示升级服务器（FR-A4）
        ─▶ GET /api/session  必须含 kind 字段；取出 csrf
        ─▶ kind=anon → 登录 / 注册界面；kind=user → 进入主界面
写请求一律带 X-Lumo-CSRF；收到 403 csrf → 重新 GET /api/session 取 csrf 后重试一次
```

会话 Cookie 罐用 DPAPI 加密保存（07 §3）。

### 5.2 实时通道

- `/ws`：登录后建立，不带 Origin 头；按 `docs/04` §4 处理服务端事件（`voice.state`、`spaces.changed`、`channels.changed`、聊天、`move` 等）。断线按 1、2、4、8、16、30 秒退避重连，重连后拉一次全量快照。
- LiveKit：`POST rtc-token` 取令牌（悬停频道时预取，60 秒有效，与网页一致）→ `Room::connect(<站点>/rtc, token, RoomOptions)`；`auto_subscribe = true`，人声与 Bot 音轨各自建 `NativeAudioStream`。
- 发布：`NativeAudioSource`（48 kHz 单声道）+ `TrackPublishOptions { dtx: true, red: true, audio_encoding: max_bitrate = 32_000 | 48_000（按令牌 voice_quality） }`，与 `session.svelte.ts` 一致。
- data 消息：按 topic 分派，载荷类型定义在 `lumo-proto`；`participant = None` 视为服务器消息（房间聊天）。
- 参与者属性：`ParticipantAttributesChanged` 驱动音乐状态（`lumo.dj`）与回放标记（`replay`）。

### 5.3 房间生命周期（照搬网页行为）

| 行为 | 规则 |
| --- | --- |
| 切频道 | 新房间连接不等待旧房间断开；发布与订阅并行 |
| 意外断开 | SDK 自身重连（resume → full restart）失败后，按退避重进；断开原因为 `DuplicateIdentity`、`ParticipantRemoved`、`RoomDeleted`、`RoomClosed` 时不重进 |
| 被移动 | 收到 `/ws` 的 `move` 后自动切到目标频道 |
| 统计 | 每 10 秒 `Room::get_stats()`，上报 `/api/rtc/stats`（与网页一致），并驱动网络详情面板 |

## 6. 音频（ADR-0008）

链路与线程见 ADR-0008。延迟预算（客户端内部，不含网络与对端抖动缓冲）：

| 段 | 预算 | 说明 |
| --- | --- | --- |
| WASAPI 采集周期 | 2.67–10 ms | IAudioClient3 最小周期，取决于驱动 |
| 凑满 10 ms 帧 + RNNoise | ≤ 10 ms + < 1 ms | 帧长与 LiveKit 10 ms 帧对齐，不再有浏览器的 448 样本预填 |
| 交给编码器 | ≈ 0 | `queue_size_ms = 0` 直通 |
| **采集链路合计** | **≤ 15 ms**（NFR-07） | 浏览器约 19.3 ms 仅降噪一项，另有采集与 WebRTC 内部缓冲 |
| 接收环形缓冲 | 10–20 ms | 目标水位 1–2 帧，抗时钟漂移 |
| WASAPI 播放周期 | 2.67–10 ms | 同采集 |
| **播放链路合计** | **≤ 15 ms**（目标，取决于漂移控制） | — |

按键说话：输入线程识别到按键后直接写原子量 `ptt_down`，采集线程在下一个周期（≤ 2.67–10 ms）开门，不经过核心与界面（NFR-06 ≤ 5 ms 在驱动支持小周期时成立，否则受采集周期限制，D0 实测）。

## 7. 全局输入（ADR-0003）

- Raw Input（`RIDEV_INPUTSINK`）为主，低级钩子为兼容模式；隐藏窗口先试 message-only 窗口，收不到时改用不可见顶层窗口（`UNCONFIRMED`）。
- 前台判断：前台窗口是本程序主窗口**且**焦点在文本输入框时，不触发全局快捷键（由界面层上报"正在输入"标志）。其余情况（包括迷你窗、悬浮层、主窗口非输入状态）照常触发。
- 防卡键：锁屏（`WTS_SESSION_LOCK`）、设备移除、按下期间每 250 ms `GetAsyncKeyState` 复查，任一发现已松开即释放。
- 按键码与网页 `hotkeys.ts` 同格式（`Ctrl+Shift+KeyM`），鼠标扩展码 `MouseMiddle`、`MouseX1`、`MouseX2`；映射规则见 04 §5.2。
- 已知限制：前台程序以管理员运行时收不到输入（UIPI）。

## 8. 窗口与渲染

| 窗口 | 关键属性 |
| --- | --- |
| 主窗口 | 自绘标题栏；Windows 11 上 Mica（DWM `DWMWA_SYSTEMBACKDROP_TYPE`）；最小 960×600；关闭 = 隐藏到托盘 |
| 迷你窗 | 无边框、置顶、不在任务栏、圆角卡片；可拖动、边缘吸附 |
| 悬浮层 | 无边框、置顶、不在任务栏、不激活、点击穿透（`WS_EX_LAYERED \| WS_EX_TRANSPARENT \| WS_EX_NOACTIVATE \| WS_EX_TOOLWINDOW`）；跟随前台窗口所在显示器 |

渲染与内存策略（G1、G5）：

- **按变化重绘**：只有动画（说话光环、面板过渡、飘屏）进行时才连续出帧；全部静止后帧计数归零（NFR-04）。
- **毛玻璃 = 预模糊壁纸**：壁纸按窗口尺寸解码（不按原图尺寸），在阻塞池里模糊一次缓存为纹理；面板用该纹理按自身位置裁剪 + 着色绘制，渲染期零模糊开销（ADR-0010 设计约束）。
- **图片缓存**：解码后按显示尺寸缩放（头像 2× 显示尺寸、聊天缩略图最长边 480 px），LRU 缓存设字节预算（初始 32 MB，D0 校准）；大图查看时单独解码，关闭即释放。
- **列表虚拟化**：聊天、频道树只为可见行创建元素。
- **隐藏即释放**：主窗口隐藏到托盘时，释放图片缓存、壁纸纹理、聊天元素，只保留状态数据（NFR-02）。迷你窗 / 悬浮层不需要时销毁。
- 字体：系统字体回退，中文优先 `Microsoft YaHei UI`，与网页字体栈（`Inter`、`HarmonyOS Sans SC`）的取舍见 03 §1.3。

## 9. 本机数据

| 内容 | 位置 |
| --- | --- |
| 设置 `settings.toml`、站点地址、窗口位置 | `%APPDATA%\LumoSpeak\` |
| 会话 `session.bin`（DPAPI 加密） | `%APPDATA%\LumoSpeak\` |
| 图片磁盘缓存（头像、房间图标、壁纸，按服务器缓存头过期，上限 200 MB） | `%LOCALAPPDATA%\LumoSpeak\cache\` |
| 日志 | `%LOCALAPPDATA%\LumoSpeak\logs\`（04 §8） |

不在本机持久化聊天内容。

## 10. 仓库内的改动面

| 位置 | 改动 | 里程碑 |
| --- | --- | --- |
| `apps/desktop/` | 新建 Cargo workspace | D1 |
| `apps/web/src/lib/audio/*.test.ts` | 导出音频对照测试向量（05 §2），**不改网页运行时代码** | D2 |
| `deploy/compose.dev.yaml` | 新增 `desktop-dev` 工具服务（Rust 镜像，profile `tools`） | D1 |
| `.github/workflows/desktop.yml`、`desktop-release.yml` | 新增 | D1、D4 |
| `docs/04-api-and-data.md` | 约定：协议变更标注"影响客户端" | D1 |
| `AGENTS.md`、`docs/06-roadmap.md`、`README*.md` | 同步 | D1 |
| `services/*` | **不改** | — |

## 修订记录

| 日期 | 版本 | 说明 |
| --- | --- | --- |
| 2026-12-18 | 0.1 | 初稿（Tauri 外壳方案） |
| 2026-12-18 | 0.2 | 按全原生方案重写 |
