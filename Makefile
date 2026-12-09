# 统一入口：容器内（compose.dev.yaml）、CI 和宿主机（scripts/hostenv.sh make ...）共用。
SQLC_VERSION        := v1.31.1
STATICCHECK_VERSION := 2026.2.2
VERSION             ?= dev
EMBED_DIR           := services/server/internal/webui/dist

.PHONY: web web-check server bot sqlc go-check check

web:                       ## 构建前端并拷进 Go embed 目录
	cd apps/web && pnpm install --frozen-lockfile && pnpm build
	cp -R apps/web/build/. $(EMBED_DIR)/

web-check:
	cd apps/web && pnpm install --frozen-lockfile && pnpm lint && pnpm check && pnpm test

server:                    ## 编译 bin/lumo（先 make web 才会带上前端）
	cd services/server && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o ../../bin/lumo ./cmd/lumo

bot:                       ## 编译 bin/lumo-bot（运行时需要 ffmpeg/ffprobe）
	cd services/bot && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o ../../bin/lumo-bot ./cmd/lumo-bot

sqlc:
	cd services/server && go run github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION) generate

go-check:
	set -e; for m in services/server services/bot; do \
		(cd $$m && test -z "$$(gofmt -l .)" && go vet ./... \
			&& go run honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION) ./... \
			&& go test -race ./...); \
	done

check: web-check go-check
