# lumospeak 镜像：Node 构建前端 → Go 把静态文件 embed 进二进制 → distroless。
# 同一镜像提供 server（默认）、init、healthcheck 子命令。
# 构建：docker build --build-arg VERSION=$(git describe --tags --always) -t lumospeak .

FROM --platform=$BUILDPLATFORM node:26-alpine AS web
RUN npm install -g pnpm@12.28.0
WORKDIR /src/apps/web
COPY apps/web/package.json apps/web/pnpm-lock.yaml apps/web/.npmrc ./
RUN pnpm install --frozen-lockfile
COPY apps/web/ ./
RUN pnpm build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS go
ARG TARGETOS TARGETARCH VERSION=dev
# 镜像里只有 server 模块，不用仓库根的 go.work
ENV GOWORK=off
WORKDIR /src
COPY services/server/go.mod services/server/go.sum services/server/
RUN cd services/server && go mod download
COPY services/server/ services/server/
COPY --from=web /src/apps/web/build/ services/server/internal/webui/dist/
RUN cd services/server && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/lumo ./cmd/lumo

# 以 root 运行：./data 是宿主机 bind mount，非 root 用户无法写入；容器内无 shell，攻击面很小。
FROM gcr.io/distroless/static-debian13
COPY --from=go /out/lumo /lumo
ENV LUMO_DATA=/data
EXPOSE 7881/tcp
ENTRYPOINT ["/lumo"]
CMD ["server"]
