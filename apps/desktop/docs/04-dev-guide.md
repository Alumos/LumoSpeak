# 04 · 开发规范

> 版本 0.2 · 2026-12-18：按全原生方案重写。

## 1. 技术栈与版本基线

查询时间 2026-12-18，来源为 crates.io API、官方仓库与发布说明。D1 落地时以此为起点锁定在 `Cargo.lock`；之后升级走普通 PR，并在本表追加一行。

| 用途 | crate / 工具 | 版本 | 发布日期 | 许可证 |
| --- | --- | --- | --- | --- |
| 语言 | Rust 稳定版（edition 2024） | 1.100.1 | 2026-11-27 | — |
| 界面（首选，ADR-0010） | `slint` | 1.19.1 | 2026-11-24 | Royalty-free 2.0（需署名） |
| 界面（对照） | `gpui` + `gpui-kit` | 0.3.0 + 1.0.0 | 2026-12-09 / 12-14 | Apache-2.0 |
| LiveKit | `livekit`（底层 `libwebrtc` 0.5.1） | 0.14.0 | 2026-12-17 | Apache-2.0 |
| 音频设备 | `wasapi` | 0.28.0 | 2026-11-28 | MIT |
| 降噪 | `nnnoiseless` | 0.5.2 | 2025-12-18 | BSD-3-Clause |
| 重采样 | `rubato` | 5.1.1 | 2026-12-10 | MIT / Apache-2.0 |
| 无锁环形缓冲 | `rtrb` | 0.4.1 | 2026-10-25 | MIT / Apache-2.0 |
| 异步运行时 | `tokio` | 1.54.2 | 2026-12-11 | MIT |
| HTTP | `reqwest`（rustls） | 0.13.5 | 2026-09-08 | MIT / Apache-2.0 |
| 证书校验 | `rustls-platform-verifier` | 0.7.1 | 2026-09-24 | MIT / Apache-2.0 |
| WebSocket | `tokio-tungstenite` | 0.30.0 | 2026-07-11 | MIT |
| 图片解码 | `image` | 0.25.10 | 2026-03-10 | MIT / Apache-2.0 |
| Windows API | `windows` | 0.101.0 | 2026-11-30 | MIT / Apache-2.0 |
| 安装与更新 | `velopack` + `vpk`（.NET SDK 8） | 1.2.161 | 2026-10-17 | MIT |

注意事项：

- `livekit` 的构建脚本会下载预编译 libwebrtc（Windows 压缩包约 114 MB），需要 MSVC 工具链；CI 缓存该文件并校验哈希（07 §7）。
- 不使用 `cpal`：其 WASAPI 后端不支持 IAudioClient3 低延迟周期（ADR-0008）。
- 不使用 LiveKit 的 `PlatformAudio`：远端音轨没有逐路音量（ADR-0008）。

## 2. 开发环境

遵循仓库"容器优先、不往宿主机装工具链"的约定（AGENTS.md）。

| 任务 | 在哪里做 | 说明 |
| --- | --- | --- |
| 平台无关 crate（`lumo-proto`、`lumo-client`、`lumo-core`、DSP、按键映射）的 fmt / clippy / test | Linux 容器 | D1 在 `deploy/compose.dev.yaml` 新增 `desktop-dev` 服务（profile `tools`，官方 `rust` 镜像，版本与 `rust-toolchain.toml` 一致） |
| 协议契约测试 | Linux 容器 + 开发用 lumo-server / LiveKit | 复用 `compose.dev.yaml` 中已有的服务 |
| Windows 目标编译检查 | 同一容器 `cargo check --target x86_64-pc-windows-msvc` | 只检查平台无关部分；含 `livekit` / `windows` 的 crate 以 CI 为准 |
| 正式构建 | GitHub Actions `windows-latest` | 唯一可信的构建来源 |
| 真机运行 | 成员的 Windows 电脑 | 安装 CI 产物；debug 构建可用 `LUMO_SITE` 环境变量指向测试站点 |

平台无关 crate 不得依赖 `windows`、`wasapi`、界面框架；这条由 `cargo deny` 的依赖规则检查。

## 3. 目录结构

```
apps/desktop/
├── Cargo.toml                  # workspace
├── rust-toolchain.toml
├── deny.toml
├── crates/
│   ├── lumo-proto/
│   ├── lumo-client/
│   ├── lumo-rtc/
│   ├── lumo-audio/
│   │   └── src/{dsp/, wasapi/}   # dsp 平台无关；wasapi 为 cfg(windows)
│   ├── lumo-input/
│   ├── lumo-core/
│   ├── lumo-ui/
│   │   ├── ui/                   # .slint 界面文件（若选定 Slint）
│   │   └── src/
│   └── lumo-win/
├── app/                          # bin：lumospeak.exe
├── assets/                       # 图标、托盘状态图标、Inter 拉丁子集、提示音
├── testdata/                     # 音频对照测试向量（由 apps/web 测试生成）
└── docs/
```

## 4. 代码规范

### 4.1 Rust

- `cargo fmt`（默认配置）；`cargo clippy --all-targets -- -D warnings`，另开启 `clippy::unwrap_used`、`clippy::expect_used`（启动装配可局部 `#[allow]` 并写明理由）。
- 错误：库 crate 用 `thiserror` 定义错误类型；`app` 可用 `anyhow`。面向用户的错误统一转成"稳定英文 code + 中文 message"。
- `unsafe` 只允许出现在 `lumo-win`、`lumo-audio::wasapi`、`lumo-input` 的 Windows 后端中；每个 `unsafe` 块上方写 `// SAFETY:` 说明前提；开启 `#![deny(unsafe_op_in_unsafe_fn)]`。
- 窗口过程、钩子回调、音频回调等 `extern "system"` 函数中**不允许 panic**（跨 FFI 边界会终止进程）：只做不会失败的操作，或用 `catch_unwind` 包住。
- 注释与日志用中文，标识符用英文；与网页共享的名字（topic、属性键、按键码、设置项）保持一致。

### 4.2 界面代码

- 界面文件只负责布局、样式、动画与把用户操作转成意图；不写业务逻辑、不发网络请求。
- 列表一律虚拟化；图片只通过统一的图片缓存加载（02 §8）。
- 动画必须有明确的结束条件；禁止用定时器轮询状态驱动界面。

### 4.3 命名

| 对象 | 规则 | 例 |
| --- | --- | --- |
| crate | `lumo-` 前缀 | `lumo-audio` |
| 意图 | 动词开头的枚举变体 | `Intent::JoinChannel { id }` |
| 事件 | 过去式 | `Event::ChannelJoined` |
| 分支 | `desktop/<简述>` | `desktop/wasapi-capture` |

### 4.4 与网页保持一致的数据

以下内容在两端各有一份，CI 校验一致：

| 内容 | 网页来源 | 客户端 | 校验方式 |
| --- | --- | --- | --- |
| 颜色令牌、圆角、字阶 | `apps/web/src/routes/layout.css` | `lumo-ui` 主题文件 | 脚本解析两边并比较数值 |
| 门限、闪避参数 | `gate-worklet.js`、`duck-worklet.js` 常量 | `lumo-audio::dsp` 常量 | 音频对照测试（05 §2） |
| 按键组合格式 | `apps/web/src/lib/audio/hotkeys.ts` | `lumo-input` | 往返单元测试 |
| 协议类型 | `docs/04-api-and-data.md` | `lumo-proto` | 契约测试 |

## 5. 实时线程规则

音频采集 / 播放回调与输入线程的消息处理，评审时逐条检查：

1. **不加锁等待、不分配堆内存、不做 IO、不写日志、不调用异步 API**。参数用原子量或 `ArcSwap` 读取；事件经 `rtrb` 发出，满了丢弃并计数。
2. 音频线程启动时注册 MMCSS（`AvSetMmThreadCharacteristicsW("Pro Audio")`），退出时注销。
3. 所有缓冲在线程启动前按最大周期预分配；设备格式变化时在非实时线程重建整条流。
4. 输入线程中不匹配的事件立即返回，不留痕迹（07 §4）。兼容模式的低级钩子必须总是 `CallNextHookEx`；微软文档说明回调超过 `LowLevelHooksTimeout`（Windows 10 1709 起上限 1000 ms）会被系统静默移除。
5. debug 构建的 `trace-latency` 特性记录各段耗时直方图（05 §4.1）；release 构建不包含。

### 5.1 按下状态机

```
       down(匹配)                 up(匹配) / 锁屏 / 设备移除 / 复查发现已松开
Idle ────────────▶ Held ──────────────────────────────────────────▶ Idle
                    │  重复 down：忽略
                    └  每 250 ms GetAsyncKeyState 复查（只在 Held 时运行）
```

### 5.2 按键码映射

- 依据 W3C UI Events `KeyboardEvent.code`，从扫描码（含 E0 / E1 前缀）映射，不依赖键盘布局。
- 特别处理：左右修饰键（E0 区分 `ControlRight`、`AltRight`）、小键盘与方向键 / 编辑键（E0 区分）、`NumpadEnter`、`Pause`（E1 序列）、`PrintScreen`。
- 鼠标：中键 → `MouseMiddle`；按钮 4 → `MouseX1`；按钮 5 → `MouseX2`。左右键不允许绑定为按键说话。
- 每个映射条目一条单元测试。

## 6. 渲染规则

1. 静止时零出帧：任何新功能合入前，用 debug 构建的帧计数器确认静止状态帧数为 0（NFR-04）。
2. 动画只改变换与不透明度，不触发布局重算。
3. 不使用实时模糊；玻璃面用预模糊壁纸（03 §2）。
4. 窗口隐藏时释放图片缓存与纹理（02 §8）。
5. 涉及界面的 PR 附"改动前 / 后"的内存与帧时间数据（00 §5）。

## 7. 依赖准入

新增依赖在 PR 中说明：用途、维护状态（最近发布日期）、许可证（只接受 MIT / Apache-2.0 / BSD / ISC / Zlib / OFL（字体）等宽松许可证，以及已确认的 Slint Royalty-free 2.0）、是否引入 `unsafe` 或原生代码、对体积与内存的影响。CI 运行 `cargo deny check` 与 `cargo audit`。

## 8. 日志

- 文件日志写入 `%LOCALAPPDATA%\LumoSpeak\logs\`，单文件 5 MB、保留 3 个；debug 构建同时输出到控制台。
- release 默认 `info`；设置里可临时切到 `debug`（重启后恢复）。
- 实时线程不写日志，只累计计数，由普通线程定期汇总输出。
- 禁止记录的内容见 07 §6。

## 修订记录

| 日期 | 版本 | 说明 |
| --- | --- | --- |
| 2026-12-18 | 0.1 | 初稿（Tauri 外壳方案） |
| 2026-12-18 | 0.2 | 按全原生方案重写：版本基线、crate 结构、实时与渲染规则 |
