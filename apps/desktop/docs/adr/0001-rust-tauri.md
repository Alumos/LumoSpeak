# 0001 · 客户端技术栈：Rust + Tauri 2

- 状态：已被 [0006](0006-fully-native-client.md) 取代（2026-12-18，站长选择全原生方案）
- 日期：2026-12-18
- 关联：G4、G5、NFR-03、NFR-07；ADR-0002、ADR-0004

## 背景

需要一个 Windows 客户端，补上浏览器做不到的全局按键、托盘、置顶小窗。要求高性能、包体小、和现有 SvelteKit 前端尽量共用；后续可能把音频链路改成原生实现（ADR-0004），所以原生侧语言必须能胜任实时音频。

## 决策

原生侧用 **Rust**，外壳用 **Tauri 2**，界面用系统自带的 WebView2 渲染现有网页。

## 备选方案

| 方案 | 优点 | 否决原因 |
| --- | --- | --- |
| Electron | 生态最成熟；Chromium 版本可控 | 每个安装包自带一份 Chromium，体积和内存都明显更大；原生能力要写 Node 原生模块 |
| C# / .NET（WPF 或 WinUI 3 + WebView2） | Windows 官方路线；开发效率高 | 有 GC，不适合将来的实时音频线程；和 Tauri 一样走 WebView2，界面层无额外收益 |
| C++（Win32 / Qt + WebView2） | 性能上限与 Rust 相同，控制力最强 | 内存安全靠自律，多线程音频与钩子代码风险高；构建与依赖管理成本高 |
| 纯 Rust 原生界面（Slint / egui / gpui 等） | 内存占用最低 | 要把整个网页界面重写一遍，并长期维护两套界面；收益只是几十 MB 内存 |
| Flutter | 跨平台界面一致 | 同样要重写界面；Dart 不适合实时音频 |

## 后果

- 正面：界面零重写；Rust 侧能直接调用 Windows API（`windows` crate），将来接 LiveKit 官方 Rust SDK 做原生音频也在同一语言内；安装包小（复用系统 WebView2）。
- 负面：界面渲染与浏览器版一样依赖 Chromium（WebView2），内存不会比 Edge 少多少；WebView2 运行时版本由系统更新，不可锁定；团队需要 Rust 能力。

## 验证方式

D0 技术验证①；D1 的安装包体积满足 NFR-07。
