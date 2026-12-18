# AGENTS.md

给协作者和 AI 助手的仓库约定。设计文档见 [docs/](docs/)；Windows 客户端（立项评审中）的文档与流程规范见 [apps/desktop/docs/](apps/desktop/docs/)。

## 构建环境

### 首选：容器

不在宿主机安装 Node、Go、ffmpeg 等工具链。开发环境见 `deploy/compose.dev.yaml`：

| 服务 | 镜像 | 用途 |
| --- | --- | --- |
| `lumo-server` | `golang:1.27` | `go run` 后端，监听 7881/tcp |
| `livekit` | `livekit/livekit-server:v1.13.11` | `--dev` 模式，UDP 7881 |
| `web-dev` | `node:26-alpine` | Vite，http://localhost:5173，代理 `/api` `/ws` `/rtc` 到 lumo-server |
| `go-dev` | `golang:1.27` | 一次性命令（profile `tools`） |

```bash
docker compose -f deploy/compose.dev.yaml up -d
docker compose -f deploy/compose.dev.yaml run --rm go-dev make go-check
docker compose -f deploy/compose.dev.yaml run --rm web-dev sh -c 'npm i -g pnpm@12.28.0 && pnpm install && pnpm lint && pnpm check && pnpm test'
```

### 备选：宿主机已有的 go / node（不安装新东西）

所有命令都经过 `scripts/hostenv.sh` 执行。它把 GOPATH、GOCACHE、npm 和 pnpm 缓存、TMPDIR、XDG 目录都重定向到仓库内的 `.cache/`（已加入 gitignore 和 dockerignore，不被 Spotlight 索引），并禁止 Go 自动下载 toolchain。清理时删除 `.cache/` 即可。

```bash
scripts/hostenv.sh make check          # 前端 lint/check/test + Go gofmt/vet/staticcheck/test -race
scripts/hostenv.sh make web server     # 构建前端并嵌入，输出 bin/lumo
LUMO_DATA=$PWD/.cache/devdata LUMO_ADDR=127.0.0.1:7881 LIVEKIT_INTERNAL_URL=http://127.0.0.1:7880 bin/lumo server
scripts/hostenv.sh pnpm --dir apps/web dev   # http://localhost:5173
```

`pnpm` 由 `.cache/bin/pnpm` 小脚本转调 `npx pnpm@12.28.0`，不做全局安装。

宿主机语音联调：LiveKit 用源码编译到 `.cache/bin/livekit-server`（`GOWORK=off`，在模块缓存目录里 `go build`），配置放在 `.cache/devdata/livekit.yaml`，只监听 127.0.0.1、只用 `lo0`、`use_external_ip: false`，webhook 指向 `http://127.0.0.1:7881/api/hooks/livekit`：

```bash
.cache/bin/livekit-server --config .cache/devdata/livekit.yaml --key-file .cache/devdata/livekit-keys.yaml --node-ip 127.0.0.1
```

浏览器自动化测试不要调用真麦克风：在点击进房之前，在页面里把 `navigator.mediaDevices.getUserMedia` 换成振荡器生成的 MediaStream。第二个参会者用 `http://[::1]:5173` 打开（cookie 按主机名隔离）。

## 约定

- Go：`gofmt`、`go vet`、`staticcheck`（版本固定在 Makefile）。SQL 写在 `services/server/internal/store/queries/*.sql`，改完执行 `make sqlc`（sqlc v1.31.1），CI 会用 `sqlc diff` 检查生成代码是否最新。迁移用 goose，文件在 `internal/store/migrations/`。
- 前端：SvelteKit 3、Svelte 5 runes、TypeScript strict。SvelteKit 3 已移除 `$lib`，改用 Node 子路径导入 `#lib/...`，**必须写完整文件路径**（`#lib/utils.js`、`#lib/components/ui/button/index.js`、`#lib/stores/session.svelte.js`）。
- shadcn-svelte 组件放在 `src/lib/components/ui/`，按上游原样保留（ESLint 对该目录放宽了两条规则）。shadcn-svelte 1.8.2 的 CLI 在 Node 26 下配合代理拉取 registry 会报错（`invalid onError method`），需要用 Node 24 运行，例如先执行 `npx -p node@24 -p shadcn-svelte@1.8.2 true` 把两个包缓存下来，再用缓存里的 node 24 执行 `shadcn-svelte/dist/index.mjs add <组件>`。
- LiveKit 只在 `src/lib/rtc/` 中引用。
- 单域名：前端路由不得占用 `/api`、`/ws`、`/rtc` 前缀（它们由 lumo-server 处理或转发给 LiveKit）。lumo-server 对未知路径返回 SPA 入口 `200.html`。
- 高频音频可视化（电平、光环）用 rAF 直接写 CSS 变量，不放进响应式状态。
- 密钥只放在 `.env` 和 `data/`，绝不提交；仓库只保留 `deploy/.env.example`。
- 修改架构、接口或部署方式时，同步更新 `docs/` 和 `.agent/CONTINUITY.md`。
