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
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"lumospeak/server/internal/auth"
	"lumospeak/server/internal/guest"
	"lumospeak/server/internal/httpx"
	"lumospeak/server/internal/lk"
	"lumospeak/server/internal/ratelimit"
	"lumospeak/server/internal/settings"
)

type Service struct {
	Auth     *auth.Service
	Guests   *guest.Service
	Settings *settings.Service
	Keys     lk.Keys
	BotURL   string // 为空：没有部署 Bot
	Client   *http.Client

	once  sync.Once
	limit *ratelimit.Limiter // 每人每分钟 30 条指令
}

var actions = map[string]bool{
	"join": true, "leave": true, "play": true, "pause": true, "skip": true,
	"seek": true, "volume": true, "reorder": true, "remove": true,
}

func (s *Service) Routes(mux *http.ServeMux) {
	s.once.Do(func() {
		s.limit = ratelimit.New(30, time.Minute)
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

// forward 调用 Bot 的内部接口，原样返回它的状态码和 JSON；extra 合并进成功的对象响应。
func (s *Service) forward(w http.ResponseWriter, ctx context.Context, method, path string, body any, extra map[string]any) {
	if s.BotURL == "" {
		httpx.Error(w, http.StatusServiceUnavailable, "bot_disabled", "这台服务器没有部署音乐机器人")
		return
	}
	tok, err := s.Keys.Sign(lk.Claims{Subject: "lumo-server"}, time.Minute, time.Now())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", "服务器出了点问题，稍后再试")
		return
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
		return
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, "bot_down", "音乐机器人暂时连不上，稍后再试")
		return
	}
	if len(extra) > 0 && resp.StatusCode == http.StatusOK {
		var m map[string]any
		if json.Unmarshal(b, &m) == nil {
			for k, v := range extra {
				m[k] = v
			}
			httpx.JSON(w, http.StatusOK, m)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(b)
}
