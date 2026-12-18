# 0008 · 原生音频引擎：自管 WASAPI + 自研混音

- 状态：提议
- 日期：2026-12-18
- 关联：ADR-0006；FR-V3～V6、FR-V11、FR-V12、FR-F2；NFR-06～08

## 背景

全原生（ADR-0006）的首要收益是延迟与资源。网页端的音频处理全部写在 AudioWorklet 里（`apps/web/src/lib/audio/`：降噪门限、闪避、回放），客户端要在保持同样听感的前提下做得更快。

LiveKit Rust SDK（`livekit` 0.14.0，2026-12-17，Apache-2.0）调研结论（源码核实）：

- 发布：`NativeAudioSource::new(options, sample_rate, channels, queue_size_ms)` + `capture_frame`；`queue_size_ms = 0` 为直通模式，要求送 10 ms 帧。`TrackPublishOptions` 有 `dtx`、`red`、`audio_encoding.max_bitrate`。
- 接收：`NativeAudioStream` 按轨道输出 NetEq 解码后的 10 ms PCM 帧（默认队列 10 帧，溢出丢最旧）；不使用内置设备模块时不会自动出声，适合自己混音。
- 内置设备模块 `PlatformAudio`（Windows 上走 WASAPI）会自动混音播放，但远端音轨**没有逐路音量接口**，做不了 0–200% 单人音量、声像、闪避。
- 音频处理模块 `AudioProcessingModule::new(aec, agc, hpf, ns)`：`process_stream` / `process_reverse_stream` / `set_stream_delay_ms`，做回声消除必须把自己的播放输出喂给 reverse 流。`AudioSourceOptions` 中的处理开关对自推帧是否生效 `UNCONFIRMED`，按不生效设计。

## 决策

**不用** SDK 的 `PlatformAudio`，自管音频设备与混音：

```
采集线程（MMCSS "Pro Audio"）
  WASAPI 共享模式，IAudioClient3 最小周期（驱动支持时 128 样本 / 2.67 ms，否则默认 10 ms），事件驱动
  → 重采样到 48 kHz 单声道（设备不是 48 kHz 时）
  → 凑满 480 样本（10 ms）
  → nnnoiseless（RNNoise，输出 VAD 概率）
  → 人声门限（参数照搬 gate-worklet.js）
  → [可选] APM 回声消除（reverse 流来自混音器输出）
  → 发言模式 / 按键说话 / 闭麦 决定输出或静音
  → i16 → NativeAudioSource（48 kHz 单声道，queue_size_ms = 0）

接收（每条远端音轨一个任务）
  NativeAudioStream（48 kHz；人声 1 声道，Bot 2 声道）→ 无锁环形缓冲（每路一个）

播放线程（MMCSS "Pro Audio"）
  WASAPI 共享模式，IAudioClient3 最小周期，事件驱动
  每路：增益 0–2 → 声像（等功率）→ 人声检测（10 ms 包络，照搬 duck-worklet.js）
  Bot 音轨：延迟 30 ms + 闪避增益（40 ms 压到 25%，停 800 ms 后 400 ms 恢复）
  + 本地音效总线（音效板、按键说话提示音）
  → 闭听时静音 → 设备格式 → 输出
  → 同时写入：APM reverse 流（回声消除开启时）、回放环形缓冲（FR-X3）
```

### 关键细节

- **时钟漂移**：`NativeAudioStream` 由 SDK 内部 10 ms 定时泵送，与声卡时钟不同源。每路环形缓冲维持 1–2 帧的目标水位：水位持续偏高时微量丢样本、偏低时插入静音（或交给 NetEq 的丢包补偿），并记录调整次数（NFR-08）。具体算法在 D2 实现时定稿。
- **实时线程规则**：采集 / 播放回调里不加锁等待、不分配内存、不做 IO、不写日志（04 §5）。参数（音量、声像、门限、闭麦）通过原子量或无锁结构从界面线程下发。
- **说话状态**：本地电平来自采集链路，远端说话状态来自播放线程的逐路检测，以原子量对外暴露；状态翻转时通知界面重绘，界面不轮询。服务端的 `ActiveSpeakersChanged` 只作兜底。
- **设备热插拔**：注册 `IMMNotificationClient`，默认设备变化或当前设备移除时，在非实时线程重建对应流（FR-V6，2 s 内恢复）。
- **降噪**：`nnnoiseless`（纯 Rust 的 RNNoise 移植，BSD-3，帧长 480 与 LiveKit 10 ms 帧对齐）。模型版本必须与网页使用的 `@jitsi/rnnoise-wasm` 对照（05 §2），不一致时以对照测试结果决定是否接受差异。
- **屏幕共享声音**（FR-X2，P2）：`wasapi` 的进程 loopback（排除本进程树）→ 第二个 `NativeAudioSource`，来源 `ScreenshareAudio`。

## 备选方案

| 方案 | 结论 |
| --- | --- |
| SDK 内置 `PlatformAudio` | 否决：没有逐路音量，做不了单人音量、声像、闪避 |
| `cpal` 做设备层 | 否决：其 WASAPI 后端只用默认共享周期（约 10 ms），不支持 IAudioClient3 低延迟模式；可作为无法使用 IAudioClient3 时的参考 |
| WASAPI 独占模式 | 否决：独占声卡会让游戏和其他程序没声音 |
| DeepFilterNet 降噪 | 暂不采用：维护节奏慢（crates.io 停在 2022 年的 0.2.5），延迟与 CPU 成本高于 RNNoise；需要时再评估 |
| APM 自带降噪替代 RNNoise | 否决：与网页听感不一致，且网页的门限依赖 RNNoise 的 VAD |

## 后果

- 正面：采集链路去掉浏览器的 448 样本预填与多层缓冲；完全掌控每一路的增益、声像、闪避；音频线程优先级由 MMCSS 保证，不受界面卡顿影响。
- 负面：时钟漂移、设备热插拔、重采样、回声消除的延迟估计都要自己做，是本项目技术风险最高的部分；必须用对照测试锁住与网页的一致性。

## 验证方式

D0 技术验证：最小音频链路（WASAPI → nnnoiseless → NativeAudioSource；NativeAudioStream → 混音 → WASAPI），测量采集与播放链路各段耗时（NFR-07），与浏览器用户互通；8 小时浸泡无欠载（NFR-08）放在 D2。
