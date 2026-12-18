# 0011 · 安装与自动更新用 Velopack

- 状态：提议
- 日期：2026-12-18
- 关联：ADR-0006；06

## 背景

不再使用 Tauri 后，也就没有它的 NSIS 打包与 updater，需要另选安装与更新方案。

## 决策

使用 **Velopack**（Rust crate `velopack` 1.2.161，2026-10-17；官方文档把 Rust 列为"Ready"）。

- 程序入口第一行调用 `VelopackApp::build().run()`（安装 / 更新时它可能需要接管并重启进程）。
- 更新：`UpdateManager` + 静态 HTTP 源，`check_for_updates` → `download_updates` → `apply_updates_and_restart`。更新文件托管在 GitHub Releases（仓库已公开）。
- 打包：CI 用 `vpk pack`（.NET 工具，需要 .NET SDK 8）生成 `Setup.exe` 与更新包。
- 签名：`vpk pack --signParams`（传给 `signtool`）或 `--signTemplate`（调用自定义签名工具），对 OV 证书的云签名工具同样适用。

`UNCONFIRMED`（D4 前核实）：默认安装位置与是否需要管理员权限、增量更新包的生成与托管方式、更新包本身的完整性校验机制。

## 备选方案

| 方案 | 结论 |
| --- | --- |
| 自写更新器 + NSIS | 否决：更新的原子替换、回滚、签名校验都要自己做，风险高 |
| MSIX | 否决：签名与安装限制多，侧载体验差 |
| `self_update` 等轻量 crate | 否决：只替换可执行文件，没有安装器、快捷方式、卸载 |

## 后果

- 正面：安装、更新、快捷方式、卸载一套方案解决；支持增量更新（待核实细节）。
- 负面：CI 需要 .NET SDK；Velopack 的启动钩子必须是 `main` 的第一行。

## 验证方式

D4：一次完整的"旧版本 → 发布新版本 → 自动更新 → 回滚演练"。
