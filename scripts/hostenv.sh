#!/usr/bin/env bash
# 在宿主机上运行工具链时，把所有缓存和临时文件限制在仓库的 .cache/ 内。
# 用法：scripts/hostenv.sh <command...>   例如 scripts/hostenv.sh go test ./...
# 清理：rm -rf .cache
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
C="$ROOT/.cache"
mkdir -p "$C"/{go,go-build,tmp,npm,xdg-cache,xdg-data,xdg-state}
[ -e "$C/.metadata_never_index" ] || touch "$C/.metadata_never_index"   # 不让 Spotlight 索引

export GOPATH="$C/go" GOMODCACHE="$C/go/mod" GOCACHE="$C/go-build" GOTMPDIR="$C/tmp"
export GOFLAGS="-modcacherw" GOTOOLCHAIN=local
export TMPDIR="$C/tmp"
export npm_config_cache="$C/npm" npm_config_update_notifier=false
export XDG_CACHE_HOME="$C/xdg-cache" XDG_DATA_HOME="$C/xdg-data" XDG_STATE_HOME="$C/xdg-state"
export PNPM_HOME="$C/xdg-data/pnpm" COREPACK_HOME="$C/xdg-data/corepack"
mkdir -p "$C/bin"
[ -x "$C/bin/pnpm" ] || printf '#!/bin/sh\nexec npx -y pnpm@12.28.0 "$@"\n' > "$C/bin/pnpm" && chmod +x "$C/bin/pnpm"
export PATH="$C/bin:$GOPATH/bin:$PATH"

exec "$@"
