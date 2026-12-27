// Package music 把房间里的点歌和播放控制转发给 lumo-bot（docs/02 §8）。
// lumo-server 负责鉴权（房间访问权、bot_control 设置、访客的 music 权限），
// 再用 LiveKit 密钥签一个短期令牌调用 Bot 的内部接口。
package music

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"lumospeak/server/internal/auth"
	"lumospeak/server/internal/guest"
	"lumospeak/server/internal/httpx"
	"lumospeak/server/internal/lk"
	"lumospeak/server/internal/oplog"
	"lumospeak/server/internal/ratelimit"
	"lumospeak/server/internal/settings"
	"lumospeak/server/internal/store"
)

type Service struct {
	Auth     *auth.Service
	Guests   *guest.Service
	Settings *settings.Service
	Keys     lk.Keys
	BotURL   string // 为空：没有部署 Bot
	Client   *http.Client
	St       *store.Store // 操作记录
	// CookieFile 是网易云账号 Cookie 的保存位置（数据目录下，0600）。Bot 的数据目录只读，
	// 扫码登录成功后由这里写入，Bot 重启时在降权前读取。
	CookieFile string

	once   sync.Once
	limit  *ratelimit.Limiter // 每人每分钟 30 条指令
	search *ratelimit.Limiter // 网易云搜索每人每分钟 60 次
}

var actions = map[string]bool{
	"join": true, "leave": true, "play": true, "pause": true, "skip": true,
	"seek": true, "volume": true, "reorder": true, "remove": true,
	"prev": true, "mode": true, "shuffle": true, "clear": true,
}

var qrKeyRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func (s *Service) Routes(mux *http.ServeMux) {
	s.once.Do(func() {
		s.limit = ratelimit.New(30, time.Minute)
		s.search = ratelimit.New(60, time.Minute)
		if s.Client == nil {
			s.Client = &http.Client{Timeout: 20 * time.Second}
		}
	})
	// 访客的 Cookie 只发往 /api/guest，所以访客走单独的路径，房间就是自己所在的那个
	mux.Handle("GET /api/rooms/{room}/bot", s.member(s.handleState))
	mux.Handle("GET /api/rooms/{room}/bot/library", s.member(s.handleLibrary))
	mux.Handle("POST /api/rooms/{room}/bot", s.Auth.CSRF(s.member(s.handleCommand)))
	mux.Handle("GET /api/guest/bot", s.guest(s.handleState))
	mux.Handle("GET /api/guest/bot/library", s.guest(s.handleLibrary))
	mux.Handle("POST /api/guest/bot", s.Auth.CSRF(s.guest(s.handleCommand)))
	mux.Handle("GET /api/rooms/{room}/bot/netease", s.member(s.handleNetease))
	mux.Handle("GET /api/guest/bot/netease", s.guest(s.handleNetease))
	mux.Handle("GET /api/rooms/{room}/bot/lyrics", s.member(s.handleLyrics))
	mux.Handle("GET /api/guest/bot/lyrics", s.guest(s.handleLyrics))

	// 网易云账号：全站共用一个，只有站长和管理员能扫码登录或退出
	admin := func(h http.HandlerFunc) http.Handler { return auth.RequireAdmin(h) }
	write := func(h http.HandlerFunc) http.Handler { return s.Auth.CSRF(auth.RequireAdmin(h)) }
	mux.Handle("GET /api/admin/netease", admin(s.handleAccount))
	mux.Handle("POST /api/admin/netease/qr", write(s.handleQR))
	mux.Handle("GET /api/admin/netease/qr", admin(s.handleQRCheck))
	mux.Handle("DELETE /api/admin/netease", write(s.handleLogout))
}

type actor struct {
	key     string // 限流用
	name    string
	control bool
}

type handler func(w http.ResponseWriter, r *http.Request, a actor, room string)

func notFound(w http.ResponseWriter) {
	httpx.Error(w, http.StatusNotFound, "not_found", "找不到这个房间")
}

// member：成员按房间访问权；bot_control=admins 时只有房间管理员能控制。
func (s *Service) member(h handler) http.Handler {
	return auth.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		u := auth.CurrentUser(ctx)
		room := r.PathValue("room")
		access, admin := s.Guests.RoomAccess(ctx, u, room)
		if !access {
			notFound(w)
			return
		}
		members := s.Settings.Must(ctx).BotControl == "members"
		h(w, r, actor{key: u.ID, name: u.DisplayName, control: admin || members}, room)
	}))
}

// guest：访客只能操作自己所在的房间，还要口令给了 music 权限。
func (s *Service) guest(h handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g, room, p, ok := s.Guests.Current(r)
		if !ok {
			httpx.Error(w, http.StatusUnauthorized, "no_guest", "访客身份已失效，重新输入房间信息")
			return
		}
		members := s.Settings.Must(r.Context()).BotControl == "members"
		h(w, r, actor{key: "guest:" + g.ID, name: g.Nickname, control: members && p.Music}, room)
	})
}

func (s *Service) handleState(w http.ResponseWriter, r *http.Request, a actor, room string) {
	s.forward(w, r.Context(), "GET", "/rooms/"+url.PathEscape(room), nil, map[string]any{"control": a.control})
}

func (s *Service) handleLibrary(w http.ResponseWriter, r *http.Request, _ actor, _ string) {
	q := r.URL.Query().Get("q")
	if utf8.RuneCountInString(q) > 100 {
		q = string([]rune(q)[:100])
	}
	s.forward(w, r.Context(), "GET", "/library?q="+url.QueryEscape(q), nil, nil)
}

type command struct {
	Action string   `json:"action"`
	Kind   string   `json:"kind,omitempty"`
	Ref    string   `json:"ref,omitempty"`
	By     string   `json:"by,omitempty"`
	Next   bool     `json:"next,omitempty"`
	Mode   string   `json:"mode,omitempty"`
	ID     string   `json:"id,omitempty"`
	To     int      `json:"to,omitempty"`
	Ms     int64    `json:"ms,omitempty"`
	Volume *float64 `json:"volume,omitempty"`
}

func (s *Service) handleCommand(w http.ResponseWriter, r *http.Request, a actor, room string) {
	var c command
	if !httpx.Decode(w, r, &c) {
		return
	}
	if !actions[c.Action] {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "不认识的指令")
		return
	}
	if !a.control {
		httpx.Error(w, http.StatusForbidden, "forbidden", "没有点歌权限")
		return
	}
	if ok, _ := s.limit.Allow(a.key); !ok {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "操作太快了，歇一下")
		return
	}
	c.By = a.name // 点歌人以服务端身份为准
	c.Ref = strings.TrimSpace(c.Ref)
	s.forward(w, r.Context(), "POST", "/rooms/"+url.PathEscape(room), c, nil)
}

func (s *Service) handleNetease(w http.ResponseWriter, r *http.Request, a actor, _ string) {
	if !a.control {
		httpx.Error(w, http.StatusForbidden, "forbidden", "没有点歌权限")
		return
	}
	if ok, _ := s.search.Allow(a.key); !ok {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "搜得太快了，歇一下")
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) > 100 {
		q = string([]rune(q)[:100])
	}
	s.forward(w, r.Context(), "GET", "/netease/search?q="+url.QueryEscape(q), nil, nil)
}

// handleLyrics：当前曲目的歌词。和播放状态一样，能进房就能看，不需要点歌权限。
func (s *Service) handleLyrics(w http.ResponseWriter, r *http.Request, _ actor, room string) {
	s.forward(w, r.Context(), "GET", "/lyrics?room="+url.QueryEscape(room), nil, nil)
}

func (s *Service) handleAccount(w http.ResponseWriter, r *http.Request) {
	s.forward(w, r.Context(), "GET", "/netease/account", nil, nil)
}

func (s *Service) handleQR(w http.ResponseWriter, r *http.Request) {
	s.forward(w, r.Context(), "POST", "/netease/qr", nil, nil)
}

// handleQRCheck 轮询扫码状态；确认后把 Cookie 写进数据目录，不发给浏览器。
func (s *Service) handleQRCheck(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	if !qrKeyRe.MatchString(key) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "二维码无效，重新生成")
		return
	}
	status, body, ok := s.call(w, r.Context(), "GET", "/netease/qr?key="+url.QueryEscape(key), nil)
	if !ok {
		return
	}
	var res struct {
		Status string `json:"status"`
		Cookie string `json:"cookie"`
	}
	if status != http.StatusOK || json.Unmarshal(body, &res) != nil {
		passthrough(w, status, body)
		return
	}
	if res.Cookie != "" {
		if err := writeSecret(s.CookieFile, res.Cookie); err != nil {
			slog.Error("save netease cookie", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal", "登录成功了，但没能保存，重启 Bot 后会失效")
			return
		}
		oplog.Write(r.Context(), s.St, auth.CurrentUser(r.Context()), "netease.login", "网易云账号", "扫码登录")
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": res.Status})
}

func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) {
	if err := os.Remove(s.CookieFile); err != nil && !os.IsNotExist(err) {
		httpx.Error(w, http.StatusInternalServerError, "internal", "没能删除保存的登录信息")
		return
	}
	status, body, ok := s.call(w, r.Context(), "DELETE", "/netease/login", nil)
	if !ok {
		return
	}
	if status != http.StatusNoContent {
		passthrough(w, status, body)
		return
	}
	oplog.Write(r.Context(), s.St, auth.CurrentUser(r.Context()), "netease.logout", "网易云账号", "")
	w.WriteHeader(http.StatusNoContent)
}

// writeSecret 先写临时文件再改名，权限 0600。
func writeSecret(path, data string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(data), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func passthrough(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// call 调用 Bot 的内部接口，返回状态码和响应体；连不上时已经写好错误响应，ok=false。
func (s *Service) call(w http.ResponseWriter, ctx context.Context, method, path string, body any) (int, []byte, bool) {
	if s.BotURL == "" {
		httpx.Error(w, http.StatusServiceUnavailable, "bot_disabled", "这台服务器没有部署音乐机器人")
		return 0, nil, false
	}
	tok, err := s.Keys.Sign(lk.Claims{Subject: "lumo-server"}, time.Minute, time.Now())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", "服务器出了点问题，稍后再试")
		return 0, nil, false
	}
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequestWithContext(ctx, method, s.BotURL+path, rd)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.Client.Do(req)
	if err != nil {
		slog.Warn("bot unreachable", "err", err)
		httpx.Error(w, http.StatusServiceUnavailable, "bot_down", "音乐机器人暂时连不上，稍后再试")
		return 0, nil, false
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, "bot_down", "音乐机器人暂时连不上，稍后再试")
		return 0, nil, false
	}
	return resp.StatusCode, b, true
}

// forward 调用 Bot 的内部接口，原样返回它的状态码和 JSON；extra 合并进成功的对象响应。
func (s *Service) forward(w http.ResponseWriter, ctx context.Context, method, path string, body any, extra map[string]any) {
	status, b, ok := s.call(w, ctx, method, path, body)
	if !ok {
		return
	}
	if len(extra) > 0 && status == http.StatusOK {
		var m map[string]any
		if json.Unmarshal(b, &m) == nil {
			for k, v := range extra {
				m[k] = v
			}
			httpx.JSON(w, http.StatusOK, m)
			return
		}
	}
	passthrough(w, status, b)
}
