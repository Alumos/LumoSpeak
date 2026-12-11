// lumo-bot：LumoSpeak 音乐机器人。只在 compose 内部网络监听，由 lumo-server 转发指令。
//
//	lumo-bot            运行（默认）
//	lumo-bot healthcheck 容器健康检查
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"lumospeak/bot/internal/dj"
	"lumospeak/bot/internal/ncm"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	addr := env("BOT_ADDR", ":8090")
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		c := http.Client{Timeout: 3 * time.Second}
		_, port, _ := net.SplitHostPort(addr)
		resp, err := c.Get("http://127.0.0.1:" + port + "/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		return
	}
	if err := run(addr); err != nil {
		fmt.Fprintln(os.Stderr, "lumo-bot:", err)
		os.Exit(1)
	}
}

func run(addr string) error {
	keys, err := dj.LoadKeyFile(env("LIVEKIT_KEY_FILE", filepath.Join(env("LUMO_DATA", "/data"), "livekit-keys.yaml")))
	if err != nil {
		return fmt.Errorf("load LiveKit keys: %w", err)
	}
	// 网易云：账号 Cookie 由 lumo-server 扫码登录后写入数据目录（0600），要在降权前读
	var music *ncm.Client
	if env("NETEASE", "on") != "off" {
		music = &ncm.Client{HTTP: dj.PublicClient(10 * time.Second), Quality: env("NETEASE_QUALITY", "exhigh")}
		cookieFile := env("NETEASE_COOKIE_FILE", filepath.Join(env("LUMO_DATA", "/data"), "netease-cookie.txt"))
		if b, err := os.ReadFile(cookieFile); err == nil {
			music.SetCookie(string(b))
		} else if !errors.Is(err, os.ErrNotExist) {
			slog.Warn("read netease cookie", "err", err)
		}
	}
	if err := dropPrivileges(); err != nil {
		return fmt.Errorf("drop privileges: %w", err)
	}
	m := &dj.Manager{
		LiveKitURL: env("LIVEKIT_URL", "ws://livekit:7880"),
		Keys:       keys,
		FFmpeg:     env("FFMPEG", "ffmpeg"),
		FFprobe:    env("FFPROBE", "ffprobe"),
		Library:    &dj.Library{Dir: env("MUSIC_DIR", "/music")},
		NCM:        music,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go m.Janitor(ctx)

	srv := &http.Server{Addr: addr, Handler: (&dj.API{M: m}).Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		m.Close()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	slog.Info("lumo-bot listening", "addr", addr, "livekit", m.LiveKitURL, "music", m.Library.Dir,
		"netease", music != nil, "netease_login", music != nil && music.LoggedIn())
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
