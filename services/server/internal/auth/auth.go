// Package auth 处理站长初始化、会话 Cookie 与 CSRF。
package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/oklog/ulid/v2"

	"lumospeak/server/internal/bootstrap"
	"lumospeak/server/internal/httpx"
	"lumospeak/server/internal/ratelimit"
	"lumospeak/server/internal/store"
	"lumospeak/server/internal/store/db"
)

const (
	CookieSession = "lumo_s"
	CookieCSRF    = "lumo_csrf"
	HeaderCSRF    = "X-Lumo-CSRF"
	defaultTTL    = 30 * 24 * time.Hour
	touchEvery    = time.Hour
)

var usernameRe = regexp.MustCompile(`^[\p{Han}A-Za-z0-9_]{3,20}$`)

type Service struct {
	St      *store.Store
	DataDir string
	IP      httpx.ClientIP
	Now     func() time.Time

	setupMu sync.Mutex
	limOnce sync.Once
	byIP    *ratelimit.Limiter
	byName  *ratelimit.Limiter
	regOnce sync.Once
	regByIP *ratelimit.Limiter

	Hooks Hooks
	// SessionTTL 返回会话多久不用就过期（settings.session_ttl_days）；为空时 30 天。
	SessionTTL func(context.Context) time.Duration
	// ImageMaxKB 返回单张聊天图片的上限，告诉浏览器压缩到多大
	ImageMaxKB func(context.Context) int
	// ICP 返回备案号（未登录也返回，登录页底部要显示）
	ICP func(context.Context) string
	// Look 返回站点外观默认值（背景图、毛玻璃），登录页也要用
	Look func(context.Context) Look
}

func (s *Service) ttl(ctx context.Context) time.Duration {
	if s.SessionTTL != nil {
		if d := s.SessionTTL(ctx); d > 0 {
			return d
		}
	}
	return defaultTTL
}

// 用户名不存在时也做一次同成本的哈希校验，避免通过响应时间判断用户名是否存在。
var dummyHash = HashPassword("lumospeak-dummy-password")

type User struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url"`
	Role        string `json:"site_role"`
}

type ctxKey struct{}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Routes 注册账号相关接口。所有写操作都经过 CSRF 校验。
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/session", s.handleSession)
	mux.Handle("POST /api/setup", s.CSRF(http.HandlerFunc(s.handleSetup)))
	mux.Handle("POST /api/auth/login", s.CSRF(http.HandlerFunc(s.handleLogin)))
	mux.Handle("POST /api/auth/logout", s.CSRF(http.HandlerFunc(s.handleLogout)))
	mux.Handle("POST /api/auth/register", s.CSRF(http.HandlerFunc(s.handleRegister)))
	mux.Handle("GET /api/invites", requireAdmin(http.HandlerFunc(s.handleListInvites)))
	mux.Handle("POST /api/invites", s.CSRF(requireAdmin(http.HandlerFunc(s.handleCreateInvite))))
	mux.Handle("DELETE /api/invites/{code}", s.CSRF(requireAdmin(http.HandlerFunc(s.handleRevokeInvite))))
	mux.Handle("PATCH /api/me", s.CSRF(Require(http.HandlerFunc(s.handleUpdateMe))))
	mux.Handle("POST /api/me/password", s.CSRF(Require(http.HandlerFunc(s.handleChangePassword))))
	mux.Handle("GET /api/me/sessions", Require(http.HandlerFunc(s.handleListSessions)))
	mux.Handle("DELETE /api/me/sessions/{id}", s.CSRF(Require(http.HandlerFunc(s.handleDeleteSession))))
}

// Middleware 解析会话 Cookie，把当前用户放进 context。
func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u := s.userFromCookie(r); u != nil {
			r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, u))
		}
		next.ServeHTTP(w, r)
	})
}

func CurrentUser(ctx context.Context) *User {
	u, _ := ctx.Value(ctxKey{}).(*User)
	return u
}

// CSRF 双提交校验：请求头 X-Lumo-CSRF 必须与 lumo_csrf Cookie 一致。
func (s *Service) CSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(CookieCSRF)
		h := r.Header.Get(HeaderCSRF)
		if err != nil || h == "" || subtle.ConstantTimeCompare([]byte(c.Value), []byte(h)) != 1 {
			httpx.Error(w, http.StatusForbidden, "csrf", "页面已过期，刷新一下再试")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type sessionResp struct {
	Kind          string `json:"kind"` // anon | user
	User          *User  `json:"user,omitempty"`
	CSRF          string `json:"csrf"`
	SetupRequired bool   `json:"setup_required"`
	Registration  string `json:"registration"` // invite | open | closed
	ImageMaxKB    int    `json:"image_max_kb,omitempty"`
	ICP           string `json:"icp,omitempty"` // 备案号，登录页底部显示
	Look          *Look  `json:"look,omitempty"`
}

// Look 是站点级外观默认值；用户在自己浏览器里调过的值优先。
type Look struct {
	Wallpaper    bool   `json:"wallpaper"`
	WallpaperURL string `json:"wallpaper_url"` // 空 = 前端默认接口
	GlassBlur    int    `json:"glass_blur"`
	GlassOpacity int    `json:"glass_opacity"`
}

func (s *Service) handleSession(w http.ResponseWriter, r *http.Request) {
	csrf := ""
	if c, err := r.Cookie(CookieCSRF); err == nil && len(c.Value) >= 32 {
		csrf = c.Value
	} else {
		csrf = bootstrap.RandomToken(24)
		http.SetCookie(w, &http.Cookie{Name: CookieCSRF, Value: csrf, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
	}
	resp := sessionResp{Kind: "anon", CSRF: csrf}
	if u := CurrentUser(r.Context()); u != nil {
		resp.Kind, resp.User = "user", u
	}
	n, err := s.St.Q.CountOwners(r.Context())
	if err != nil {
		internal(w, err)
		return
	}
	resp.SetupRequired = n == 0
	resp.Registration = s.RegistrationMode(r.Context())
	if s.ImageMaxKB != nil {
		resp.ImageMaxKB = s.ImageMaxKB(r.Context())
	}
	if s.ICP != nil {
		resp.ICP = s.ICP(r.Context())
	}
	if s.Look != nil {
		l := s.Look(r.Context())
		resp.Look = &l
	}
	httpx.JSON(w, http.StatusOK, resp)
}

type setupReq struct {
	Token       string `json:"token"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}

func (s *Service) handleSetup(w http.ResponseWriter, r *http.Request) {
	var req setupReq
	if !httpx.Decode(w, r, &req) {
		return
	}
	s.setupMu.Lock()
	defer s.setupMu.Unlock()

	ctx := r.Context()
	if n, err := s.St.Q.CountOwners(ctx); err != nil {
		internal(w, err)
		return
	} else if n > 0 {
		httpx.Error(w, http.StatusConflict, "already_setup", "站点已经初始化过了，直接登录吧")
		return
	}
	want, err := bootstrap.EnsureSetupToken(s.DataDir)
	if err != nil {
		internal(w, err)
		return
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(req.Token)), []byte(want)) != 1 {
		httpx.Error(w, http.StatusForbidden, "bad_token", "初始化令牌不对，在服务器上执行 docker compose logs lumo-server | grep setup 查看")
		return
	}
	if code, msg := validateAccount(&req); code != "" {
		httpx.Error(w, http.StatusBadRequest, code, msg)
		return
	}

	u := &User{ID: ulid.Make().String(), Username: req.Username, DisplayName: req.DisplayName, Role: "owner"}
	if err := s.St.Q.CreateUser(ctx, db.CreateUserParams{
		ID: u.ID, Username: u.Username, DisplayName: u.DisplayName,
		PwHash: HashPassword(req.Password), SiteRole: u.Role, CreatedAt: s.now().UnixMilli(),
	}); err != nil {
		internal(w, err)
		return
	}
	if s.Hooks.OwnerCreated != nil {
		if err := s.Hooks.OwnerCreated(ctx, u.ID); err != nil {
			internal(w, err)
			return
		}
	}
	if err := bootstrap.RemoveSetupToken(s.DataDir); err != nil {
		slog.Warn("remove setup token", "err", err)
	}
	if err := s.StartSession(w, r, u.ID); err != nil {
		internal(w, err)
		return
	}
	slog.Info("setup: owner created", "username", u.Username)
	httpx.JSON(w, http.StatusOK, map[string]any{"user": u})
}

type loginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if !httpx.Decode(w, r, &req) {
		return
	}
	s.initLoginLimits()
	name := strings.ToLower(strings.TrimSpace(req.Username))
	okIP, _ := s.byIP.Allow(s.IP.Get(r))
	okName, _ := s.byName.Allow(name)
	if !okIP || !okName {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "尝试太频繁了，过一分钟再试")
		return
	}

	row, err := s.St.Q.GetUserByUsername(r.Context(), name)
	hash := row.PwHash
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			internal(w, err)
			return
		}
		hash = dummyHash
	}
	ok, verr := VerifyPassword(req.Password, hash)
	if err != nil || verr != nil || !ok || row.DisabledAt.Valid {
		httpx.Error(w, http.StatusUnauthorized, "bad_credentials", "用户名或密码不对，再试一次")
		return
	}
	if err := s.StartSession(w, r, row.ID); err != nil {
		internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) initLoginLimits() {
	s.limOnce.Do(func() {
		s.byIP = ratelimit.New(10, time.Minute)  // docs/04 §6：每个 IP 每分钟 10 次
		s.byName = ratelimit.New(5, time.Minute) // 每个用户名每分钟 5 次
	})
}

func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieSession); err == nil {
		if row, err := s.St.Q.GetSessionByTokenHash(r.Context(), hashToken(c.Value)); err == nil {
			_ = s.St.Q.DeleteSession(r.Context(), row.ID)
		}
	}
	http.SetCookie(w, &http.Cookie{Name: CookieSession, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
}

func validateAccount(req *setupReq) (code, msg string) {
	req.Username = strings.TrimSpace(req.Username)
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	if !usernameRe.MatchString(req.Username) {
		return "bad_username", "用户名需要 3–20 位，只能用字母、数字、下划线或中文"
	}
	if req.DisplayName == "" {
		req.DisplayName = req.Username
	}
	if utf8.RuneCountInString(req.DisplayName) > 32 {
		return "bad_display_name", "显示名最多 32 个字"
	}
	if n := utf8.RuneCountInString(req.Password); n < 8 || n > 128 {
		return "bad_password", "密码至少 8 位"
	}
	return "", ""
}

// StartSession 创建会话并写入 lumo_s Cookie。
func (s *Service) StartSession(w http.ResponseWriter, r *http.Request, userID string) error {
	tok := bootstrap.RandomToken(32)
	now := s.now()
	ttl := s.ttl(r.Context())
	ua := r.UserAgent()
	if len(ua) > 256 {
		ua = ua[:256]
	}
	err := s.St.Q.CreateSession(r.Context(), db.CreateSessionParams{
		ID: ulid.Make().String(), UserID: userID, TokenHash: hashToken(tok),
		Ua: ua, Ip: s.IP.Get(r),
		CreatedAt: now.UnixMilli(), LastSeenAt: now.UnixMilli(), ExpiresAt: now.Add(ttl).UnixMilli(),
	})
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: CookieSession, Value: tok, Path: "/", MaxAge: int(ttl / time.Second),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
	return nil
}

func (s *Service) userFromCookie(r *http.Request) *User {
	c, err := r.Cookie(CookieSession)
	if err != nil || c.Value == "" {
		return nil
	}
	ctx := r.Context()
	row, err := s.St.Q.GetSessionByTokenHash(ctx, hashToken(c.Value))
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			slog.Warn("session lookup", "err", err)
		}
		return nil
	}
	now := s.now()
	if now.UnixMilli() >= row.ExpiresAt {
		_ = s.St.Q.DeleteSession(ctx, row.ID)
		return nil
	}
	u, err := s.St.Q.GetUser(ctx, row.UserID)
	if err != nil {
		return nil
	}
	// 滑动续期：最多每小时写一次库。
	if now.Sub(time.UnixMilli(row.LastSeenAt)) > touchEvery {
		_ = s.St.Q.TouchSession(ctx, db.TouchSessionParams{
			LastSeenAt: now.UnixMilli(), ExpiresAt: now.Add(s.ttl(ctx)).UnixMilli(), ID: row.ID,
		})
	}
	return &User{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, AvatarURL: u.AvatarUrl, Role: u.SiteRole}
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func internal(w http.ResponseWriter, err error) {
	slog.Error("internal error", "err", err)
	httpx.Error(w, http.StatusInternalServerError, "internal", "服务器出了点问题，稍后再试")
}

// Require 拒绝未登录的请求（需放在 Middleware 之后）。
func Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if CurrentUser(r.Context()) == nil {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "登录已过期，重新登录一下")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// HashToken 返回令牌的存储形式（SHA-256），会话和访客令牌通用。
func HashToken(t string) string { return hashToken(t) }
