# LumoSpeak — CONTINUITY

## [PLANS]
- 2026-12-09T12:07Z [USER] 目标：浏览器端实时语音（射击游戏开黑），小范围私用，类 Discord；极致性能/网络传输、美观、功能多但易用易懂；后续音乐 Bot；docker compose 部署 VPS；GitHub Actions 构建。
- 2026-12-09T12:40Z [CODE] 设计文档已完成，下一步按 docs/06-roadmap.md 从 M0（骨架 + compose + CI）开始实施。
- 2026-12-09T13:24Z [CODE] M0 代码完成；下一步：用户建 GitHub 仓库并推送 → CI 验证镜像构建 → VPS 上 docker compose up -d 验收 M0 → 开始 M1（默认社区/语音频道、rtc-token、webhook→/ws、试音页）。
- 2026-12-09T14:12Z [USER] 授权自主推进：每个里程碑测完自动进入下一个；本地调试用 ego-lite 浏览器（仅访问 localhost，不用于 GitHub）。
- 2026-12-09T14:12Z [CODE] M1 代码完成并提交；下一步：用户处理 ego-lite 麦克风权限框后，完成浏览器内双人同房联调 → 进入 M2（访客直连）。
- 2026-12-09T14:45Z [USER] M1 通话验收放到 VPS；继续 M2。
- ~~2026-12-09T14:45Z [CODE] M2 代码完成并提交；下一步补完浏览器验证~~ → 2026-12-09T14:58Z [TOOL] 已补完；下一步：M3（文字频道与房间聊天、独立音量、网络详情、设置面板、数据保留）。

- ~~2026-12-18T13:00+08:00 [USER] 要求为 Windows 客户端单列目录并写企业级开发文档 → [CODE] apps/desktop/（README + docs/00–08 + adr/0001–0005，均为"提议"）。下一步：站长做 D0 评审（01-prd §8 的 Q1–Q5、全部 ADR）→ D0 技术验证（WebView2 远端站点通话、Raw Input 真实游戏后台收键、窗口隐藏后语音与说话事件）。未经评审不写客户端代码。~~ → 被下一条取代（改为全原生）。
- 2026-12-18T14:25+08:00 [USER] 客户端改为**全原生**（性能优先：内存、延迟；同时要美观）→ [CODE] apps/desktop/docs 全部按全原生重写（文档 0.2）。下一步：站长 D0 评审（01 §8 Q1–Q6、ADR-0003/0006–0011）→ D0 四项技术验证（Slint vs gpui 对比原型、WASAPI+nnnoiseless+LiveKit 音频链路、协议原型、Raw Input 真机）。未经评审不写客户端代码。
## [DECISIONS]
- 2026-12-09T12:40Z [USER] 采纳架构：LiveKit SFU（自托管）+ Go lumo-api（SQLite）+ Go lumo-bot + SvelteKit SPA + ~~Caddy~~（13:20Z 取消，见下）；详见 docs/01-architecture.md。
- 2026-12-09T12:40Z [USER] 采纳 UI：三栏草图（服务器栏 / 频道树内嵌成员 / 语音舞台 + 播放条 + 音效板 + 底部控制条），深色主题；组件库 shadcn-svelte + Lucide；见 docs/03-ui-design.md。
- 2026-12-09T12:40Z [USER] 需求：支持注册用户 + 无注册“房间号+密码”访客直连。
- 2026-12-09T12:40Z [ASSUMPTION] 访客实现：统一“房间口令 join_codes”模型，可指向临时房间或常驻语音频道；注册默认邀请码模式；匿名建临时房默认关闭。UNCONFIRMED 细节待实施时与用户确认。
- ~~2026-12-09T12:40Z [ASSUMPTION] CDN：双域名（lumo 可 CDN / rtc 直连）~~ → 被下一条取代。
- 2026-12-09T12:55Z [USER] 拒绝双域名，只用一个域名。
- ~~2026-12-09T12:55Z [ASSUMPTION] 单域名方案：网页、/api、/ws、LiveKit 信令 /rtc 全挂同一域名（Caddy 反代 /rtc* → 127.0.0.1:7880）；媒体按 ICE 候选 IP 直连。模式 A 直连（默认，含 TURN）；模式 B 套 CDN（turn.enabled=false，证书 DNS-01，需 trusted_proxies）。所有容器 host 网络，内部端口绑 127.0.0.1。~~ → 被下一条取代。
- 2026-12-09T13:20Z [USER] 不用 Caddy/反代；compose 启动后直接访问 VPS_IP:7881 看到 Web UI；之后在云服务商套 CDN 回源到 7881。
- 2026-12-09T13:20Z [ASSUMPTION] 实现：lumo-api 更名 lumo-server，独占 7881/TCP（内嵌前端、API、/ws、/rtc 反代到 127.0.0.1:7880），首字节识别 HTTP/HTTPS（直连 http 308 跳 https，回环与带 X-Forwarded-Proto 的请求不跳）；默认自签名证书，可挂 CDN 回源证书；LiveKit udp_port=7881、tcp_port=7882 不对外、TURN 默认关；lumo-init 首启生成 LiveKit 密钥/证书/站长初始化令牌；镜像为 lumospeak + lumospeak-bot。原因：浏览器麦克风要求 HTTPS 安全上下文。
- 2026-12-09T13:35Z [USER] 质疑文档出现 7880/7882 等多余端口，要求只见 7881。
- 2026-12-09T13:35Z [ASSUMPTION] 取代上条中 host 网络/7882/回环相关部分：改用 compose 内部 bridge 网络，宿主机仅发布 7881/tcp（lumo-server）与 7881/udp（livekit）；LiveKit 7880、Bot 8090 仅容器内服务名互访；livekit.yaml tcp_port: 0 关闭 ICE-TCP（写法 UNCONFIRMED）；webhook 走 http://lumo-server:7881/api/hooks/livekit，靠签名校验，/api/hooks/* 不做 HTTPS 跳转。

- 2026-12-09T13:50Z [USER] 确认：注册默认邀请码，可设使用次数；匿名不能建临时房、音效板本地播放、回放标记均无异议。
- 2026-12-09T13:50Z [USER] 约束：项目长期运行，服务器不能存太多数据。
- 2026-12-09T13:50Z [ASSUMPTION] 保留默认值（站长可调）：消息 180 天；图片 WebP≤300KB、30 天、总量 1GB；音效每社区 60 个；日志 3×10MB；备份保留 7 份；URL 点播不落盘；回放仅浏览器内存约 3MB。数值待用户确认。
- 2026-12-09T14:05Z [USER] 数据保留时间要在管理员后台可调。
- 2026-12-09T14:05Z [ASSUMPTION] 实现：管理后台“存储”页（站长+管理员）可调消息/图片天数、媒体总量、单图大小、音效数量、临时房间销毁时间、会话有效期、备份份数；调短先 preview 显示删除量，PATCH 需 confirm_token；settings_audit 记录修改；日志轮转仍在 compose（Docker 层面）。

- 2026-12-09T13:00Z [USER] 本机无容器运行时；同意用宿主机已有 go 1.27 / node 26 构建验证，但所有缓存/临时文件必须放在项目内子目录 → scripts/hostenv.sh + .cache/。
- 2026-12-09T13:24Z [CODE] M0 实现取舍：Bot 镜像与 compose 服务推迟到 M4；登录接口（含限流）提前到 M0；/api/healthz 与 /api/hooks/* 一样在明文 HTTP 下不跳转；SPA 回退页为 200.html；运行镜像 distroless/static-debian13 以 root 运行（bind mount 可写）；compose 中 GH_OWNER 为唯一必填变量。
- 2026-12-09T13:24Z [CODE] 版本固定：LiveKit v1.13.11、Go 1.27、Node 26（LTS）、pnpm 12.28.0、SvelteKit 3.5 / Svelte 5、shadcn-svelte 1.8.2（preset vega）、sqlc v1.31.1、staticcheck 2026.2.2；Actions：checkout/setup-go/setup-node v7、docker/* v4、metadata v6、build-push v7。
- 2026-12-09T14:12Z [CODE] M1 实现取舍：房间名 ch_<channel_id>、身份 u:<user_id>；默认社区“LumoSpeak”+语音频道“排位冲分/娱乐局”（站长 setup 时创建，旧库启动时补建）；注册后加入全部社区；邀请码 8 位去易混字符、输入不区分大小写；语音门限放在 AudioWorklet（后台标签页不被节流），关门输出静音由 DTX 停发，与闭麦区分；发布 32 kbps（hd 48 kbps）+ DTX + RED；个人语音偏好只存 localStorage；按键说话只在页面有焦点时有效；布局三档断点 960/640。
- 2026-12-09T14:45Z [CODE] M2 取舍：访客权限暂固定 speak+chat；/guest/join 只建身份，令牌走 /guest/rtc-token；成员凭口令进房免密码；踢访客任何有权进房的成员可做，踢成员需管理员/创建者；作废临时房间口令即 DeleteRoom；Janitor 每分钟检查临时房间（last_active_at 持久化，重启不误删）；匿名建临时房间开关推迟到 M3。
- 2026-12-10T07:40+08:00 [CODE] M4 音效格式取舍：浏览器端解码并规范化为 24 kHz 单声道 16 位 WAV（≤5 秒≈240 KB），服务端只校验不转码，lumo-server 不引入 ffmpeg（与 docs/02 原文“服务端转码为 Opus”不同，已改文档）。音效文件按 ULID 公开、immutable 缓存。
- 2026-12-10T08:10+08:00 [CODE] M4c 音乐 Bot 取舍：状态放 bot:dj 参与者 attributes（lumo.dj，需 canUpdateOwnMetadata，Bot 自签令牌）而非 /ws bot.state；共享音量与闪避都在客户端；直链由 Bot 自己下载（publicOnly 拦内网）再喂 ffmpeg；server→bot 用 LiveKit 密钥签的 sub=lumo-server 短期 JWT；访客走 /api/guest/bot（访客 Cookie Path=/api/guest）。
- 2026-12-10T08:10+08:00 [TOOL] 本机 pion/Chromium 都不收集回环 ICE 候选，本地 LiveKit 只听 lo0 → Bot 真连测试放 CI（bot-live 作业，livekit --dev --network host）。
- 2026-12-10T08:25+08:00 [TOOL] sqlc v1.31.1 坑：queries/*.sql 里 `-- name:` 下方的中文注释会让生成的 SQL 按错误偏移截断（DeleteEmptyMessages 被截成 `...FR`，后一条查询被吞掉）。SQL 文件里不要写非 ASCII 注释，注释放 Go 代码里。
- 2026-12-10T14:00+08:00 [USER] M7 改版方向（docs/07）：访客口令只挂频道、去掉独立临时房间；用户临时频道默认 1 天且后台可调；所有用户可见所有房间；房间图标和头像上传图片；独立 /admin；拖动移人；另要求优化 WebRTC 性能（已说明延迟无法 10 倍，切频道速度可以）。
- 2026-12-12T00:30+08:00 [USER] UI 美化：字号/按钮放大；房间加随机壁纸（api.paugram.com/wallpaper/）+ 进房“一言”（v1.hitokoto.cn）+ 适当毛玻璃；登录/注册更易用有动感；分段开关要看得出选中；全局一致。
- 2026-12-12T00:30+08:00 [CODE] 实现取舍：根字号 14→16px，像素字号全部换成命名字阶（layout.css @theme）；全站分段选择统一为 shell/Segmented（主色滑块），替代 ToggleGroup 与设置页 Tabs；壁纸每房间本次会话缓存 <img>（接口随机 302、图床无 CORS，拿不到真实地址），刷新换新；外观新增“房间壁纸”开关（关掉退回实心、无模糊）；/login 与 /register 共用 AuthPanel（登录/注册/访客口令三合一，浅路由切换）。详见 docs/03 §1、§2.2–2.4。
- 2026-12-12T00:46+08:00 [USER] 音乐 Bot 接入网易云：参考 teamspeak-music-bot；账号 Cookie 要做成扫码获取；要优雅的音乐控制 UI（方便召唤 / 关闭 Bot，完整的媒体操控）。改动先不提交。
- 2026-12-12T00:46+08:00 [CODE] 网易云实现取舍：不加 Node 容器，在 Go 里移植 NeteaseCloudMusicApi 4.34.1（MIT）的 weapi/eapi 加密与 4 类接口 + teamspeak-music-bot（MIT）的映射、报错分类、链接解析、Cookie 整理（services/bot/internal/ncm，THIRD_PARTY_NOTICES.md）。队列只存歌曲 ID，轮到时才取地址（约 20 分钟过期）；点歌时先查能否播放，播不了直接 422 中文原因；歌单查前 100 首；音质 exhigh 起逐级降级；没登录的会员歌（只有试听）直接拒绝。扫码登录只给站长 / 管理员（/admin/music），确认后由 lumo-server 写 data/netease-cookie.txt（0600），Bot 数据目录只读、启动时降权前读取。不伪造国内 IP。
- 2026-12-12T00:46+08:00 [CODE] 新增 Bot 指令 prev / mode(off|all|one) / shuffle / clear / play{next}；状态加 mode、can_prev、notice（播放中失败提示全房间、自动跳过）。前端：MusicPanel（控制条“音乐”按钮弹出，迷你播放条点开同一个）、NowPlaying、QueueList、MusicPicker（网易云 / 曲库）、Cover；依赖 uqr 0.1.3 画二维码。
- 2026-12-12T09:50+08:00 [CODE] 站点默认玻璃从 22px / 76% 降到 12px / 60%（用户反馈太重）；个人覆盖只存在浏览器里，和其他外观偏好一致。项目没有 CSP 头，img-src 不受限，所以背景图地址无需动态调整 CSP；未引入 CSP（需要放行 SvelteKit 内联脚本、wss、wasm、一言、网易云封面，另行评估）。
- 2026-12-13T11:59Z [CODE] 音乐闪避移到音频线程（lib/audio/duck-worklet.js + duck.ts MusicDucker）：每路人声 lumo-duck-detect（10 ms 包络）→ lumo-duck 输出系数直接驱动 Bot 插件链 [Delay 30 ms, Gain] 的 gain；不再用 40 ms setInterval + LiveKit setVolume。原因见 DISCOVERIES。
- 2026-12-18T12:12+08:00 [USER] 不做 ICE-TCP / TURN 兜底，保持纯 UDP（tcp_port: 0、turn 关闭）。可选替代：UDP 建连失败时前端给出明确提示（未决定）。
- 2026-12-18T12:12+08:00 [USER] 重新讨论 Windows 客户端（取代 M6"不做"的方向待定，UNCONFIRMED）：建议 Rust + Tauri 2 复用 Svelte 前端（档 A：全局 PTT/托盘/迷你窗），原生音频核心（档 B）待 VPS 延迟实测后再定。
- 2026-12-18T13:00+08:00 [CODE] 客户端方案（apps/desktop/docs，提议状态）：Rust 1.100 + Tauri 2.13 外壳加载远端站点网页（后端零改动，SameSite=Lax Cookie 同源可用）；全局按键首选 Raw Input（RIDEV_INPUTSINK，不吞键），低级钩子作兼容模式；迷你窗 / 悬浮层用本地页面、由主窗口推送 roster/speaking；说话事件取自 duck-worklet 检测器翻转（音频线程，不受后台节流）；原生音频推迟（ADR-0004）；客户端独立版本 desktop-vX.Y.Z、更新清单放固定标签滚动 Release（desktop-stable / desktop-beta），不标记为仓库 latest。
- 2026-12-18T14:25+08:00 [USER] 采纳全原生方案（ADR-0006 取代 0001/0002/0004/0005）。[CODE] 提议：直接接入现有协议、后端零改动（0007）；自管 WASAPI（IAudioClient3）+ nnnoiseless + 自研混音，不用 LiveKit PlatformAudio（0008）；管理后台 / 访客 / 初始化留在浏览器（0009）；界面 Slint 优先、D0 与 gpui 对比定稿（0010）；Velopack 安装更新（0011）；毛玻璃用预模糊壁纸，不做实时模糊。
- 2026-12-27T08:56+08:00 [USER] “说话时压低音乐”默认改为关闭；同意做歌词和播放进度修正，响度均衡、音质选择这次不做。
- 2026-12-27T08:56+08:00 [CODE] 歌词不放进 lumo.dj（每次状态变化都会给全房间重发），走 GET /rooms/{room}/bot/lyrics 与访客版，只读、不需要点歌权限；Bot 按歌曲 ID 缓存 100 首，同一首并发只请求一次，失败不缓存。
- 2026-12-27T08:56+08:00 [CODE] 播放进度从写出第一个音频包起算（Player.live / began(gen)），之前状态带 loading；有人进房时 Bot 重新发布一次状态。
- 2026-12-27T09:00+08:00 [USER] 老用户的“说话时压低音乐”也一次性重置为关闭。[CODE] `lumo.voice` 加版本号 v（此前没有版本机制）：读到没有 v 的旧数据时只把 duck 当作 false，其余保留；读取时不写回，任何一次保存都会带上 v，之后本人打开的不再重置。
## [PROGRESS]
- 2026-12-09T12:40Z [TOOL] 新增 README.md、AGENTS.md、docs/01–06（共约 900 行）；仓库仍非 git 仓库，无代码。
- 2026-12-09T13:20Z [TOOL] docs 全面改为 7881 单端口、无 Caddy 方案；05-deployment.md 重写。
- 2026-12-09T13:35Z [TOOL] 05/01/04 文档改为内部网络方案，对外端口表只剩 7881 TCP+UDP。
- 2026-12-09T13:50Z [TOOL] 02 新增第 10 节数据保留；04 新增 invite_uses/attachments 表与后台任务；05 compose 加日志轮转、运维改自动备份；03/06 同步。
- 2026-12-09T14:05Z [TOOL] 02 第 10 节改为后台可调范围表 + 10.1 存储页；04 加 settings 默认值、settings_audit、admin 接口；05/06 同步。

- 2026-12-09T13:24Z [TOOL] M0 落地：services/server（cmd/lumo: server|init|healthcheck；internal: bootstrap、config、httpx 首字节分流+308+可信代理 IP、auth argon2id/会话/CSRF/setup/login、ratelimit、lk /rtc 反代、store goose+sqlc、webui embed）；apps/web（SvelteKit 3 SPA、深色令牌映射 shadcn、/setup /login / 空壳三栏）；deploy/compose(.dev).yaml、livekit.yaml.example、.env.example；Dockerfile；Makefile；.github/workflows ci.yml/release.yml。docs/01/04/05/06、README、AGENTS.md 已同步。
- 2026-12-09T13:24Z [TOOL] 验证：make check 全绿（prettier、eslint、svelte-check 0 错、vitest 3/3、gofmt、vet、staticcheck、go test -race 4 包）；本地二进制实测 http→308、HTTPS h2、healthz/XFP 放行、SPA 回退与缓存头、/rtc 502 友好错误、文件权限 600；浏览器（Vite 代理）走通 初始化→主界面→退出→登录。前端 JS 全部 gzip 103.5 KB。
- 2026-12-09T14:12Z [TOOL] M1 落地：后端 internal/lk（手写 JWT/webhook 校验/Twirp RoomService）、presence（webhook→内存在线表、启动重建、/ws Hub）、space（默认社区、spaces/channels/rtc-token、Resolver、WS 鉴权）、auth/register.go（注册、邀请码 CRUD、Hooks）；前端 lib/audio（gate worklet、MicGraph、prefs、rAF 电平 attachment）、lib/rtc/session.svelte.ts（唯一引用 livekit-client 2.26.2）、api/ws.ts、stores/spaces、voice/{Avatar,ChannelTree,DeviceCheck,Stage}、/register；deploy livekit webhook 启用，新增 livekit.dev.yaml。
- 2026-12-09T14:12Z [TOOL] 验证：make check 全绿（含新增 TestM1Flow 端到端集成测试：setup→默认社区→邀请→注册→一次性邀请不可复用→成员不能建邀请→rtc-token 声明校验→伪造 webhook 404→webhook 推送 voice.state→频道快照）；本机 LiveKit 1.13.11（.cache/bin，127.0.0.1+lo0）下 lumo 启动 ListRooms 200、补建默认社区；ego-lite 中注册 tester_a 成功，试音页合成音频驱动电平/门限正常。
- 2026-12-09T14:45Z [TOOL] M2 落地：迁移 00003（join_codes、guests）、queries/guests.sql；internal/guest（口令查询、建房、频道口令、作废、踢人、访客 join/session/rtc-token/leave/upgrade、Janitor）；auth 导出 CreateAccount/StartSession/RandomCode/NormalizeCode/HashToken/AllowRegister；ratelimit.Backoff；lk.DeleteRoom/UpdateParticipant；前端 /r/[code]、ControlBar、RoomDialog、UpgradeDialog、登录页“加入房间”卡片、Stage 访客标记与踢人。TestM2Guests + TestBackoff 通过，make check 全绿。
- 2026-12-10T09:10+08:00 [USER] 屏幕共享原本不在用户计划内，做完后用户选择保留并提交。路线图上的其余功能（如 M5d 空间音频）开工前先问用户。
- 2026-12-10T12:30+08:00 [USER] 部署后语音连不上，原因是用户浏览器的 WebRTC 插件限制了 UDP，不是服务器问题。用户要求登录页底部显示备案号：做成后台设置 icp。
- 2026-12-10T12:30+08:00 [CODE] LiveKit 的 use_external_ip=true 时，即使填了 node_ip 也会被 STUN 结果覆盖；要手动指定 IP，需要同时设 use_external_ip=false。
- 2026-12-12T00:30+08:00 [TOOL] UI 改版完成（未提交）：新增 shell/{Segmented,Backdrop,Hitokoto,AuthShell,AuthPanel}.svelte，改 layout.css 令牌与 40+ 组件；web lint/check/40 个测试/build 全绿；浏览器内验证登录三页签、壁纸、一言、舞台玻璃卡片（注入假 peers）、设置分段开关、浅色主题、后台、手机宽度。
- 2026-12-12T09:50+08:00 [USER] 毛玻璃太重、背景图看不清：要求玻璃强度可调（用户 + 站点默认）、背景图接口站长可配/可关。
- 2026-12-12T09:50+08:00 [TOOL] 实现（未提交）：settings 新增 wallpaper / wallpaper_url（只收 https）/ glass_blur(12) / glass_opacity(60)，经 /api/session 的 look 下发；layout.css 玻璃色与暗角由 --look-o、--look-blur 推导；appearance 新增 blur/opacity（null = 跟随站点，localStorage）；外观页与后台“站点设置 → 外观”加滑块（LookSlider），后台拖动整页预览。顺带修 Backdrop 竞态：首屏 key 'home'→社区 id 两张图都在 900ms 内加载完时会互相删掉，导致背景不显示。
- 2026-12-12T10:20+08:00 [TOOL] 手机适配检查（375×812，未提交）：修主页网格两个 max-[639px]:grid-cols 同时生效导致进文字频道后主区被挤进 72px 列、主列 1fr 被 Dock 最小宽度撑到 384px（右侧被裁）→ minmax(0,1fr) 二选一；Dock 手机上按钮 36px 均匀铺开、断开键 44px、“设置”换成“频道”（语音中回频道列表不断开，browsing 状态）；舞台手机 9 人内两列、头像 56px；外观滑块窄屏 96px；改密码表单换行；后台导航隐藏滚动条并把当前页滚到中间；操作记录两行排版。未验证：真实房间里的房间聊天浮层、音乐面板、访客 /r/ 页（本机无 LiveKit、无口令）。
- 2026-12-12T11:05+08:00 [TOOL] v0.4.0 发布：4a5b6cd（毛玻璃可调、背景图来源、手机适配）、982e7ae Prepare v0.4.0（README、compose.1panel 三处镜像），标签 v0.4.0；ci 与 release 成功，GHCR 两个镜像均有 v0.4.0，GitHub Release 附 compose.1panel.yaml。包含 v0.3.0 之后的 UI 改版（e392ab2）与网易云点歌（d3bdfdb）。无数据库变更。待 VPS 上验收：手机上真实房间的聊天浮层、音乐面板、访客页。

## [DISCOVERIES]
- 2026-12-09T12:07Z [ASSUMPTION] 浏览器失焦无法捕获全局热键 → 网页版默认语音激活，按键说话需 M6 Tauri 桌面壳。
- 2026-12-10T10:00+08:00 [USER] M6 桌面版不做，只用浏览器（取代上一条里“按键说话需 M6”的计划）。路线图开发到此结束，剩余工作是 VPS 实测。
- 2026-12-09T12:40Z [ASSUMPTION] WebRTC ICE 候选会暴露 rtc 公网 IP，CDN 无法隐藏源站 IP。
- 2026-12-09T12:40Z [ASSUMPTION] compose/livekit.yaml 片段（含 --key-file、tcp_port 迁移写法）为草案，键名需在 M0 实施时对照上游官方文档核实（UNCONFIRMED）。

- ~~2026-12-09T12:40Z compose/livekit.yaml 键名 UNCONFIRMED~~ → 2026-12-09T13:10Z [TOOL] 已对照源码核实：`--key-file` 存在（文件 others 权限必须为 0，YAML key: secret）；`tcp_port` 默认 7881，仅当 != 0 时监听 ICE-TCP，故 `tcp_port: 0` 正确；非 dev 模式未设 udp_port 时默认 50000–60000 端口段；`log_level` 已废弃，用 `logging.level`；LiveKit 镜像无 USER（root）。
- 2026-12-09T13:10Z [TOOL] livekit-client JS 默认信令路径为 `<url>/rtc/v1`（v0 为 `/rtc`），因此 lumo-server 按 `/rtc` 前缀整体转发。
- 2026-12-09T13:15Z [TOOL] SvelteKit 3 移除 `$lib`，改用 package.json imports `#lib/*`，导入须写完整文件路径（含 .js / index.js）。
- 2026-12-09T13:12Z [TOOL] shadcn-svelte 1.8.2 CLI 在 Node 26 + HTTP 代理环境下 fetch 失败（node-fetch-native proxy 与 undici 不兼容：invalid onError method）；用 Node 24 运行 CLI 可绕开，未改动任何网络/代理设置。
- 2026-12-09T13:20Z [TOOL] 内置浏览器拒绝自签名证书（无法绕过，也不应绕过）→ 本地 UI 验证走 Vite 开发服务器代理；预览面板启动的进程无权访问 ~/Documents，Vite 需由 shell 启动。
- 2026-12-09T14:12Z [TOOL] Go 测试里 ts.Client() 每次返回同一实例，多个测试客户端需各自复制 http.Client 再设置 Jar，否则 cookie 串号。
- 2026-12-09T14:12Z [TOOL] ego-browser 的 Page.addScriptToEvaluateOnNewDocument 只在当次脚本的 CDP 会话内有效，下一次脚本 reload 后失效 → 页面调用真实 getUserMedia 弹出麦克风权限框，任务空间交由用户控制（id 3）。应在同一次脚本内、点击前用 evaluate 覆盖。
- 2026-12-09T14:12Z [TOOL] 窄于 960px 时原布局隐藏整个频道栏导致无法进房（ego-lite 窗口约 906px 暴露）；已改三档断点。
- 2026-12-09T14:25Z [TOOL] 用户允许麦克风后重试进房：信令成功、ICE 失败（客户端报 could not establish pc connection，LiveKit SIGNAL_SOURCE_CLOSE）。原因：本机 LiveKit 限定 127.0.0.1/lo0，Chromium 不使用回环地址建立 WebRTC 媒体连接。浏览器内实际通话需在 VPS 或经用户同意的本地方案上验证。M1 提交 07dc3b1 CI 全绿。
- 2026-12-09T14:45Z [TOOL] 对访客房间页 reload 会重新挂载试音页并调用真实 getUserMedia；合成麦克风覆盖必须在 reload 前用 Page.addScriptToEvaluateOnNewDocument（同一脚本内）注册，否则会弹权限框（space 4 再次交给用户）。RoomDialog 自动复制链接会写入用户系统剪贴板，测试中应避免。
- 2026-12-09T14:58Z [TOOL] 用户处理权限框后补完 M2 浏览器验证：成员房间页（返回/口令/关闭）、关闭后访客刷新见“房间不存在或已经关闭”、登录页双卡片与房间号校验均正常。“toast 被对话框遮罩盖住”为误判：先前截图拍在淡入动画中；实测 toast 在遮罩之上且清晰。注意 bits-ui 模态打开时 body pointer-events:none，elementFromPoint 不能用来判断视觉层级。localhost 与 [::1] 两个来源麦克风权限均已允许。
- 2026-12-09T15:10Z [TOOL] M3a 完成：lib/audio/volumes.svelte.ts（本地音量/静音，localStorage，LRU 200）、PeerMenu（ContextMenu + Slider）、NetworkBadge（Popover，统计来自发布轨 sender stats + 订阅轨 inbound-rtp 字节差）、Stage 重连变灰；Room 开启 webAudioMix。前端检查全绿、vitest 7/7；需同房他人和媒体连通的交互本机无法验证（ICE 回环限制），留到 VPS。
- 2026-12-09T15:05Z [TOOL] M3b 完成：迁移 00004（messages/reactions）、internal/chat（频道消息经 Hub.Send 推 /ws；房间消息经 RoomService.SendData topic=chat 推送，前端只收 participant 为空的 data）、前端 lib/chat（markdown.ts、conversation.svelte.ts）、ChatPanel/RoomChat/ChatToggle、频道树文字频道。go test（TestM3Chat）与 vitest 全绿；ego-lite 双用户验证了频道收发、渲染与转义、未读、@提醒、表情、删除。
- 2026-12-09T15:05Z [TOOL] 本地开发库原先只有 lumo 和 tester_a；为测试往 .cache/devdata/lumo.db 插了一条一次性邀请码并注册 tester_b（密码在 .cache/devdata/test-accounts）。ego 脚本拿不到外部环境变量，密码用不加引号的 heredoc 在 shell 里展开。
- 2026-12-09T15:25Z [TOOL] M3c-1 进行中（未完成）：已加迁移 00005（settings_audit、sessions_last_seen 索引）、queries/admin.sql（保留清理、存储计数、账号会话/密码/显示名）、internal/settings（Values 默认值与范围、逐项回退解析、Diff、带一分钟缓存的 Get、事务内 Save + 修改记录，有单测）。
- 2026-12-10T01:10Z [TOOL] M3c-1 后端完成：auth.SessionTTL + account.go（/api/me、/me/password、/me/sessions）、internal/admin（设置、预览确认令牌、存储、清理、通知、Janitor：每小时清理、每天 incremental_vacuum + VACUUM INTO 备份轮转）、guest 用 guest_default_perms 并支持匿名建房；TestM3Settings 覆盖。
- 2026-12-10T07:15+08:00 [TOOL] M3c-2 前端完成：SettingsDialog（Tabs：语音=DeviceCheck、外观、按键、账号、管理），appearance store（data-theme、--brand、compact 自定义变体），Hotkeys 组件（PTT/闭麦/闭听，两页共用；房间页之前没有 PTT 处理）。ego-lite 验证管理页预览确认、修改记录、浅色主题、按键与设备列表。消息字节数改为 length(CAST(body AS BLOB))。M3 代码完成，待 VPS 验收弱网与房间聊天推送。
- 2026-12-10T07:15+08:00 [TOOL] 本地开发库把 tester_a 提升为 admin 以测试管理页。
- [PLANS] 下一步 M4：音效板、音乐 Bot、飘屏表情（见 docs/06）。头像上传、图片与音效的保留项随 M4 媒体管线一起做。
- 2026-12-10T07:40+08:00 [TOOL] M4a 飘屏表情（852ce97）、M4b 音效板完成：session 增加 onPeerData/sendData（参与者 data 与服务器 data 分开）；internal/sound（WAV 校验、上传/列表/删除/文件、孤儿清理）、迁移 00006、settings.sound_limit；前端 wav.ts、soundboard store、SoundBoard 面板、Hotkeys 数字键。下一步 M4c 音乐 Bot。
- 2026-12-10T08:10+08:00 [TOOL] M4 代码完成：M4b 音效板（c210210）、M4c part1 lumo-bot（36f3162）、part2 server 转发 internal/music + bot_control 设置 + 前端 PlayBar/MusicButton/闪避。下一步 M5（按 docs/06）；VPS 待验项见 docs/06 M4 状态。
- 2026-12-10T08:25+08:00 [TOOL] M4 完成并 CI 全绿（d17c149，bot-live 1.5 s 76 包）。M5a 聊天图片完成：迁移 00007 attachments、internal/media、settings image_retention_days/media_quota_mb/image_max_kb、session 返回 image_max_kb、ChatPanel 粘贴/拖入/选择。下一步 M5b 30 秒回放。
- 2026-12-10T09:40+08:00 [TOOL] M5 四块代码完成：M5a 图片(ed61715)、M5b 回放(625d900)、M5c 屏幕共享(614d650)、M5d 空间音频。待 VPS 验证：多人听感、回放标记、屏幕共享画面与声音、声像。

- 2026-12-10T15:30+08:00 [TOOL] M7a 后端（12d6e36）：迁移 00008（channels.created_by / expires_at）、space/manage.go（房间增删改 + 图标、频道增删改与权限、每分钟清理到期频道）、PUT/DELETE /api/me/avatar、图标存 data/media/icons、Hub.SendAll/SendUser、WS 事件 spaces.changed / channels.changed、设置 temp_channel_hours。
- 2026-12-10T15:30+08:00 [TOOL] M7b 界面（97b713d）：RoomRail（76px，图标+名字，正在通话的房间绿点）、ChannelTree 分组 +、临时频道剩余时间、SpaceDialog/ChannelDialog/ProfileDialog、登录页单卡片 + 访客口令折叠。随后下线独立临时房间：删 POST /api/rooms、anon_temp_rooms 与匿名限流，测试改用频道口令（helper voiceCode）。旧 temp 口令逻辑（撤销关房、空闲回收）保留到旧口令过期，下个版本删除。
- 2026-12-10T15:30+08:00 [TOOL] 本地开发库新增测试成员 member_m7（密码在 .cache/devdata/test-member.json）、房间“周末开黑”及几个测试频道；ego-browser 任务空间 1。ego-lite 不支持模拟 hover:none 媒体特性。
- 2026-12-10T15:20+08:00 [TOOL] M7c：后端（5834713）admin/users.go（用户列表/详情/改名/角色/停用/重设密码/头像/注销设备、全站口令、操作记录）、迁移 00009 admin_log、oplog 包、Presence.Find；前端 /admin 六页（routes/admin/*）、lib/admin/format.ts、UserDialog，SettingsDialog 去掉管理页，routeFor 拦成员进 /admin。ego-lite 验证守卫、概览、用户详情、改名入记录、房间页。下一步 M7d。
- 2026-12-10T15:50+08:00 [TOOL] M7d：admin/voice.go（/api/rtc/stats 内存统计、/api/admin/online、kick、move 走 WS move + 5 秒兜底移出、DELETE 用户并把房间转给执行者）；Presence 记 since、All、Drop；lk.ErrNotFound（404 时直接从在线列表去掉幽灵）；前端每 10 秒上报统计、收到 move 自动切频道、ChannelTree 拖动、RoomRail 拖动悬停切房间、概览在线表、UserDialog 删除。TestM7Voice 覆盖。
- 2026-12-10T15:50+08:00 [DISCOVERIES] ego-lite 里本地 WebRTC 媒体连不通（LiveKit 日志 removing participant without connection，手动进房也卡“连接中”），信令和移动通知正常；真实入会到 VPS 验证。
- 2026-12-10T16:20+08:00 [TOOL] M7e：POST /api/rtc/echo-token（echo_<uid> 房间，presence 跳过 EchoPrefix）；lib/rtc/echo.ts + onset-worklet.js（DeviceCheck“测语音延迟”）；session：leave 先复位后断开、connect 不等旧房间、prefetch 令牌 60 秒、发布与播放并行、joinMs 显示在 NetworkBadge；旧房间事件用 mine() 守卫。ego-lite 验证悬停预取复用、回声测试失败路径。
- 2026-12-10T16:20+08:00 [DECISIONS] 回声测试用浏览器双身份回环代替机器人回放（同一路径、无需 bot 和麦克风）；低延迟模式不做：Chrome jitterBufferTarget 只能抬高下限；Opus 10 ms 待 VPS 数据。
- 2026-12-10T16:45+08:00 [TOOL] v0.2.0 发布：5fbf8a8 Prepare v0.2.0（README、compose.1panel 三处镜像），标签 v0.2.0，release 工作流成功，GHCR 两个镜像均有 v0.2.0，GitHub Release 附 compose.1panel.yaml。待用户在 VPS 升级并用回声测试、进房用时量数据。
- 2026-12-10T20:45+08:00 [USER] 要求加降噪压键盘声，选定 RNNoise（浏览器端，VPS 零开销）。
- 2026-12-10T20:45+08:00 [CODE] RNNoise 接入：gate-worklet.js 直接 WebAssembly.instantiate @jitsi/rnnoise-wasm@0.2.1 的 rnnoise.wasm（压缩导出名 c=memory d=ctors f=create g=malloc j=process_frame，导入 a.a=resize_heap a.b=memcpy_big，升级包必须重核）；prefs 新增 denoiseEngine（rnnoise 默认 | browser），noiseSuppression 仍是总开关；DeviceCheck 新增“降噪 关闭/基础/增强”。门限：增强档下需 vad≥0.8，或 vad≥0.15 且电平过阈值连续 5 帧。
- 2026-12-10T20:45+08:00 [DECISIONS] 不用 shiguredo 2025（4.8 MB，RNNoise 0.2 模型，有键盘声回退 issue）与 sapphi-red（丢弃 VAD）；DeepFilterNet3 延迟约 40 ms 暂不做。
- 2026-12-10T20:45+08:00 [DISCOVERIES] node 仿真（say 合成语音 + 合成键盘声）：额外延迟 928 样本 = 19.3 ms；人声能量 0.0 dB；RNNoise 只把键盘声压约 6 dB，主要收益在门限：只有键盘声时误开门 99.6% → 0%；静音后擦音起音开门 29–48 ms（单用 vad≥0.5 时是 69–77 ms）；白噪声只衰减 2–12 dB（有增益下限）。
- 2026-12-10T20:45+08:00 [TOOL] web lint/check/40 个测试全绿，build 输出 rnnoise.wasm 112 KB。浏览器面板启动 dev server 被 macOS 权限拦截（Operation not permitted）→ 未在浏览器里实测 worklet 加载 wasm 与设置页界面。已提交 b2f0266。
- 2026-12-10T21:10+08:00 [TOOL] v0.3.0 发布：dc17c2e Prepare v0.3.0（README 降噪特性、compose.1panel 三处镜像），标签 v0.3.0，ci 与 release 成功，GHCR 两个镜像均有 v0.3.0，GitHub Release 附 compose.1panel.yaml（中文说明含启用位置）。待 VPS 上实测降噪听感、起音、浏览器加载 wasm。
- 2026-12-12T00:30+08:00 [TOOL] body 自带背景色会盖住 -z-10 的 fixed 壁纸层（负 z-index 画在块级背景之前）→ 底色只放 html。浏览器面板 preview_start 仍因 macOS 权限无法在 Documents 下启动进程，改为 Bash 后台起 bin/lumo、vite、livekit 后用面板打开 localhost；本地进语音仍停在“连接中”（回环 ICE），舞台用 `import('/src/lib/rtc/session.svelte.ts')` 注入假 peers 验证。SvelteKit 3 的 replaceState 返回 Promise，需 void。
- 2026-12-12T00:46+08:00 [TOOL] 网易云实测（本机，只读）：匿名 cloudsearch / song url v1 / v6 playlist / qrcode unikey 均正常；“周杰伦”前 20 首 3 首可播、17 首判为 vip_required；地址在 m701/m801.music.126.net；经 publicOnly 下载 + ffmpeg 转码读出 Opus 正常。register/anonimous（weapi）返回 code 400，匿名令牌拿不到但不影响上述接口 → 已删掉匿名注册。手动复测：LUMO_NCM_LIVE=1 go test -run 'TestLive' ./internal/ncm/ ./internal/dj/。

- 2026-12-12T23:36+08:00 [TOOL] Edge 用户掉线：livekit-client 2.26.2 在 connect 后无条件监听 window `freeze` 并调用 disconnect()（不受 disconnectOnPageLeave 控制）；Edge 睡眠标签页/内存压力会冻结后台标签。旧代码 Disconnected 一律 leave() 不重进。已加 rejoinLater 退避重进（被踢/房间关闭/DUPLICATE_IDENTITY 除外），dev 下手动 emit Disconnected 验证通过；真实 Edge 冻结未实测（UNCONFIRMED，可在 VPS LiveKit 日志看离开原因是否 CLIENT_REQUEST_LEAVE）。
- 2026-12-12T23:36+08:00 [TOOL] 内存/CPU 实测（ego-lite，1021×690@2x，生产构建，vite preview 4173）：合成层 6 块 42.8 MB → 4 块 21.4 MB（壁纸层 fixed→absolute 去掉两块全屏层）；页面占 GPU 进程内存约 98 → 62 MB（噪声大）；桌面空闲渲染进程 CPU 5.1% → 1.0%、音频服务 1.4% → 0%（旧代码试音页一闪即开麦并永不释放，RNNoise 常驻）。JS 堆仅约 10 MB，不是瓶颈。
- 2026-12-12T23:36+08:00 [TOOL] 测量注意：rebuild 会让正在跑的 vite preview 崩（输出目录被清），需重启；ego 的 addScriptToEvaluateOnNewDocument 每次脚本都要重新注册（本轮有一次忘了，可能调用了真实 getUserMedia）；ego newPage 不会让原标签变 hidden，用页面内覆盖 document.hidden 模拟；合成音频不算采集，AudioContext 无用户激活时停在 suspended。
- 2026-12-13T11:59Z [CODE] 闪避明显延迟的根因：livekit-client RemoteAudioTrack.setVolume 在 webAudioMix 下是 gain.setTargetAtTime(v, 0, 0.1)（时间常数 100 ms），叠加 40 ms 轮询 + 150 ms 线性下压，实际压到位约 400–500 ms；页面在后台时主线程定时器还会被节流。
- 2026-12-18T12:16+08:00 [TOOL] 客户端调研（官方文档 / crates.io / tauri 2.13.1 源码）：Tauri backgroundThrottling 在 Windows 不支持（仅 macOS14+/iOS17+）；tauri-plugin-global-shortcut 在 Windows 用 RegisterHotKey（吞键）且 Released 靠 10 ms 轮询 → 不能做游戏内 PTT；tauri ≥2.12 有 on_permission_request（无来源参数，需读 webview.url()）；运行时只有 add_capability、无移除接口 → 换站点需重启；Azure Artifact Signing 个人开发者仅限美国 / 加拿大；LiveKit Rust SDK 0.14.0 含 APM 与 desktop_capturer；wry 0.58 最小化不改 WebView2 IsVisible，hide() 是否改为 false UNCONFIRMED；贴靠布局在自绘标题栏下能否补回 UNCONFIRMED。
- 2026-12-18T12:20+08:00 [TOOL] gh 查询：仓库 Alumos/LumoSpeak 现为 PUBLIC（取代 OUTCOMES 中 2026-12-09 "私有仓库"的记录）。
- 2026-12-18T14:25+08:00 [CODE] 后端零改动已核实：CSRF 为双重提交（`/api/session` 响应体含 csrf）；`/ws` 用 coder/websocket v1.8.16，Origin 为空直接放行；SameSite 对原生客户端无影响。
- 2026-12-18T14:25+08:00 [TOOL] LiveKit Rust SDK `livekit` 0.14.0（源码核实）：NativeAudioSource（queue_size_ms=0 直通，10 ms 帧）、TrackPublishOptions 有 dtx/red/max_bitrate、NativeAudioStream 输出 NetEq 后 10 ms PCM（默认队列 10 帧）、PlatformAudio 无逐路音量、APM 需自喂 reverse 流、data topic 与服务器消息（participant=None）、属性事件、DisconnectReason、get_stats 均支持；Windows 屏幕共享软件编码、无系统声音采集；预编译 libwebrtc 约 114 MB。cpal 无 IAudioClient3；wasapi 0.28 有 initialize_shared_audio_stream 与进程 loopback。
- 2026-12-18T14:25+08:00 [TOOL] 界面框架：Slint 1.19.1（1.19 修 Windows 空闲耗电；Royalty-free 2.0 需署名；Mica / 点击穿透需 unstable winit 访问器拿 HWND）；gpui 0.3.0 + gpui-kit 1.0.0（Mica、输入法成熟，但有窗口时 vsync 按刷新率空转，修复 PR 未合并；下游应用空闲 105–153 MB）；两者都无可信的桌面内存公开数据 → D0 实测。仓库 LICENSE 为 MIT。
- 2026-12-20T16:10+08:00 [USER] 通话 1 小时以上后，多名用户不定时单人掉出频道，刷新可恢复（非同时掉线）。[CODE] 代码审查排除：前端无无界增长（回放为 30 秒环形缓冲约 2.9 MB、ducker 节点增删对称、stats/聊天有界）；服务端无定时踢人，会话 30 天，rtc-token 满员对自己豁免；/rtc ReverseProxy 与 http.Server 无会切断已升级 WS 的超时；/api/rtc/stats 与 Hub 队列有界。疑点：按代码，意外断开应走 rejoinLater 自动重进，"需刷新"说明断开原因落在不重进的三类（PARTICIPANT_REMOVED/ROOM_*/DUPLICATE_IDENTITY）或重进卡住——UNCONFIRMED，待掉线者界面提示、浏览器控制台与 VPS LiveKit 日志中的离开原因。小问题（不致掉线）：reset() 清 panners 未 disconnect；Replay.srcs 在重进时不清理。
- 2026-12-20T16:30+08:00 [USER] 站点套了腾讯云 EdgeOne CDN。[TOOL] 官方文档（1552/73071，2025-06-26 更新）：EdgeOne WebSocket 超时为空闲超时（无数据收发即断），上限 300 秒，未写总时长上限；LiveKit v1.13.11 信令每 5 秒 ping（pkg/rtc/participant.go:92），/ws 每 25 秒 ping，空闲超时不会断信令。[CODE] 疑点：connect() 重进时把任何 4xx 视为"明确拒绝"（session.svelte.ts 的 refused），CDN 的 WAF/CC 拦截或 429 也会让重进永久放弃，提示"出了点问题，稍后再试"，与"刷新可恢复"吻合——UNCONFIRMED，待 EdgeOne 安全日志/掉线提示确认。
- 2026-12-20T17:30+08:00 [TOOL] 掉线修复 + 全仓精简完成（未提交）：ApiError.refused（只信带错误码的 4xx、429 除外）替换重进时"任何 4xx 都放弃"；session.unhook() 修重连时 panner/回放 tap 泄漏。死代码：x/tools deadcode（server/bot）与前端引用统计均无（ncm.DecryptEAPI 为跨包测试辅助，保留）。服务端：staleBackups 修 backups() 双读可能越界；口令进频道单次查询；WS sub 去 N+1（VoiceRooms 直接给 ChannelID）；auth 改用 settings.Service（删 GetSetting/DeleteExpiredSessions 查询）；httpx.Internal、User.SiteAdmin、Presence.Member、media.SweepDir/ServeFile/IDRe 收拢重复；5 对纯转调包装合并；settings 整数项改 intFields 表驱动（TestIntFieldRanges 对照旧范围，变异测试可抓）。Bot：ncmOn 包装、defVolume/m.all()、joinCookie。前端：errorText/fail 统一 34 处错误提示、admin 概览只轮询 online、bytes()、wsOrigin()、subscribe()。make check 全绿、make web 成功；59 文件 +531/−698。未做（后续）：网易云 URL 缓存、seek 不重下、echo 共用 AudioContext、ducker/回放共用 MediaStreamSource、persisted() 存储统一、音乐 playhead/run 去重、sync.Once 限流器、tmp+rename 去重、SaveIcon 权限。
- 2026-12-20T17:05+08:00 [TOOL] v0.4.3 发布：50edcdb（CDN 拦截/限流时继续重进 + 全仓精简）、6a7a633 Prepare v0.4.3（两份 README 版本行、compose.1panel 三处镜像），轻量标签 v0.4.3；ci 与两个 release 全绿，GHCR lumospeak / lumospeak-bot 均有 v0.4.3；GitHub Release 手动创建并附 compose.1panel.yaml（release 工作流只推镜像，不建 Release）。下一步：用户在 VPS 升级后关 EdgeOne 直连对照测试，记录掉线时间与提示文字；仍掉线则查 VPS LiveKit 日志 reason。
- 2026-12-27T08:56+08:00 [TOOL] 网易云 eapi /api/song/lyric/v1 不登录可用：lrc、tlyric 为 LRC 文本，开头混有 {"t":0,"c":[…]} 的制作人员 JSON 行；纯音乐带 pureMusic，未收录带 uncollected。
- ~~2026-12-27T08:56+08:00 [CODE] 语音偏好整份存在 localStorage `lumo.voice`：以前存过任何一项的浏览器都带着 duck:true，新默认值对它们不生效，也分不清是否本人选择。未做迁移，待用户决定。~~ → 2026-12-27T09:00+08:00 已被用户决定取代：老用户也一次性重置为关闭（见 DECISIONS）。

## [OUTCOMES]
- 2026-12-09T13:24Z [TOOL] M0 代码完成并本地验证通过；未验证：~~Docker 镜像构建~~（13:42Z CI 已验证）、VPS 实机 compose 部署与 CDN 回源（M0 验收项）。仓库尚未 git init。
- 2026-12-09T13:33Z [TOOL] git init（分支 main），首次提交 40bd176（93 个文件，已确认无密钥/缓存/数据入库）；尚无远程仓库，未推送。
- 2026-12-09T13:36Z [USER] 授权创建仓库 → [TOOL] gh 创建私有仓库 https://github.com/Alumos/LumoSpeak 并推送 main；镜像 ghcr.io/alumos/lumospeak（私有，VPS 需 docker login ghcr.io）。首个 CI/release 运行结果见下一条。
- 2026-12-09T13:42Z [TOOL] 首次 CI 全绿（web/go/image）；release 推送 ghcr.io/alumos/lumospeak:latest 与 sha-188d907（amd64+arm64 manifest list）。M0 剩余验收：VPS 上 docker compose up -d、CDN 回源。
- 2026-12-09T14:12Z [TOOL] M1 代码完成、全部检查通过；未验证：浏览器内两人同房实际通话（被麦克风权限框中断，等用户处理）、两城市 30 分钟验收。
- 2026-12-09T14:45Z [TOOL] M2 代码完成、全部检查通过；未验证：浏览器内成员房间页/关闭房间/登录页卡片（被权限框中断）、VPS 上 ≤20 秒进房验收。
- 2026-12-12T00:46+08:00 [TOOL] 网易云点歌 + 音乐面板完成（未提交）：make check 全绿（42 个前端测试；bot ncm/dj、server TestM4Bot 扩展）。浏览器验证：后台扫码页生成二维码并轮询、迷你播放条、完整面板、真实网易云搜索、VIP 报错、粘贴歌单分享文案（本机 Bot 进房因回环 ICE 超时，前端得到“Bot 没能进入房间”且不卡住）、手机宽度。未验证：真实扫码登录与会员歌播放、Bot 在 LiveKit 房间里实际出声（需 VPS / CI bot-live）。
- 2026-12-12T23:36+08:00 [TOOL] 掉线修复 + 内存优化完成（未提交）：意外断开自动重进；全页共用一个 48 kHz AudioContext（lib/audio/context.ts，空闲 suspend）；麦克风按持有者计数释放（holdMic，试音页后台 30 秒放手）、ensureMic 并发只建一次；闭麦/PTT 未按下时跳过 RNNoise；电平共用一个 rAF 且值不变不写；说话光环改 transform；`.glass .glass` 去模糊；壁纸缓存最多 3 张。web lint/check/43 测试全绿；docs/02、03 已更新。未验证：真实 Edge 冻结、真人多人通话下的听感与 GPU 占用。
- 2026-12-12T23:53+08:00 [TOOL] v0.4.1 发布：92fd29e（Edge 掉线自动重进 + 内存/CPU 优化）、1f532f1 Prepare v0.4.1（README 版本行、compose.1panel 三处镜像），标签 v0.4.1（轻量标签，v0.4.0 是附注标签），ci 与 release 全绿，GHCR 两个镜像均有 v0.4.1，GitHub Release 附 compose.1panel.yaml。待 VPS 升级后看 Edge 用户离开原因与自动重进。
- 2026-12-13T11:59Z [TOOL] 闪避低延迟改造完成（未提交）：前端 lint/check/44 个测试/构建通过（duck-worklet.test.ts 验证 50 ms 内压到 25%、保持、恢复、关闭开关）；未验证：浏览器里真实手感（需真人说话 + Bot 播放）。
- 2026-12-13T12:07Z [TOOL] v0.4.2 发布：7fc4f09（闪避移到音频线程）、9cf3d63 Prepare v0.4.2（README 版本行、compose.1panel 三处镜像），轻量标签 v0.4.2，ci 与 release 全绿，GHCR 两个镜像均有 v0.4.2，GitHub Release 附 compose.1panel.yaml。用户自行升级部署；待验证浏览器里的闪避手感。
- 2026-12-18T13:00+08:00 [TOOL] 新增 apps/desktop/（16 个 Markdown，约 1380 行），同步 README / README.zh-CN 路线图 M6 行、docs/06 M6 状态、AGENTS.md 入口；相对链接脚本校验全部有效。纯文档改动，未运行构建 / 测试；未提交。
- 2026-12-18T14:25+08:00 [TOOL] apps/desktop 文档 0.2：重写 README、01/02/03/04/05/06/07/08，调整 00；新增 ADR 0006–0011，0001/0002/0004/0005 标记为被 0006 取代；根 README 两版 M6 行改为全原生。链接与章节引用脚本校验通过。纯文档，未提交。
- 2026-12-27T08:56+08:00 [TOOL] 分支 Alumos/netease-lyrics-quality 三个本地提交（闪避默认关、播放进度基准、逐行歌词加翻译），未推送。经 scripts/hostenv.sh：web lint/check/51 个测试、两个 Go 模块 gofmt/vet/staticcheck/test -race、make web server bot 全过；无界面 Chrome 用模拟数据验证桌面与手机宽度。未验证：真实 LiveKit 房间（CI bot-live 需推送后才跑）、真机触屏、Safari / Firefox。已知：播放中途网络卡顿超过 200 ms 时进度仍会比声音快（player.go stream 不追赶）。
- 2026-12-27T09:00+08:00 [TOOL] 闪避一次性重置完成（同分支第 4 个本地提交，未推送）：web 格式 / lint / check / 61 个测试 / 构建全过；未在真实老用户浏览器上验证。
