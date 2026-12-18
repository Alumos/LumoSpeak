# 架构决策记录（ADR）

流程见 [00-process.md](../00-process.md) §8：编号递增、只追加不改写，"提议"状态不得进入实现。

| 编号 | 标题 | 状态 |
| --- | --- | --- |
| [0001](0001-rust-tauri.md) | 客户端技术栈：Rust + Tauri 2 | 已被 0006 取代 |
| [0002](0002-load-remote-spa.md) | 主窗口加载站点网页，不内置前端 | 已被 0006 取代 |
| [0003](0003-raw-input-for-global-keys.md) | 全局按键用 Raw Input，低级钩子作备选 | 提议 |
| [0004](0004-native-audio-deferred.md) | 原生音频 / RTC 核心推迟到实测之后 | 已被 0006 取代 |
| [0005](0005-local-pages-for-mini-windows.md) | 迷你窗与悬浮层用本地页面，由主窗口推送数据 | 已被 0006 取代 |
| [0006](0006-fully-native-client.md) | 全原生客户端 | 提议 |
| [0007](0007-reuse-server-protocol.md) | 直接接入现有服务器协议，后端零改动 | 提议 |
| [0008](0008-native-audio-engine.md) | 原生音频引擎：自管 WASAPI + 自研混音 | 提议 |
| [0009](0009-scope-admin-and-guest-stay-web.md) | 范围：管理后台与访客留在浏览器 | 提议 |
| [0010](0010-ui-framework.md) | 界面框架：Slint 优先，D0 与 gpui 对比后定稿 | 提议 |
| [0011](0011-velopack-installer-updater.md) | 安装与自动更新用 Velopack | 提议 |

模板：

```markdown
# NNNN · 标题

- 状态：提议 | 已接受 | 已拒绝 | 已被 NNNN 取代
- 日期：YYYY-MM-DD
- 关联：FR-xx / NFR-xx / 其他 ADR

## 背景
## 决策
## 备选方案
## 后果
## 验证方式
```
