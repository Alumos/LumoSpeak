// lumo 是 LumoSpeak 的服务端：子命令 server（默认）、init、healthcheck。
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"lumospeak/server/internal/admin"
	"lumospeak/server/internal/auth"
	"lumospeak/server/internal/bootstrap"
	"lumospeak/server/internal/chat"
	"lumospeak/server/internal/config"
	"lumospeak/server/internal/guest"
	"lumospeak/server/internal/httpx"
	"lumospeak/server/internal/lk"
	"lumospeak/server/internal/media"
	"lumospeak/server/internal/music"
	"lumospeak/server/internal/presence"
	"lumospeak/server/internal/settings"
	"lumospeak/server/internal/sound"
	"lumospeak/server/internal/space"
	"lumospeak/server/internal/store"
	"lumospeak/server/internal/webui"
)

var version = "dev"

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	syscall.Umask(0o077) // 数据库、密钥、备份只允许本用户读写
	cmd := "server"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "server":
		err = runServer()
	case "init":
		err = runInit()
	case "healthcheck":
		err = runHealthcheck()
	case "version":
		fmt.Println(version)
	default:
		err = fmt.Errorf("unknown command %q (server | init | healthcheck | version)", cmd)
	}
	if err != nil {
		slog.Error(cmd+" failed", "err", err)
		os.Exit(1)
	}
}

func runInit() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	return bootstrap.Run(cfg.DataDir, cfg.PublicHosts)
}

// runHealthcheck 供 distroless 镜像中的 compose healthcheck 使用（镜像里没有 curl）。
func runHealthcheck() error {
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://127.0.0.1:7881/api/healthz")
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

func runServer() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	// 自检：本地直接运行时也能自动补齐密钥和证书。
	if err := bootstrap.Run(cfg.DataDir, cfg.PublicHosts); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.Path("lumo.db"))
	if err != nil {
		return err
	}
	defer st.Close()

	if n, err := st.Q.CountOwners(ctx); err != nil {
		return err
	} else if n == 0 {
		tok, err := bootstrap.EnsureSetupToken(cfg.DataDir)
		if err != nil {
			return err
		}
		slog.Info("site not initialized; open the site in a browser and enter this setup token", "setup_token", tok)
	}

	handler, err := buildHandler(ctx, cfg, st)
	if err != nil {
		return err
	}
	cert, err := loadCert(cfg)
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	tlsL, plainL := httpx.Split(ln, 10*time.Second)
	tlsCfg := &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{"h2", "http/1.1"},
	}
	httpsSrv := newServer(handler)
	httpsSrv.TLSConfig = tlsCfg
	httpSrv := newServer(httpx.HTTPSOnly(handler))

	errc := make(chan error, 2)
	go func() { errc <- httpsSrv.Serve(tls.NewListener(tlsL, tlsCfg)) }()
	go func() { errc <- httpSrv.Serve(plainL) }()
	slog.Info("lumo-server listening", "addr", cfg.Addr, "version", version, "livekit", cfg.LiveKitURL)

	select {
	case <-ctx.Done():
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
			return err
		}
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpsSrv.Shutdown(shutdownCtx)
	_ = httpSrv.Shutdown(shutdownCtx)
	return nil
}

func newServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelDebug),
	}
}

func buildHandler(ctx context.Context, cfg config.Config, st *store.Store) (http.Handler, error) {
	keys, err := lk.LoadKeyFile(cfg.Path(bootstrap.FileLiveKitKeys))
	if err != nil {
		return nil, fmt.Errorf("livekit keys: %w", err)
	}
	spaceSvc := &space.Service{St: st, Keys: keys}
	rooms := &lk.RoomService{URL: cfg.LiveKitURL, Keys: keys}
	pres := presence.New(keys, rooms, spaceSvc.Resolve)
	pres.Hub.Auth = space.WSAuth{S: spaceSvc}
	spaceSvc.Presence = pres
	if err := spaceSvc.EnsureDefault(ctx); err != nil {
		return nil, err
	}
	go pres.Rebuild(ctx)

	settingsSvc := &settings.Service{St: st}
	authSvc := &auth.Service{
		St: st, DataDir: cfg.DataDir,
		IP:    httpx.ClientIP{Trusted: cfg.TrustedProxies, Header: cfg.ClientIPHeader},
		Hooks: auth.Hooks{OwnerCreated: spaceSvc.CreateDefault, UserJoined: spaceSvc.JoinAll},
		SessionTTL: func(ctx context.Context) time.Duration {
			return time.Duration(settingsSvc.Must(ctx).SessionTTLDays) * 24 * time.Hour
		},
		ImageMaxKB: func(ctx context.Context) int { return settingsSvc.Must(ctx).ImageMaxKB },
		ICP:        func(ctx context.Context) string { return settingsSvc.Must(ctx).ICP },
		Look: func(ctx context.Context) auth.Look {
			v := settingsSvc.Must(ctx)
			return auth.Look{Wallpaper: v.Wallpaper, WallpaperURL: v.WallpaperURL, GlassBlur: v.GlassBlur, GlassOpacity: v.GlassOpacity}
		},
	}
	spaceSvc.Auth, spaceSvc.Rooms, spaceSvc.Settings, spaceSvc.DataDir = authSvc, rooms, settingsSvc, cfg.DataDir
	go spaceSvc.Janitor(ctx)
	adminSvc := &admin.Service{
		Presence: pres, Rooms: rooms, Space: spaceSvc, St: st, Auth: authSvc, Settings: settingsSvc, DataDir: cfg.DataDir, DBPath: cfg.Path("lumo.db")}
	go adminSvc.Janitor(ctx)
	soundSvc := &sound.Service{St: st, Auth: authSvc, Space: spaceSvc, Settings: settingsSvc, DataDir: cfg.DataDir}
	go soundSvc.Janitor(ctx)

	guestSvc := &guest.Service{St: st, Auth: authSvc, Space: spaceSvc, Keys: keys, Rooms: rooms, Presence: pres, Settings: settingsSvc}
	go guestSvc.Janitor(ctx)
	chatSvc := &chat.Service{St: st, Auth: authSvc, Space: spaceSvc, Guests: guestSvc, Rooms: rooms, Hub: pres.Hub, Settings: settingsSvc, DataDir: cfg.DataDir}

	api := http.NewServeMux()
	api.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
	})
	api.HandleFunc("POST /api/hooks/livekit", pres.HandleWebhook)
	authSvc.Routes(api)
	spaceSvc.Routes(api)
	guestSvc.Routes(api)
	chatSvc.Routes(api)
	adminSvc.Routes(api)
	soundSvc.Routes(api)
	media.Routes(api, cfg.DataDir)
	(&music.Service{Auth: authSvc, Guests: guestSvc, Settings: settingsSvc, Keys: keys, BotURL: cfg.BotURL,
		St: st, CookieFile: cfg.Path("netease-cookie.txt")}).Routes(api)
	api.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, http.StatusNotFound, "not_found", "接口不存在")
	})

	rtc, err := lk.RTCProxy(cfg.LiveKitURL)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", httpx.NoStore(authSvc.Middleware(api)))
	mux.Handle("/rtc", rtc)
	mux.Handle("/rtc/", rtc)
	mux.Handle("/ws", authSvc.Middleware(http.HandlerFunc(pres.Hub.ServeWS)))
	mux.Handle("/", webui.Handler())
	return securityHeaders(mux), nil
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Permissions-Policy", "microphone=(self), display-capture=(self), camera=()")
		next.ServeHTTP(w, r)
	})
}

// loadCert 优先使用 LUMO_TLS_CERT/LUMO_TLS_KEY（如 CDN 回源证书），否则使用 init 生成的自签名证书。
func loadCert(cfg config.Config) (tls.Certificate, error) {
	if cfg.TLSCert != "" || cfg.TLSKey != "" {
		return tls.LoadX509KeyPair(cfg.TLSCert, cfg.TLSKey)
	}
	return tls.LoadX509KeyPair(cfg.Path(bootstrap.FileTLSCert), cfg.Path(bootstrap.FileTLSKey))
}
