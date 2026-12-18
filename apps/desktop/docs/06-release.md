# 06 · 构建与发布

> 版本 0.2 · 2026-12-18：按全原生方案改用 Velopack（ADR-0011）。

## 1. 流水线总览

```
PR / main ──▶ desktop.yml：lint（Linux 容器）+ build（windows-latest，产出未签名构建作为产物）
tag desktop-vX.Y.Z ──▶ desktop-release.yml：
      cargo build --release ─▶ vpk pack（签名，若已配置）─▶ GitHub Release（草稿）
      ─▶ 人工冒烟 ─▶ 发布 ─▶ 更新文件上传到更新源
```

与现有 `ci.yml` / `release.yml`（服务端镜像）完全独立，互不触发。

## 2. CI（`.github/workflows/desktop.yml`）

触发路径：`apps/desktop/**`、`docs/04-api-and-data.md`（协议变更要跑契约测试）、本工作流文件。

| 作业 | 运行环境 | 步骤 |
| --- | --- | --- |
| `lint` | `ubuntu-latest` | `cargo fmt --check`；平台无关 crate 的 `clippy` 与 `test`（协议、状态、音频算法、按键映射）；`cargo deny check` |
| `contract` | `ubuntu-latest` | 起一个真实 lumo-server + LiveKit（沿用 `ci.yml` 里 bot-live 的做法），跑客户端协议契约测试：登录 → csrf → `/ws` 事件 → `rtc-token` → 进房 → data 消息 / 参与者属性（05 §1） |
| `build-windows` | `windows-latest` | `rust-toolchain.toml` 指定工具链；`cargo clippy --target x86_64-pc-windows-msvc -- -D warnings`；`cargo test`；`cargo build --release`；上传产物（保留 14 天）；检查体积（NFR） |

## 3. 版本与发布步骤

版本号规则见 00 §7。

1. 在 main 上提交 `Prepare desktop-vX.Y.Z`：同步 `Cargo.toml` 版本号，更新 `apps/desktop/CHANGELOG.md`。
2. 打附注标签 `desktop-vX.Y.Z` 并推送。
3. `desktop-release.yml`：release 构建 → 安装 .NET SDK 8 与 `vpk` → `vpk pack -u LumoSpeak -v X.Y.Z -p target/release -e lumospeak.exe`（含签名参数）→ 创建**草稿** Release，**不标记为仓库的 latest**（latest 仍属于服务端版本）。
4. 人工冒烟：在一台 Windows 机器上全新安装 + 从上一版自动更新各一次（登录 → 进频道 → 按键说话 → 退出）。
5. 发布草稿，更新文件进入对应通道（§5.2）。
6. CONTINUITY 的 OUTCOMES 记录版本、提交、工作流结果。

## 4. 代码签名

调研结论（Tauri 官方文档、微软文档，2026-12-18；与具体打包工具无关）：

- 自 2024 年起，EV 证书不再让程序立即获得 SmartScreen 信誉；OV 与 EV 一样靠持续使用同一张证书积累信誉。OV 通常更便宜，个人也能申请。
- 微软 Azure Artifact Signing 要求付费 Azure 订阅；**个人开发者必须位于美国或加拿大**，站长不满足。

| 阶段 | 方案 |
| --- | --- |
| 内测（0.x） | **不签名**，只在成员间分发；告知 SmartScreen 拦截时选"更多信息 → 仍要运行"；被杀软误报时提交样本申诉 |
| 发给更多人前（Q2） | OV 代码签名证书。按现行规定私钥必须放在硬件或云端 HSM 中，CI 通过 CA 的云签名工具签名，经 `vpk pack --signTemplate "<工具命令> {{file}}"` 接入；供应商与价格立项时比较（`UNCONFIRMED`） |

签名对象：主程序、`Setup.exe` 以及 Velopack 自带的更新程序。必须配置时间戳服务器。

## 5. 自动更新

### 5.1 客户端行为

- 启动 30 秒后检查一次，之后每 6 小时一次；语音中只提示、不打断。
- 下载完成后托盘与设置页显示"重启以更新"；用户确认或下次退出时应用。
- 校验失败：丢弃更新文件并记录日志（校验机制见 07 §5）。

### 5.2 更新源

仓库里服务端也在发布 Release，不能依赖"latest release"。更新文件放在固定标签的**滚动 Release** 中：

| 通道 | 标签 | 用途 |
| --- | --- | --- |
| stable | `desktop-stable` | 正式版 |
| beta | `desktop-beta` | 预发布 `-beta.N` |

客户端的 `HttpSource` 指向对应标签的下载地址。Velopack 更新文件的具体布局（清单文件名、增量包）以 D4 实测为准（`UNCONFIRMED`）。

## 6. 回滚

以**前滚修复**为主：

1. 发现 S1 问题：把滚动 Release 中的更新清单恢复为上一个正常版本，阻止更多人升级。
2. 修复或回退代码，发布更高的补丁版本，已升级的用户自动更新到修复版。
3. 紧急情况：成员从旧版本 Release 下载 `Setup.exe` 覆盖安装；配置与会话在 `%APPDATA%\LumoSpeak\`，不受影响。
4. 每个里程碑发布前演练一次第 1 步（G5 要求）。

## 7. 安装包

| 项 | 设置 |
| --- | --- |
| 格式 | Velopack `Setup.exe` |
| 安装范围 | 当前用户，无需管理员（Velopack 默认行为 `UNCONFIRMED`，D4 核实） |
| 运行时依赖 | 无（不依赖 WebView2、不依赖 .NET） |
| 卸载 | Windows"应用"列表中卸载；询问是否删除配置与会话（默认保留） |
| 开机自启 | 客户端自己写当前用户的 `Run` 注册表项，关闭开关或卸载时清除 |

## 8. 发布说明模板

```markdown
## LumoSpeak Desktop X.Y.Z

需要服务器版本：≥ vA.B.C

### 新增
### 修复
### 已知限制
- 游戏以管理员身份运行时，全局按键无效
- 悬浮层只支持无边框窗口化 / 窗口化
- 管理后台、访客进房请使用浏览器
### 校验
SHA-256: …
```

## 修订记录

| 日期 | 版本 | 说明 |
| --- | --- | --- |
| 2026-12-18 | 0.1 | 初稿（Tauri updater） |
| 2026-12-18 | 0.2 | 改为 Velopack；新增协议契约测试作业 |
