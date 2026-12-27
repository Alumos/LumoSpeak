<div align="center">

# LumoSpeak

**Low-latency voice chat for your squad, right in the browser.**

Self-hosted · One port · One `docker compose up`

[![CI](https://github.com/Alumos/LumoSpeak/actions/workflows/ci.yml/badge.svg)](https://github.com/Alumos/LumoSpeak/actions/workflows/ci.yml)
[![Release](https://github.com/Alumos/LumoSpeak/actions/workflows/release.yml/badge.svg)](https://github.com/Alumos/LumoSpeak/actions/workflows/release.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-7F77DD.svg)](LICENSE)
[![Image](https://img.shields.io/badge/ghcr.io-alumos%2Flumospeak-1D9E75?logo=docker&logoColor=white)](https://github.com/Alumos/LumoSpeak/pkgs/container/lumospeak)

**English** · [简体中文](README.zh-CN.md)

</div>

---

LumoSpeak is a small, self-hosted voice platform for gaming groups and friends. It pairs a battle-tested WebRTC SFU ([LiveKit](https://livekit.io)) with a single Go binary that serves the web app, the API and the signaling proxy, so a whole deployment fits on one VPS and exposes exactly **one port number**.

> [!NOTE]
> Current release: v0.5.0. All planned features (M0–M5 and the M7 redesign) are implemented, plus RNNoise noise suppression, NetEase Cloud Music in the music bot and a glass UI with room wallpapers; v0.5.0 lets you join and listen before the microphone is allowed, and adds scrolling NetEase lyrics with translation. Awaiting on-server acceptance. See the [roadmap](#roadmap).

## Features

- **Built for latency** — Opus with DTX and RED, single-port UDP media straight to your VPS, no TURN detour by default. Target: < 120 ms mouth-to-ear within a region.
- **Keyboard-proof mic** — RNNoise noise suppression runs in the browser (zero server cost), and voice activation only opens for a voice, so typing and clicking stay off the air.
- **Looks good on any wallpaper** — each room gets its own wallpaper behind glass panels; everyone can tune blur and opacity, and the site owner sets the default and the wallpaper source (or turns it off). Works on phones too.
- **One port, no reverse proxy** — `7881/tcp` serves the web app, API, WebSocket and LiveKit signaling (HTTP and HTTPS on the same port); `7881/udp` carries voice.
- **CDN-friendly** — put any CDN in front of `7881/tcp`; voice keeps flowing directly over UDP, so call quality is unaffected.
- **Guests without accounts** *(M2)* — create a code (optionally with a password) or a link for a voice channel, and friends are talking in under 20 seconds.
- **Admin console** *(M7)* — `/admin` manages users, rooms and channels, guest codes and site settings; see who is in voice with latency and IP, remove them or drag them to another channel.
- **Fun stuff** *(M4)* — soundboard, a music bot (NetEase Cloud Music search / links / playlists with QR login, local library, direct URLs) with auto-ducking, floating reactions.
- **Bounded storage** — every kind of growing data has a retention period or cap, adjustable from the admin panel, so the data directory doesn't grow forever.
- **Small footprint** — SQLite, no Redis, no Postgres; a ~15 MB distroless image for amd64 and arm64.

## Quick start

Requirements: a Linux VPS with Docker Compose v2, and `7881/tcp` + `7881/udp` open in your firewall or security group.

```bash
mkdir lumospeak && cd lumospeak
curl -fsSL https://raw.githubusercontent.com/Alumos/LumoSpeak/main/deploy/compose.yaml -o compose.yaml
curl -fsSL https://raw.githubusercontent.com/Alumos/LumoSpeak/main/deploy/livekit.yaml.example -o livekit.yaml
curl -fsSL https://raw.githubusercontent.com/Alumos/LumoSpeak/main/deploy/.env.example -o .env
docker compose up -d
docker compose logs lumo-server | grep setup_token
```

Open `https://<VPS_IP>:7881`, accept the self-signed certificate once, and paste the setup token to create the owner account. Plain `http://` requests are redirected to HTTPS automatically, because browsers only allow microphone access in secure contexts.

### 1Panel

Containers → Compose → Create, then paste the whole of [`deploy/compose.1panel.yaml`](deploy/compose.1panel.yaml). It needs no `.env` or `livekit.yaml`. Find `setup_token` in the `lumo-server` container log.

### Upgrading

```bash
docker compose pull && docker compose up -d && docker image prune -f
```

## Configuration

Everything is optional except `GH_OWNER`, which `.env.example` already sets.

| Variable | Default | Description |
| --- | --- | --- |
| `TAG` | `latest` | Image tag: `latest`, `sha-<short>` or `vX.Y.Z` |
| `LIVEKIT_TAG` | `v1.13.11` | Pinned LiveKit server version |
| `LUMO_PUBLIC_HOSTS` | — | Extra IPs and hostnames for the self-signed certificate |
| `LUMO_TLS_CERT` / `LUMO_TLS_KEY` | — | Use your own certificate, for example a CDN origin certificate |
| `LUMO_TRUSTED_PROXIES` | — | CDN egress CIDRs whose client-IP header is trusted |
| `LUMO_CLIENT_IP_HEADER` | — | For example `CF-Connecting-IP` |

To put a CDN in front, see the [deployment guide](docs/05-deployment.md#6-套-cdn) (in Chinese).

## Architecture

```
Browser ──HTTPS/WSS──(CDN?)──► :7881/tcp  lumo-server (Go)
                                ├─ /          embedded SvelteKit SPA
                                ├─ /api, /ws  API, realtime events
                                └─ /rtc  ───► LiveKit signaling (internal network)
Browser ══UDP (direct)═══════► :7881/udp  LiveKit SFU
```

| Layer | Stack |
| --- | --- |
| Media | LiveKit (self-hosted WebRTC SFU) |
| Server | Go: `net/http`, SQLite (`modernc.org/sqlite`), goose, sqlc |
| Web | SvelteKit (SPA), Svelte 5, TypeScript, Tailwind CSS, shadcn-svelte |
| Delivery | Docker Compose, GitHub Actions, GHCR |

The design documents live in [`docs/`](docs/) (in Chinese): [architecture](docs/01-architecture.md), [product spec](docs/02-product-spec.md), [UI](docs/03-ui-design.md), [API and data](docs/04-api-and-data.md), [deployment](docs/05-deployment.md), [roadmap](docs/06-roadmap.md).

## Development

Everything runs in containers. You don't need Node.js or Go on your machine.

```bash
docker compose -f deploy/compose.dev.yaml up -d        # server + LiveKit + Vite
# open http://localhost:5173
docker compose -f deploy/compose.dev.yaml run --rm go-dev make go-check
```

If you already have Go 1.27 and Node.js 24+ installed, `scripts/hostenv.sh make check` runs the same checks and keeps every cache inside `.cache/`. See [AGENTS.md](AGENTS.md) for conventions.

## Roadmap

| Milestone | Scope | Status |
| --- | --- | --- |
| M0 · Skeleton | Single-port server, setup flow, compose, CI/CD | ✅ Done |
| M1 · Talk | Communities, voice channels, device check, speaking indicators | ✅ Code done (live call check on VPS pending) |
| M2 · Guests | Room codes, guest links, rate limiting | ✅ Code done (live call check on VPS pending) |
| M3 · Polish | Text chat, per-user volume, network stats, settings, retention | ✅ Code done (live call check on VPS pending) |
| M4 · Fun | Soundboard, music bot with ducking | ✅ Code done (live call check on VPS pending) |
| M5 · More | Chat images, screen sharing, 30-second replay, spatial audio | ✅ Code done (live call check on VPS pending) |
| M6 · Desktop | Fully native Windows client (Rust): low memory, low latency, global push-to-talk, tray, mini window | Re-proposed 2026-12-18, under review — see [apps/desktop](apps/desktop/) |
| M7 · Redesign | Room rail and grouped channels, temporary channels, avatars and room icons, admin console, echo latency test, faster channel switching | ✅ Code done (live call check on VPS pending) |

## Contributing

Issues and pull requests are welcome. Please run `make check` (or the container equivalent) before opening a PR, and keep changes consistent with the design documents in `docs/`.

## License

[MIT](LICENSE) © 2026 Alumos
