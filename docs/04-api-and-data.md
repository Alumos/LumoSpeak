# 04 · 接口与数据

## 1. 数据模型（SQLite）

ID 一律使用 ULID（文本类型，按时间可排序）。时间使用 UTC 毫秒整数。

```sql
users          (id, username UNIQUE, display_name, avatar_url, pw_hash,
                site_role  -- owner|admin|member
                , created_at, disabled_at)
sessions       (id, user_id, token_hash UNIQUE, ua, ip, created_at, last_seen_at, expires_at)
invites        (code UNIQUE, created_by, max_uses NULL -- NULL=不限, used_count,
                expires_at NULL, revoked_at, created_at)
invite_uses    (code, user_id, used_at)

spaces         (id, name, icon -- 图标 URL（/api/media/icons/…），空 = 首字, owner_id, created_at)
space_members  (space_id, user_id, role -- admin|member, joined_at, PRIMARY KEY(space_id,user_id))
channels       (id, space_id, kind -- text|voice, name, position, group_name,
                user_limit, voice_quality -- standard|hd, created_at,
                created_by NULL, expires_at NULL -- 空 = 永久；到期后每分钟清理一次)
admin_log      (id, at, actor_id NULL, actor_name, action, target, detail) -- 管理操作记录，保留一年

join_codes     (code PRIMARY KEY, pw_hash NULL,
                target_kind -- temp|channel, channel_id NULL, room_name,
                title, created_by NULL, max_guests, guest_perms -- JSON,
                expires_at, revoked_at, created_at)
guests         (id, join_code, nickname, token_hash UNIQUE, ip, created_at, expires_at, kicked_at)

messages       (id, channel_id NULL, room_name NULL,          -- 二选一
                author_kind -- user|guest|bot, author_id, body, reply_to,
                created_at, edited_at, deleted_at)
reactions      (message_id, author_id, emoji, PRIMARY KEY(message_id,author_id,emoji))
attachments    (id, message_id, uploader, ext, bytes, width, height, created_at)  -- 聊天图片；上传时 message_id 为空，发消息时挂上

sound_clips    (id, space_id, name, icon, file_path, duration_ms, uploaded_by, created_at)
settings       (key PRIMARY KEY, value)
               -- registration_mode, temp_channel_hours, icp（备案号，空 = 不显示）,
               -- 保留与配额（管理后台可调，括号内为默认值，0 表示永久）：
               -- message_retention_days(180), image_retention_days(30), temp_channel_hours(24),
               -- media_quota_mb(1024), image_max_kb(300), sound_clips_per_space(60),
               -- temp_room_idle_minutes(30), session_ttl_days(30), backup_keep(7)
               -- 外观：wallpaper(true，房间背景图总开关), wallpaper_url(空 = 默认 api.paugram.com/wallpaper/，
               -- 只收 https，≤512 字符，不能带账号密码和 #), glass_blur(12，0–40 px), glass_opacity(60，10–100 %)
settings_audit (id, key, old_value, new_value, changed_by, changed_at)  -- 设置修改记录
```

### LiveKit 房间命名

| 类型 | room_name |
| --- | --- |
| 常驻语音频道 | `ch_<channel_id>` |
| 临时房间（M7 前发出的旧口令，到期后消失） | `tmp_<join_code>` |

## 2. 身份与令牌

### 2.1 浏览器 ↔ lumo-server

| 主体 | 凭据 | Cookie |
| --- | --- | --- |
| 成员 | 会话令牌（32 字节随机数，库中存 SHA-256） | `lumo_s`，HttpOnly、Secure、SameSite=Lax，30 天 |
| 访客 | 访客令牌（同上） | `lumo_g`，Path=`/api/guest`，12 小时 |

所有写操作要求请求头带 `X-Lumo-CSRF`，取值来自 `GET /api/session` 返回的 csrf 值（双提交校验）。

### 2.2 lumo-server → LiveKit 访问令牌

客户端从 API 拿到短期 JWT（TTL 10 分钟，只用于建立连接；连接期间由 LiveKit 自动刷新）后连接 LiveKit：信令走与当前页面同源的 `wss://<当前地址>/rtc`（IP:7881 或 CDN 域名均可，前端无需配置），媒体按 ICE 候选中的 IP 直连 UDP 7881。

| 身份 | identity | 授权 |
| --- | --- | --- |
| 成员 | `u:<user_id>` | `roomJoin`、`canSubscribe`、`canPublish`（来源限 microphone、screen_share、screen_share_audio）、`canPublishData` |
| 管理员 | `u:<user_id>` | 同上，并在 metadata 标记 `role:admin`；管理操作走 API，不直接使用 `roomAdmin` |
| 访客 | `guest:<guest_id>` | 由 `guest_perms` 决定；最少为 `roomJoin` + `canSubscribe` |
| Bot | `bot:dj` | `canPublish`（只限 microphone 来源，立体声）、`canPublishData`、`canUpdateOwnMetadata`（播放状态写在 attributes `lumo.dj`）、`canSubscribe=false`、`hidden=false`；令牌由 lumo-bot 用同一对 LiveKit 密钥自己签发 |

参与者 metadata（JSON）：`{"kind":"user|guest|bot","role":"member|admin","avatar":"...","replay":false}`

## 3. HTTP API

前缀 `/api`，请求和响应均为 JSON。错误格式统一为 `{"error":{"code":"bad_password","message":"密码不对，再试一次"}}`。

### 3.1 账号

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/session` | 当前身份（成员 / 访客 / 匿名）、csrf、`setup_required`（站点是否还没有站长）、`registration`（`invite` 默认 / `open` / `closed`，来自 settings 表的 `registration_mode`）、`image_max_kb`、`icp`（备案号，有值时返回，未登录也返回，登录页底部显示并链接到 beian.miit.gov.cn）、`look`（`{wallpaper, wallpaper_url, glass_blur, glass_opacity}`，站点外观默认值，未登录也返回） |
| POST | `/setup` | `{token, username, display_name?, password}`：用初始化令牌创建站长并登录；已有站长时返回 409 |
| POST | `/auth/register` | `{username, display_name, password, invite?}`：邀请码不区分大小写、忽略空格和横线，使用次数在同一事务里原子扣减；注册后自动加入站点上的所有社区 |
| GET | `/invites` | 邀请码列表（站长和管理员） |
| POST | `/invites` | `{max_uses, expires_hours}`（0 = 不限）→ `{code, ...}`，8 位，不含 0 O 1 I L |
| DELETE | `/invites/{code}` | 作废邀请码 |
| POST | `/auth/login` | `{username, password}` |
| POST | `/auth/logout` | 注销当前会话 |
| GET | `/me/sessions` · DELETE `/me/sessions/{id}` | 登录设备列表 `[{id, ua, ip, created_at, last_seen_at, current}]`；可让某台设备下线 |
| PATCH | `/me` | `{display_name}`（1–32 字）→ `{user}`。头像随 M4 媒体管线一起做 |
| POST | `/me/password` | `{old_password, new_password}`：旧密码不对 401；与登录共用限流；成功后其他设备全部下线，当前设备保持登录 |

会话 `session_ttl_days`（默认 30）天不用即过期，每次使用（最多每小时写一次库）顺延。

### 3.2 社区与频道

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/spaces` | 我能看到的房间（界面叫“房间”，代码叫 space；所有注册用户都在所有房间里） |
| POST | `/spaces` · PATCH/DELETE `/spaces/{id}` | 仅管理员。`{name}` 1–24 字；新房间自带“闲聊”“语音”两个频道并加入所有用户；最后一个房间不能删 |
| PUT/DELETE | `/spaces/{id}/icon` | 仅管理员。请求体是图片本身（浏览器裁成正方形，WebP / JPEG，≤ 256 KB、边长 ≤ 512），换图时删旧文件 |
| PUT/DELETE | `/me/avatar` | 自己的头像，规则同上 |
| GET | `/spaces/{id}/channels` | 频道树，附带每个语音频道的在线成员快照；每个频道带 `created_by`、`creator_name`、`expires_at`（毫秒，0 = 永久）、`can_manage` |
| POST | `/spaces/{id}/channels` | `{kind, name, hours?, user_limit?, voice_quality?}`。管理员：`hours` 0 = 永久，最长一年。普通用户：忽略这些参数，建的是临时频道（`temp_channel_hours` 后删除），每人同时最多 3 个，超出 409 |
| PATCH/DELETE | `/channels/{id}` | 管理员可改所有字段、删除任意频道；创建者只能给自己的临时频道改名或删除。删除语音频道时同时删除 LiveKit 房间（里面的人被断开），消息和访客口令级联删除 |
| POST | `/channels/{id}/rtc-token` | → `{token, room, identity, voice_quality}`。房间名 `ch_<channel_id>`，身份 `u:<user_id>`，令牌 10 分钟有效，可发布 microphone / screen_share / screen_share_audio；频道满员时 409 `channel_full` |
| POST | `/rtc/echo-token` | 回声测试 → `{send, recv}`：房间 `echo_<user_id>`，身份 `echo:send`（只能发 microphone）和 `echo:recv`（只能收、隐身），2 分钟有效。`echo_` 房间不计入在线状态 |
| GET | `/channels/{id}/messages?before=<id>&limit=50` | 文字频道历史消息，按时间正序返回，每条带 `reactions: {emoji: [identity…]}`；`limit` ≤ 100 |
| POST | `/channels/{id}/messages` | `{body, reply_to?, images?: [id]}` 发送消息：去掉首尾空白后 0–2000 字（没有图片时至少 1 字）；最多 4 张图，必须是自己上传、尚未发出的；每人 10 秒最多 20 条（发消息和点表情合计）。每条消息带 `images: [{id, url, w, h}]` |
| POST | `/channels/{id}/images`、`/rooms/{room}/images`、`/guest/images` | 请求体就是图片本身（浏览器已压缩成 WebP 或 JPEG，长边 ≤ 1600）：服务端读文件头校验格式和尺寸，超过 `image_max_kb` 返回 413；每人每分钟 10 张。返回 `{id, url, w, h}`，一小时内没发出去的自动删除 |
| GET | `/media/{id}.webp`、`/media/{id}.jpg` | 图片文件，按不可猜的 ID 公开，`immutable` 长期缓存、`nosniff`。存放在 `data/media/images/` |
| GET/POST | `/rooms/{room}/messages` | 语音房间侧边聊天（`ch_*` 或 `tmp_*`），能进这个房间的成员可读写 |
| POST | `/messages/{id}/reactions` | `{emoji, on}`，表情限 👍 😂 🔥 ❤️ 😮 👀 |
| DELETE | `/messages/{id}` | 软删除：作者本人，或社区管理员、站点管理员（房间消息为房间管理者） |

新社区默认带一个文字频道"闲聊"；旧库启动时会自动给没有文字频道的社区补一个。作者记为 LiveKit 身份（`u:<id>` / `guest:<id>`）加发言时的名字快照。

### 3.3 房间口令与访客

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/channels/{id}/join-codes` | 为常驻频道生成访客口令（社区管理员或站点管理员）`{password?, ttl_hours?(≤720), max_guests?}`；`GET` 同路径列出有效口令 |
| DELETE | `/join-codes/{code}` | 作废口令（创建者、社区管理员或站点管理员）：凭它进来的在线访客立即被移出，频道本身不受影响（旧版临时房间连同 LiveKit 房间一起关闭） |
| GET | `/join/{code}` | 公开接口：`{code, title, kind, needs_password, member_count, expires_at, can_manage}`；口令不存在、过期、作废都返回同一个 404；每个 IP 每分钟 30 次 |
| POST | `/join/{code}/rtc-token` | 已登录成员凭口令进房（无需密码），身份仍为 `u:<user_id>` |
| POST | `/guest/join` | `{code, password?, nickname}` → 设置 `lumo_g` Cookie，返回 `{id, nickname, code, title, perms}`；进房令牌另由 `/guest/rtc-token` 获取。昵称 1–24 字 |
| GET | `/guest/session` | 当前访客身份；失效时 401 并清除 Cookie |
| POST | `/guest/rtc-token` | 访客获取进房令牌（被踢、过期或口令作废后返回 401） |
| POST | `/guest/leave` | 放弃访客身份 |
| POST | `/guest/upgrade` | 访客原地注册：`{username, password, display_name?, invite?}`，规则同 `/auth/register`；成功后改发 `lumo_s`，并把房间里该参与者的元数据改为成员（身份不变，下次进房起为 `u:<id>`） |
| GET/POST | `/guest/messages` | 访客读写自己所在房间的聊天；访客权限 `chat` 为假时 403 |
| POST | `/guest/messages/{id}/reactions` | 访客点表情（只能针对本房间消息；访客不能删消息） |
| POST | `/rooms/{room}/replay`、`/guest/replay` | `{on}` 回放缓存标记：服务器经 RoomService `UpdateParticipant` 把自己的参与者 attribute `replay` 设为 `"1"` 或删掉。客户端令牌没有 `canUpdateOwnMetadata`，标记只能由服务器写，所以开着缓存就藏不住。还没进房返回 409 |
| POST | `/rooms/{room}/kick` | `{identity}` 踢出参与者：能进这个房间的成员都可以踢访客（访客记录同时作废）；踢成员需要社区管理员、站点管理员或临时房间创建者 |

### 3.4 音效板与 Bot

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/spaces/{id}/sounds` | 社区成员：`[{id, name, duration_ms, mine}]` |
| POST | `/spaces/{id}/sounds` | multipart：`name`（1–20 字）+ `file`（24 kHz 单声道 16 位 PCM WAV，≤ 5 秒、≤ 300 KB，否则 400 `bad_audio`）；达到 `sound_limit` 时 409；每人每分钟 10 次 |
| DELETE | `/sounds/{id}` | 上传者本人，或社区 / 站点管理员 |
| GET | `/sounds/{id}.wav` | 文件，公开（ID 不可猜，房间里的访客也要能播放），`Cache-Control: public, max-age=31536000, immutable`，可走 CDN。存放在 `data/media/sounds/`，每天清理库里没有记录的孤儿文件 |
| GET | `/rooms/{room}/bot` | 播放状态 `{present, now, queue, paused, loading?, volume, mode, can_prev, notice, control}`；`control` 表示自己能否控制。歌曲条目 `{id, kind: lib|url|ncm, title, artist?, cover?, by, dur_ms}`；`mode` 为 `off|all|one`；`notice {id, text}` 是要提示所有人的消息（如某首播放失败被跳过），客户端按 id 去重。没部署 Bot 时 503 `bot_disabled` |
| GET | `/rooms/{room}/bot/library?q=` | 搜索本地曲库（路径子串，最多 50 条）：`[{id, title}]` |
| GET | `/rooms/{room}/bot/netease?q=` | 搜索网易云单曲（最多 30 条）：`[{id, title, artist, album, cover, dur_ms, tag}]`，`tag` 为 `VIP|付费|无版权` 表示多半播不了。要有点歌权限；每人每分钟 60 次 |
| GET | `/rooms/{room}/bot/lyrics` | 当前曲目的歌词：`{id, synced, lines: [{t, text, tr?}]}`。`id` 是队列条目 ID（切歌后据此丢掉旧结果），`t` 为毫秒，`tr` 为翻译；`synced=false` 表示没有时间轴。没在播、不是网易云的歌、纯音乐或没有歌词时 `lines` 为空。能进房就能看，不需要点歌权限；网易云连不上时 502 / 503 |
| POST | `/rooms/{room}/bot` | `{action, ...}`：`play {kind: lib|url|ncm, ref, next?}` 点歌（Bot 不在就自动进房；不带 ref 为继续；`next` 插到下一首）。`ncm` 的 ref 是歌曲 ID、歌曲 / 歌单链接、`163cn.tv` 短链或分享文案；`url` 的 ref 若是网易云链接也按网易云处理。播不了时 422 `ncm_vip_required|ncm_no_copyright|…`，风控或连不上 503。成功返回状态外加 `note`（如“已加入歌单《x》的 30 首，跳过 5 首播不了的”）。其余指令：`pause`、`skip`、`prev`、`seek {ms}`、`volume {volume: 0–1}`、`mode {mode: off|all|one}`、`shuffle`、`clear`、`reorder {id, to}`、`remove {id}`、`join`、`leave`。点歌人取服务端身份；`bot_control=admins` 时只有房间管理员可用，访客还要口令有 `music` 权限；每人每分钟 30 条 |
| GET/POST | `/guest/bot`、GET `/guest/bot/library`、GET `/guest/bot/netease`、GET `/guest/bot/lyrics` | 访客版（访客 Cookie 只发往 `/api/guest`），房间即访客所在房间 |
| GET | `/admin/netease` | 站长 / 管理员：网易云账号 `{logged_in, nickname, avatar, vip}` |
| POST | `/admin/netease/qr` | 生成扫码登录：`{key, url}`，前端把 `url` 画成二维码 |
| GET | `/admin/netease/qr?key=` | 轮询：`{status: waiting|scanned|confirmed|expired}`。`confirmed` 时 lumo-server 把 Cookie 写进 `data/netease-cookie.txt`（0600），不返回给浏览器，记操作记录 `netease.login` |
| DELETE | `/admin/netease` | 退出：删除 Cookie 文件并通知 Bot，记 `netease.logout` |

播放状态由 Bot 写在自己参与者的 attributes `lumo.dj` 里，房间里所有人直接从 LiveKit 收到（含晚进来的人），不经过 `/ws`。客户端按收到状态的本地时刻推算播放进度：`pos_ms` 是发布那一刻的位置，所以有人进房时 Bot 会重新发布一次；取歌、转码还没出声时带 `loading: true`，进度停在 `pos_ms`，写出第一个音频包时去掉并重新起算。

### 3.5 内部接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/hooks/livekit` | LiveKit webhook（完整路径 `/api/hooks/livekit`），由 LiveKit 在 compose 内部网络调用；签名校验失败一律返回 404 |
| GET | `/healthz` | 健康检查（明文 HTTP 访问也不跳转，供容器健康检查使用） |

lumo-bot 的内部接口（`BOT_INTERNAL_URL`，默认 `http://lumo-bot:8090`，只在 compose 网络内）：`GET /rooms/{room}`、`POST /rooms/{room}`、`GET /library?q=`、`GET /netease/search?q=`、`GET /netease/account`、`POST /netease/qr`、`GET /netease/qr?key=`（确认时响应里带 `cookie`，由 lumo-server 落盘；Bot 的数据目录只读）、`DELETE /netease/login`、`GET /healthz`。除 healthz 外都要带 `Authorization: Bearer <JWT>`：用 LiveKit 密钥签发、`sub=lumo-server`、有效期 1 分钟。

## 4. WebSocket `/ws`

成员连接后订阅所在社区；访客连接后只订阅自己的房间。消息信封：`{"t":"<type>","d":{...}}`。

### 服务端 → 客户端

| t | d | 说明 |
| --- | --- | --- |
| `hello` | `{user_id}` | 连接建立 |
| `spaces.changed` | `{}` | 房间增删改，客户端重新拉 `/api/spaces` |
| `channels.changed` | `{space_id}` | 该房间的频道增删改或到期删除，客户端重新拉频道树 |
| `voice.state` | `{room, space_id, channel_id, participants:[{identity,name,avatar,kind}]}` | 频道树中的在线成员（来自 webhook；`sub` 时先推一次全部语音频道的快照）。闭麦状态只在房间内经 LiveKit 事件获得 |
| `msg.new` / `msg.del` | 消息 / `{channel_id, id}` | 只用于文字频道；`msg.edit` 暂未实现 |
| `reaction` | `{channel_id, message_id, emoji, author_id, on}` | |
| `channel.update` | 频道变化 | |
| `kicked` | `{room, reason}` | 被移出 |
| `pong` | `{}` | 回应 `ping` |

### 客户端 → 服务端

| t | d |
| --- | --- |
| `sub` | `{space_id}` |
| `typing` | `{channel_id}` |
| `ping` | `{}`（每 25 秒一次，保证在 CDN 后面也能保活） |

> 房间内的高频事件（说话、闭麦、音效触发）不经过 `/ws`，而是直接使用 LiveKit 的房间事件和 data 消息。

### LiveKit data 消息（房间内）

| topic | payload | 可靠性 |
| --- | --- | --- |
| `chat` | `{t: "msg.new" \| "msg.del" \| "reaction", d}`，`d` 带 `room` 字段；**只由服务器**经 RoomService `SendData` 发出，客户端丢弃来自参与者的 `chat` 数据，因此无法冒充 | reliable |
| `sfx` | `{clip_id}`，由参与者发出；接收端校验 ID 格式并按发送者做 2 秒冷却，闭听时不播放 | reliable |
| `react` | `{emoji}` 飘屏表情，由参与者发出；只接受固定的 8 个表情，按发送者 250 ms 节流，屏幕上最多同时 30 个 | lossy |

## 5. 后台任务

lumo-server 进程内的定时任务，不依赖外部 cron：

| 任务 | 频率 | 内容 |
| --- | --- | --- |
| 临时房间（旧口令） | 每分钟 | 有人在线时刷新 `last_active_at`；到期或连续空闲 `temp_room_idle_minutes`（默认 30）分钟即作废口令并关闭房间 |
| 过期清理 | 每小时 | 删除过期的访客、房间口令（`guest.Janitor`）；`session_ttl_days` 天未用的会话、已作废/过期/用完的邀请码、一年以前的设置修改记录（`admin.Janitor`，进程启动时也执行一次） |
| 保留期清理 | 每小时 | 删除超过 `message_retention_days`（默认 180，0 为永久）的消息，反应随之删除 |
| 图片清理 | 每小时（随设置保存立即一次） | 删除超过 `image_retention_days` 的图片；总量超过 `media_quota_mb` 时从旧到新删；删除一小时内没发出去的上传、库里没有记录的文件；图片删光且没有正文的消息一并删除（界面不留占位） |
| 孤儿文件 | 每天 | （M4）删除 `data/media` 中没有数据库记录的文件 |
| 空间回收 | 每天 | `PRAGMA incremental_vacuum`。`auto_vacuum=INCREMENTAL` 只对新建的库生效，M0 之前建的库不受影响 |
| 备份 | 每天 | `VACUUM INTO` 写到 `data/backups/lumo-<UTC 时间>.db`（先写 `.tmp` 再改名，权限 0600），只保留最近 `backup_keep` 份（默认 7）。为 0 时不再备份，也不删除已有的旧备份。进程启动时若最近 23 小时内没有备份，会立即补一份 |

管理后台接口（站长、管理员）：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/admin/settings` | 全部设置：`registration_mode`、`temp_channel_hours`、`guest_default_perms`、`message_retention_days`、`temp_room_idle_minutes`、`session_ttl_days`、`backup_keep`、`wallpaper`、`wallpaper_url`、`glass_blur`、`glass_opacity` 等（完整字段见上方 settings 表） |
| GET | `/api/admin/storage` | `{settings, usage:{messages, sessions, guests, join_codes, invites, users, backups}, db_bytes, data_bytes, disk_free, disk_total}` |
| POST | `/api/admin/storage/preview` | `{settings}`（可只给部分字段）→ `{messages, message_bytes, sessions, backups, backup_bytes, confirm_token?}`，只计算不删除；会删数据时才有 `confirm_token` |
| PATCH | `/api/admin/settings` | `{settings, confirm_token?}`，没给的字段保持不变；会删除数据时必须带上 preview 返回的 `confirm_token`（HMAC 绑定这组新设置，进程重启后失效），否则 409 `confirm_required`；保存后立即清理一次，返回 `{settings, changes, cleaned}` |
| GET | `/api/admin/notices` | `{disk_low}`：数据目录所在磁盘剩余不足 10% |
| POST | `/api/admin/storage/cleanup` | 立即执行一次清理 |
| GET | `/api/admin/settings/audit` | 设置修改记录 |
| GET | `/api/admin/users` | 全部用户：`id, username, display_name, avatar_url, site_role, created_at, disabled_at?, last_seen_at?, voice?:{space_id, space_name, channel_id, channel_name}` |
| GET | `/api/admin/users/{id}` | 同上，另加 `sessions:[{id, ua, ip, created_at, last_seen_at}]`、`channels`（他建过、仍存在的频道） |
| PATCH | `/api/admin/users/{id}` | `{display_name?, site_role?: admin\|member, disabled?}`。站长能管所有人，管理员只能管成员；不能改站长、不能改自己的角色和状态。停用时注销他的全部登录并移出语音 |
| POST | `/api/admin/users/{id}/password` | `{password}` 8–128 位，重设后注销他的全部登录 |
| PUT/DELETE | `/api/admin/users/{id}/avatar` | 替他换头像或移除，规则同 `/me/avatar` |
| DELETE | `/api/admin/users/{id}/sessions/{sid}` | 注销他的某个登录 |
| GET | `/api/admin/join-codes` | 全站有效访客口令：频道、房间、创建者、是否有密码、在线访客数、到期时间。作废用 `DELETE /api/join-codes/{code}` |
| GET | `/api/admin/log` | 最近 200 条管理操作 `{at, actor, action, target, detail}`；action 有 `space.create|rename|delete`、`channel.delete`（删别人建的）、`user.update`、`user.password`、`code.revoke`（作废别人的）、`voice.kick`、`voice.move`、`user.delete`。保留一年 |
| GET | `/api/admin/online` | 语音中的人（不含 bot）：房间 / 频道、进房时间 `since`（本服务第一次看到他的时间）、最近 30 秒内上报的 `stats {rtt, loss, jitter, transport, ip, ua}` |
| POST | `/api/admin/kick` | `{identity}` 移出语音；访客同时作废，旧 Cookie 不能再取令牌。LiveKit 里已不存在的“幽灵”直接从在线列表去掉 |
| POST | `/api/admin/move` | `{identity, channel_id}` 只能移动成员：给他的页面推 WS `{t:"move", d:{space_id, channel_id}}`，客户端自己切过去；5 秒后还在原频道就移出。页面没连上 WS 返回 409 |
| DELETE | `/api/admin/users/{id}` | 删除用户：先下线、断开语音，他名下的房间转给执行者，消息保留。权限同 PATCH，不能删站长或自己 |
| POST | `/api/rtc/stats` | 成员在语音中每 10 秒上报 `{rtt, loss, jitter, transport}`，服务器补上 IP 和 UA，只存内存 |

参数越界时（例如消息保留超过 3650 天）返回 400 并附带允许范围。

## 6. 限流

| 对象 | 限制 |
| --- | --- |
| `/auth/login` | 每个 IP 每分钟 10 次；每个用户名每分钟 5 次 |
| `/guest/join` | 每个 IP 每分钟 5 次；每个口令每分钟 20 次；同一 IP 连续失败 3 次后锁定 30 秒并逐次翻倍，最长 15 分钟，成功一次清零 |
| `/auth/register` | 每个 IP 每小时 5 次 |
| 发送消息 | 每个用户每 10 秒 20 条 |
| 音效触发 | 客户端 2 秒冷却，服务端不参与 |

真实 IP 的取值见 [05-deployment.md](05-deployment.md#63-真实-ip)。
