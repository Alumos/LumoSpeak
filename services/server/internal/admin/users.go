package admin

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"lumospeak/server/internal/auth"
	"lumospeak/server/internal/httpx"
	"lumospeak/server/internal/media"
	"lumospeak/server/internal/oplog"
	"lumospeak/server/internal/space"
	"lumospeak/server/internal/store/db"
)

// 用户管理、全站访客口令和操作记录（docs/07 §4）。

func (s *Service) peopleRoutes(mux *http.ServeMux) {
	read := func(h http.HandlerFunc) http.Handler { return auth.RequireAdmin(h) }
	write := func(h http.HandlerFunc) http.Handler { return s.Auth.CSRF(auth.RequireAdmin(h)) }
	mux.Handle("GET /api/admin/users", read(s.listUsers))
	mux.Handle("GET /api/admin/users/{id}", read(s.getUser))
	mux.Handle("PATCH /api/admin/users/{id}", write(s.updateUser))
	mux.Handle("POST /api/admin/users/{id}/password", write(s.resetPassword))
	mux.Handle("PUT /api/admin/users/{id}/avatar", write(s.putAvatar))
	mux.Handle("DELETE /api/admin/users/{id}/avatar", write(s.deleteAvatar))
	mux.Handle("DELETE /api/admin/users/{id}/sessions/{sid}", write(s.deleteSession))
	mux.Handle("GET /api/admin/join-codes", read(s.listCodes))
	mux.Handle("GET /api/admin/log", read(s.listLog))
}

type voiceDTO struct {
	SpaceID     string `json:"space_id"`
	SpaceName   string `json:"space_name"`
	ChannelID   string `json:"channel_id"`
	ChannelName string `json:"channel_name"`
}

type userDTO struct {
	ID          string    `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	AvatarURL   string    `json:"avatar_url"`
	Role        string    `json:"site_role"`
	CreatedAt   int64     `json:"created_at"`
	DisabledAt  int64     `json:"disabled_at,omitempty"`
	LastSeenAt  int64     `json:"last_seen_at,omitempty"`
	Voice       *voiceDTO `json:"voice,omitempty"`
}

// voiceOf 查用户当前在哪个语音频道（不在则 nil）。
func (s *Service) voiceOf(ctx context.Context, userID string) (*voiceDTO, string) {
	if s.Presence == nil || s.Space == nil {
		return nil, ""
	}
	room, ok := s.Presence.Find("u:" + userID)
	if !ok {
		return nil, ""
	}
	info, ok := s.Space.Resolve(ctx, room)
	if !ok {
		return &voiceDTO{ChannelName: "访客房间"}, room
	}
	v := &voiceDTO{SpaceID: info.SpaceID, ChannelID: info.ChannelID}
	if ch, err := s.St.Q.GetChannel(ctx, info.ChannelID); err == nil {
		v.ChannelName = ch.Name
	}
	if sp, err := s.St.Q.GetSpace(ctx, info.SpaceID); err == nil {
		v.SpaceName = sp.Name
	}
	return v, room
}

func (s *Service) listUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.St.Q.ListUsersAdmin(r.Context())
	if err != nil {
		internal(w, err)
		return
	}
	out := make([]userDTO, len(rows))
	for i, u := range rows {
		out[i] = userDTO{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, AvatarURL: u.AvatarUrl,
			Role: u.SiteRole, CreatedAt: u.CreatedAt, DisabledAt: u.DisabledAt.Int64, LastSeenAt: u.LastSeenAt}
		out[i].Voice, _ = s.voiceOf(r.Context(), u.ID)
	}
	httpx.JSON(w, http.StatusOK, out)
}

type sessionDTO struct {
	ID         string `json:"id"`
	UA         string `json:"ua"`
	IP         string `json:"ip"`
	CreatedAt  int64  `json:"created_at"`
	LastSeenAt int64  `json:"last_seen_at"`
}

type createdDTO struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	SpaceID   string `json:"space_id"`
	SpaceName string `json:"space_name"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at,omitempty"`
}

func (s *Service) getUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u, ok := s.target(w, r)
	if !ok {
		return
	}
	sessions, err := s.St.Q.ListUserSessions(ctx, db.ListUserSessionsParams{UserID: u.ID, ExpiresAt: s.now().UnixMilli()})
	if err != nil {
		internal(w, err)
		return
	}
	chans, err := s.St.Q.ListChannelsByCreator(ctx, sql.NullString{String: u.ID, Valid: true})
	if err != nil {
		internal(w, err)
		return
	}
	out := struct {
		userDTO
		Sessions []sessionDTO `json:"sessions"`
		Channels []createdDTO `json:"channels"`
	}{userDTO: toUserDTO(u), Sessions: make([]sessionDTO, len(sessions)), Channels: make([]createdDTO, len(chans))}
	out.Voice, _ = s.voiceOf(ctx, u.ID)
	for i, x := range sessions {
		out.Sessions[i] = sessionDTO{x.ID, x.Ua, x.Ip, x.CreatedAt, x.LastSeenAt}
		if out.LastSeenAt < x.LastSeenAt {
			out.LastSeenAt = x.LastSeenAt
		}
	}
	for i, c := range chans {
		out.Channels[i] = createdDTO{c.ID, c.Kind, c.Name, c.SpaceID, c.SpaceName, c.CreatedAt, c.ExpiresAt.Int64}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func toUserDTO(u db.GetUserAdminRow) userDTO {
	return userDTO{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, AvatarURL: u.AvatarUrl,
		Role: u.SiteRole, CreatedAt: u.CreatedAt, DisabledAt: u.DisabledAt.Int64}
}

// target 取路径里的用户，并检查当前管理员能不能管他：站长管所有人，管理员只管成员。
func (s *Service) target(w http.ResponseWriter, r *http.Request) (db.GetUserAdminRow, bool) {
	u, err := s.St.Q.GetUserAdmin(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "这个用户不存在了，刷新一下")
		return u, false
	}
	return u, true
}

func canManage(actor *auth.User, u db.GetUserAdminRow) bool {
	return actor.Role == "owner" || (u.SiteRole == "member" && actor.ID != u.ID)
}

func forbidden(w http.ResponseWriter) {
	httpx.Error(w, http.StatusForbidden, "forbidden", "只有站长能修改管理员")
}

func (s *Service) updateUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := auth.CurrentUser(ctx)
	u, ok := s.target(w, r)
	if !ok {
		return
	}
	if !canManage(actor, u) {
		forbidden(w)
		return
	}
	var req struct {
		DisplayName *string `json:"display_name"`
		Role        *string `json:"site_role"`
		Disabled    *bool   `json:"disabled"`
	}
	if !httpx.Decode(w, r, &req) {
		return
	}
	self := actor.ID == u.ID
	if (req.Role != nil || req.Disabled != nil) && (self || u.SiteRole == "owner") {
		httpx.Error(w, http.StatusForbidden, "forbidden", "不能修改站长或自己的角色和状态")
		return
	}
	var changes []string
	if req.DisplayName != nil {
		name := strings.TrimSpace(*req.DisplayName)
		if n := utf8.RuneCountInString(name); n < 1 || n > 32 {
			httpx.Error(w, http.StatusBadRequest, "bad_display_name", "显示名需要 1–32 个字")
			return
		}
		if name != u.DisplayName {
			if err := s.St.Q.UpdateDisplayName(ctx, db.UpdateDisplayNameParams{DisplayName: name, ID: u.ID}); err != nil {
				internal(w, err)
				return
			}
			changes = append(changes, "显示名 "+u.DisplayName+" → "+name)
		}
	}
	if req.Role != nil && *req.Role != u.SiteRole {
		if *req.Role != "admin" && *req.Role != "member" {
			httpx.Error(w, http.StatusBadRequest, "bad_role", "角色只能是管理员或成员")
			return
		}
		if err := s.St.Q.SetUserRole(ctx, db.SetUserRoleParams{SiteRole: *req.Role, ID: u.ID}); err != nil {
			internal(w, err)
			return
		}
		changes = append(changes, "角色 "+roleName(u.SiteRole)+" → "+roleName(*req.Role))
	}
	if req.Disabled != nil && *req.Disabled != u.DisabledAt.Valid {
		at := sql.NullInt64{}
		if *req.Disabled {
			at = sql.NullInt64{Int64: s.now().UnixMilli(), Valid: true}
		}
		if err := s.St.Q.SetUserDisabled(ctx, db.SetUserDisabledParams{DisabledAt: at, ID: u.ID}); err != nil {
			internal(w, err)
			return
		}
		if *req.Disabled {
			s.signOut(ctx, u.ID)
			changes = append(changes, "停用")
		} else {
			changes = append(changes, "启用")
		}
	}
	if len(changes) > 0 {
		oplog.Write(ctx, s.St, actor, "user.update", u.DisplayName, strings.Join(changes, "；"))
	}
	w.WriteHeader(http.StatusNoContent)
}

func roleName(r string) string {
	return map[string]string{"owner": "站长", "admin": "管理员", "member": "成员"}[r]
}

// signOut 注销全部登录，并把他从语音里移出。
func (s *Service) signOut(ctx context.Context, userID string) {
	if err := s.St.Q.DeleteAllUserSessions(ctx, userID); err != nil {
		slog.Warn("delete sessions", "user", userID, "err", err)
	}
	if _, room := s.voiceOf(ctx, userID); room != "" && s.Rooms != nil {
		if err := s.Rooms.RemoveParticipant(ctx, room, "u:"+userID); err != nil {
			slog.Warn("remove participant", "user", userID, "err", err)
		}
	}
}

func (s *Service) resetPassword(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := auth.CurrentUser(ctx)
	u, ok := s.target(w, r)
	if !ok {
		return
	}
	if !canManage(actor, u) || actor.ID == u.ID {
		httpx.Error(w, http.StatusForbidden, "forbidden", "改自己的密码请到账号设置")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if !httpx.Decode(w, r, &req) {
		return
	}
	if n := utf8.RuneCountInString(req.Password); n < 8 || n > 128 {
		httpx.Error(w, http.StatusBadRequest, "bad_password", "密码至少 8 位")
		return
	}
	if err := s.St.Q.UpdatePassword(ctx, db.UpdatePasswordParams{PwHash: auth.HashPassword(req.Password), ID: u.ID}); err != nil {
		internal(w, err)
		return
	}
	if err := s.St.Q.DeleteAllUserSessions(ctx, u.ID); err != nil {
		internal(w, err)
		return
	}
	oplog.Write(ctx, s.St, actor, "user.password", u.DisplayName, "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) putAvatar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u, ok := s.target(w, r)
	if !ok {
		return
	}
	if !canManage(auth.CurrentUser(ctx), u) {
		forbidden(w)
		return
	}
	url, ok := space.SaveIcon(w, r, s.DataDir)
	if !ok {
		return
	}
	if err := s.St.Q.UpdateAvatar(ctx, db.UpdateAvatarParams{AvatarUrl: url, ID: u.ID}); err != nil {
		media.RemoveIcon(s.DataDir, url)
		internal(w, err)
		return
	}
	media.RemoveIcon(s.DataDir, u.AvatarUrl)
	httpx.JSON(w, http.StatusOK, map[string]string{"avatar_url": url})
}

func (s *Service) deleteAvatar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u, ok := s.target(w, r)
	if !ok {
		return
	}
	if !canManage(auth.CurrentUser(ctx), u) {
		forbidden(w)
		return
	}
	if err := s.St.Q.UpdateAvatar(ctx, db.UpdateAvatarParams{AvatarUrl: "", ID: u.ID}); err != nil {
		internal(w, err)
		return
	}
	media.RemoveIcon(s.DataDir, u.AvatarUrl)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) deleteSession(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u, ok := s.target(w, r)
	if !ok {
		return
	}
	if !canManage(auth.CurrentUser(ctx), u) {
		forbidden(w)
		return
	}
	n, err := s.St.Q.DeleteUserSession(ctx, db.DeleteUserSessionParams{ID: r.PathValue("sid"), UserID: u.ID})
	if err != nil {
		internal(w, err)
		return
	}
	if n == 0 {
		httpx.Error(w, http.StatusNotFound, "not_found", "这个登录已经失效了")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type codeDTO struct {
	Code          string `json:"code"`
	Title         string `json:"title"`
	Kind          string `json:"kind"`
	ChannelID     string `json:"channel_id,omitempty"`
	ChannelName   string `json:"channel_name,omitempty"`
	SpaceName     string `json:"space_name,omitempty"`
	CreatorName   string `json:"creator_name"`
	NeedsPassword bool   `json:"needs_password"`
	MaxGuests     int64  `json:"max_guests"`
	Guests        int    `json:"guests"` // 当前在线访客
	CreatedAt     int64  `json:"created_at"`
	ExpiresAt     int64  `json:"expires_at"`
}

func (s *Service) listCodes(w http.ResponseWriter, r *http.Request) {
	rows, err := s.St.Q.ListActiveJoinCodes(r.Context(), s.now().UnixMilli())
	if err != nil {
		internal(w, err)
		return
	}
	out := make([]codeDTO, len(rows))
	for i, c := range rows {
		out[i] = codeDTO{Code: c.Code, Title: c.Title, Kind: c.TargetKind, ChannelID: c.ChannelID, ChannelName: c.ChannelName,
			SpaceName: c.SpaceName, CreatorName: c.CreatorName, NeedsPassword: c.HasPassword == 1, MaxGuests: c.MaxGuests,
			CreatedAt: c.CreatedAt, ExpiresAt: c.ExpiresAt}
		if s.Presence != nil {
			for _, m := range s.Presence.Snapshot(c.RoomName) {
				if m.Kind == "guest" {
					out[i].Guests++
				}
			}
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (s *Service) listLog(w http.ResponseWriter, r *http.Request) {
	rows, err := s.St.Q.ListAdminLog(r.Context(), 200)
	if err != nil {
		internal(w, err)
		return
	}
	type entry struct {
		ID     string `json:"id"`
		At     int64  `json:"at"`
		Actor  string `json:"actor"`
		Action string `json:"action"`
		Target string `json:"target"`
		Detail string `json:"detail,omitempty"`
	}
	out := make([]entry, len(rows))
	for i, x := range rows {
		out[i] = entry{x.ID, x.At, x.ActorName, x.Action, x.Target, x.Detail}
	}
	httpx.JSON(w, http.StatusOK, out)
}
