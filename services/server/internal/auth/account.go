package auth

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"lumospeak/server/internal/httpx"
	"lumospeak/server/internal/store/db"
)

// 账号设置：显示名、密码、登录设备（docs/02 §9）。

func (s *Service) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DisplayName string `json:"display_name"`
	}
	if !httpx.Decode(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.DisplayName)
	if n := utf8.RuneCountInString(name); n == 0 || n > 32 {
		httpx.Error(w, http.StatusBadRequest, "bad_display_name", "显示名需要 1–32 个字")
		return
	}
	u := CurrentUser(r.Context())
	if err := s.St.Q.UpdateDisplayName(r.Context(), db.UpdateDisplayNameParams{DisplayName: name, ID: u.ID}); err != nil {
		httpx.Internal(w, err)
		return
	}
	out := *u
	out.DisplayName = name
	httpx.JSON(w, http.StatusOK, map[string]any{"user": out})
}

func (s *Service) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Old string `json:"old_password"`
		New string `json:"new_password"`
	}
	if !httpx.Decode(w, r, &req) {
		return
	}
	s.initLoginLimits()
	ctx := r.Context()
	u := CurrentUser(ctx)
	okIP, _ := s.byIP.Allow(s.IP.Get(r))
	okName, _ := s.byName.Allow(strings.ToLower(u.Username))
	if !okIP || !okName {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "尝试太频繁了，过一分钟再试")
		return
	}
	if n := utf8.RuneCountInString(req.New); n < 8 || n > 128 {
		httpx.Error(w, http.StatusBadRequest, "bad_password", "新密码至少 8 位")
		return
	}
	hash, err := s.St.Q.GetPasswordHash(ctx, u.ID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if ok, err := VerifyPassword(req.Old, hash); err != nil || !ok {
		httpx.Error(w, http.StatusUnauthorized, "bad_credentials", "当前密码不对")
		return
	}
	if err := s.St.Q.UpdatePassword(ctx, db.UpdatePasswordParams{PwHash: HashPassword(req.New), ID: u.ID}); err != nil {
		httpx.Internal(w, err)
		return
	}
	// 改密码后其他设备全部下线，当前设备保持登录
	if id := s.currentSessionID(r); id != "" {
		if err := s.St.Q.DeleteOtherSessions(ctx, db.DeleteOtherSessionsParams{UserID: u.ID, ID: id}); err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) currentSessionID(r *http.Request) string {
	c, err := r.Cookie(CookieSession)
	if err != nil {
		return ""
	}
	row, err := s.St.Q.GetSessionByTokenHash(r.Context(), HashToken(c.Value))
	if err != nil {
		return ""
	}
	return row.ID
}

type sessionDTO struct {
	ID         string `json:"id"`
	UA         string `json:"ua"`
	IP         string `json:"ip"`
	CreatedAt  int64  `json:"created_at"`
	LastSeenAt int64  `json:"last_seen_at"`
	Current    bool   `json:"current"`
}

func (s *Service) handleListSessions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := s.St.Q.ListUserSessions(ctx, db.ListUserSessionsParams{UserID: CurrentUser(ctx).ID, ExpiresAt: s.now().UnixMilli()})
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	cur := s.currentSessionID(r)
	out := make([]sessionDTO, len(rows))
	for i, x := range rows {
		out[i] = sessionDTO{x.ID, x.Ua, x.Ip, x.CreatedAt, x.LastSeenAt, x.ID == cur}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (s *Service) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	n, err := s.St.Q.DeleteUserSession(r.Context(), db.DeleteUserSessionParams{ID: r.PathValue("id"), UserID: CurrentUser(r.Context()).ID})
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if n == 0 {
		httpx.Error(w, http.StatusNotFound, "not_found", "这个设备已经下线了")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
