package space

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/oklog/ulid/v2"

	"lumospeak/server/internal/auth"
	"lumospeak/server/internal/httpx"
	"lumospeak/server/internal/media"
	"lumospeak/server/internal/oplog"
	"lumospeak/server/internal/store/db"
)

// 房间（space）只有管理员能建；频道管理员随便建，普通用户只能建临时频道（docs/07 §1）。

// MaxTempChannels 是每人同时拥有的临时频道上限。
const MaxTempChannels = 3

// IsAdmin 判断站点管理员（站长也算）。
func IsAdmin(u *auth.User) bool { return u != nil && (u.Role == "owner" || u.Role == "admin") }

func (s *Service) manageRoutes(mux *http.ServeMux) {
	write := func(h http.HandlerFunc) http.Handler { return s.Auth.CSRF(auth.Require(h)) }
	admin := func(h http.HandlerFunc) http.Handler { return s.Auth.CSRF(auth.RequireAdmin(h)) }
	mux.Handle("POST /api/spaces", admin(s.createSpace))
	mux.Handle("PATCH /api/spaces/{id}", admin(s.updateSpace))
	mux.Handle("DELETE /api/spaces/{id}", admin(s.deleteSpace))
	mux.Handle("PUT /api/spaces/{id}/icon", admin(s.putSpaceIcon))
	mux.Handle("DELETE /api/spaces/{id}/icon", admin(s.deleteSpaceIcon))
	mux.Handle("POST /api/spaces/{id}/channels", write(s.createChannel))
	mux.Handle("PATCH /api/channels/{id}", write(s.updateChannel))
	mux.Handle("DELETE /api/channels/{id}", write(s.deleteChannel))
}

func validName(name string, max int) (string, bool) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	return name, n > 0 && n <= max && !strings.ContainsAny(name, "\r\n\t")
}

// spacesChanged 通知所有在线客户端刷新房间列表；channelsChanged 只通知看着这个房间的人。
func (s *Service) spacesChanged() {
	if s.Presence != nil {
		s.Presence.Hub.SendAll("spaces.changed", struct{}{})
	}
}

func (s *Service) channelsChanged(spaceID string) {
	if s.Presence != nil {
		s.Presence.Hub.Send(spaceID, "channels.changed", map[string]string{"space_id": spaceID})
	}
}

// ---- 房间 ----

func (s *Service) createSpace(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !httpx.Decode(w, r, &req) {
		return
	}
	name, ok := validName(req.Name, 24)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "bad_name", "房间名需要 1–24 个字")
		return
	}
	ctx := r.Context()
	now := time.Now().UnixMilli()
	tx, err := s.St.DB.BeginTx(ctx, nil)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	q := s.St.Q.WithTx(tx)
	id := ulid.Make().String()
	if err := q.CreateSpace(ctx, db.CreateSpaceParams{ID: id, Name: name, OwnerID: auth.CurrentUser(ctx).ID, CreatedAt: now}); err != nil {
		internal(w, err)
		return
	}
	if err := q.AddAllUsersToSpace(ctx, db.AddAllUsersToSpaceParams{SpaceID: id, JoinedAt: now}); err != nil {
		internal(w, err)
		return
	}
	for i, ch := range []struct{ kind, name string }{{"text", "闲聊"}, {"voice", "语音"}} {
		if err := q.CreateChannel(ctx, db.CreateChannelParams{
			ID: ulid.Make().String(), SpaceID: id, Kind: ch.kind, Name: ch.name, Position: int64(i),
			VoiceQuality: "standard", CreatedAt: now,
		}); err != nil {
			internal(w, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	oplog.Write(ctx, s.St, auth.CurrentUser(ctx), "space.create", name, "")
	s.spacesChanged()
	httpx.JSON(w, http.StatusCreated, spaceDTO{ID: id, Name: name, Role: "admin"})
}

func (s *Service) updateSpace(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !httpx.Decode(w, r, &req) {
		return
	}
	name, ok := validName(req.Name, 24)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "bad_name", "房间名需要 1–24 个字")
		return
	}
	sp, err := s.St.Q.GetSpace(r.Context(), r.PathValue("id"))
	if err != nil {
		errSpaceGone(w)
		return
	}
	if err := s.St.Q.UpdateSpace(r.Context(), db.UpdateSpaceParams{Name: name, Icon: sp.Icon, ID: sp.ID}); err != nil {
		internal(w, err)
		return
	}
	if name != sp.Name {
		oplog.Write(r.Context(), s.St, auth.CurrentUser(r.Context()), "space.rename", sp.Name, sp.Name+" → "+name)
	}
	s.spacesChanged()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) deleteSpace(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sp, err := s.St.Q.GetSpace(ctx, r.PathValue("id"))
	if err != nil {
		errSpaceGone(w)
		return
	}
	if n, err := s.St.Q.CountSpaces(ctx); err != nil {
		internal(w, err)
		return
	} else if n <= 1 {
		httpx.Error(w, http.StatusConflict, "last_space", "至少要留一个房间")
		return
	}
	chans, err := s.St.Q.ListChannels(ctx, sp.ID)
	if err != nil {
		internal(w, err)
		return
	}
	if err := s.St.Q.DeleteSpace(ctx, sp.ID); err != nil {
		internal(w, err)
		return
	}
	for _, c := range chans {
		s.closeVoice(ctx, c.ID, c.Kind)
	}
	media.RemoveIcon(s.DataDir, sp.Icon)
	slog.Info("space deleted", "space", sp.ID, "by", auth.CurrentUser(ctx).ID)
	oplog.Write(ctx, s.St, auth.CurrentUser(ctx), "space.delete", sp.Name, "")
	s.spacesChanged()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) putSpaceIcon(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sp, err := s.St.Q.GetSpace(ctx, r.PathValue("id"))
	if err != nil {
		errSpaceGone(w)
		return
	}
	url, ok := saveIcon(w, r, s.DataDir)
	if !ok {
		return
	}
	if err := s.St.Q.UpdateSpace(ctx, db.UpdateSpaceParams{Name: sp.Name, Icon: url, ID: sp.ID}); err != nil {
		media.RemoveIcon(s.DataDir, url)
		internal(w, err)
		return
	}
	media.RemoveIcon(s.DataDir, sp.Icon)
	s.spacesChanged()
	httpx.JSON(w, http.StatusOK, map[string]string{"icon": url})
}

func (s *Service) deleteSpaceIcon(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sp, err := s.St.Q.GetSpace(ctx, r.PathValue("id"))
	if err != nil {
		errSpaceGone(w)
		return
	}
	if err := s.St.Q.UpdateSpace(ctx, db.UpdateSpaceParams{Name: sp.Name, Icon: "", ID: sp.ID}); err != nil {
		internal(w, err)
		return
	}
	media.RemoveIcon(s.DataDir, sp.Icon)
	s.spacesChanged()
	w.WriteHeader(http.StatusNoContent)
}

// saveIcon 读取请求体里的图片（浏览器已裁成正方形并压缩）并保存。头像上传也用它。
func saveIcon(w http.ResponseWriter, r *http.Request, dataDir string) (string, bool) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, media.IconMaxBytes+1))
	if err != nil || len(b) > media.IconMaxBytes {
		httpx.Error(w, http.StatusRequestEntityTooLarge, "too_large", "图片最大 256 KB")
		return "", false
	}
	url, err := media.SaveIcon(dataDir, b)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_image", err.Error())
		return "", false
	}
	return url, true
}

// SaveIcon 供其他包（头像）复用同一套校验。
func SaveIcon(w http.ResponseWriter, r *http.Request, dataDir string) (string, bool) {
	return saveIcon(w, r, dataDir)
}

func errSpaceGone(w http.ResponseWriter) {
	httpx.Error(w, http.StatusNotFound, "not_found", "这个房间不存在了，刷新一下")
}

// ---- 频道 ----

type channelReq struct {
	Kind         string  `json:"kind"`
	Name         *string `json:"name"`
	Hours        *int    `json:"hours"` // 只有管理员能设：0 = 永久，其余为从现在起多少小时后删除
	UserLimit    *int64  `json:"user_limit"`
	VoiceQuality *string `json:"voice_quality"`
}

const maxChannelHours = 24 * 365

func (s *Service) createChannel(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := auth.CurrentUser(ctx)
	sid := r.PathValue("id")
	if _, ok := s.member(ctx, sid, u.ID); !ok {
		errSpaceGone(w)
		return
	}
	var req channelReq
	if !httpx.Decode(w, r, &req) {
		return
	}
	if req.Kind != "text" && req.Kind != "voice" {
		httpx.Error(w, http.StatusBadRequest, "bad_kind", "频道类型只能是文字或语音")
		return
	}
	name, ok := validName(deref(req.Name), 32)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "bad_name", "频道名需要 1–32 个字")
		return
	}
	now := time.Now()
	ch := db.CreateChannelParams{
		ID: ulid.Make().String(), SpaceID: sid, Kind: req.Kind, Name: name, VoiceQuality: "standard",
		CreatedAt: now.UnixMilli(), CreatedBy: sql.NullString{String: u.ID, Valid: true},
	}
	if IsAdmin(u) {
		if req.Hours != nil {
			if *req.Hours < 0 || *req.Hours > maxChannelHours {
				httpx.Error(w, http.StatusBadRequest, "bad_hours", "时效最长一年，0 表示永久")
				return
			}
			if *req.Hours > 0 {
				ch.ExpiresAt = sql.NullInt64{Int64: now.Add(time.Duration(*req.Hours) * time.Hour).UnixMilli(), Valid: true}
			}
		}
		if !s.applyLimits(w, &ch.UserLimit, &ch.VoiceQuality, req) {
			return
		}
	} else {
		n, err := s.St.Q.CountActiveTempChannels(ctx, db.CountActiveTempChannelsParams{
			CreatedBy: ch.CreatedBy, ExpiresAt: sql.NullInt64{Int64: now.UnixMilli(), Valid: true},
		})
		if err != nil {
			internal(w, err)
			return
		}
		if n >= MaxTempChannels {
			httpx.Error(w, http.StatusConflict, "too_many", "你已经有 3 个临时频道了，删掉一个再建")
			return
		}
		hours := s.Settings.Must(ctx).TempChannelHours
		ch.ExpiresAt = sql.NullInt64{Int64: now.Add(time.Duration(hours) * time.Hour).UnixMilli(), Valid: true}
	}
	pos, err := s.St.Q.NextChannelPosition(ctx, sid)
	if err != nil {
		internal(w, err)
		return
	}
	ch.Position = pos
	if err := s.St.Q.CreateChannel(ctx, ch); err != nil {
		internal(w, err)
		return
	}
	s.channelsChanged(sid)
	httpx.JSON(w, http.StatusCreated, channelDTO{
		ID: ch.ID, Kind: ch.Kind, Name: ch.Name, Position: ch.Position, UserLimit: ch.UserLimit,
		VoiceQuality: ch.VoiceQuality, CreatedBy: u.ID, CreatorName: u.DisplayName, ExpiresAt: nullMs(ch.ExpiresAt),
	})
}

func (s *Service) applyLimits(w http.ResponseWriter, limit *int64, quality *string, req channelReq) bool {
	if req.UserLimit != nil {
		if *req.UserLimit < 0 || *req.UserLimit > 99 {
			httpx.Error(w, http.StatusBadRequest, "bad_limit", "人数上限是 0–99，0 表示不限")
			return false
		}
		*limit = *req.UserLimit
	}
	if req.VoiceQuality != nil {
		if *req.VoiceQuality != "standard" && *req.VoiceQuality != "hd" {
			httpx.Error(w, http.StatusBadRequest, "bad_quality", "音质只能是 standard 或 hd")
			return false
		}
		*quality = *req.VoiceQuality
	}
	return true
}

// canManage：管理员管所有频道；普通用户只能管自己建的临时频道。
func canManage(u *auth.User, ch db.GetChannelRow) bool {
	return IsAdmin(u) || (ch.ExpiresAt.Valid && ch.CreatedBy.Valid && ch.CreatedBy.String == u.ID)
}

func (s *Service) updateChannel(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := auth.CurrentUser(ctx)
	ch, err := s.St.Q.GetChannel(ctx, r.PathValue("id"))
	if err != nil || !canManage(u, ch) {
		httpx.Error(w, http.StatusNotFound, "not_found", "这个频道不存在，或者你不能修改它")
		return
	}
	var req channelReq
	if !httpx.Decode(w, r, &req) {
		return
	}
	p := db.UpdateChannelParams{Name: ch.Name, UserLimit: ch.UserLimit, VoiceQuality: ch.VoiceQuality, ExpiresAt: ch.ExpiresAt, ID: ch.ID}
	if req.Name != nil {
		name, ok := validName(*req.Name, 32)
		if !ok {
			httpx.Error(w, http.StatusBadRequest, "bad_name", "频道名需要 1–32 个字")
			return
		}
		p.Name = name
	}
	if !IsAdmin(u) && (req.Hours != nil || req.UserLimit != nil || req.VoiceQuality != nil) {
		httpx.Error(w, http.StatusForbidden, "forbidden", "临时频道只能改名字")
		return
	}
	if req.Hours != nil {
		if *req.Hours < 0 || *req.Hours > maxChannelHours {
			httpx.Error(w, http.StatusBadRequest, "bad_hours", "时效最长一年，0 表示永久")
			return
		}
		p.ExpiresAt = sql.NullInt64{}
		if *req.Hours > 0 {
			p.ExpiresAt = sql.NullInt64{Int64: time.Now().Add(time.Duration(*req.Hours) * time.Hour).UnixMilli(), Valid: true}
		}
	}
	if !s.applyLimits(w, &p.UserLimit, &p.VoiceQuality, req) {
		return
	}
	if err := s.St.Q.UpdateChannel(ctx, p); err != nil {
		internal(w, err)
		return
	}
	s.channelsChanged(ch.SpaceID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) deleteChannel(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := auth.CurrentUser(ctx)
	ch, err := s.St.Q.GetChannel(ctx, r.PathValue("id"))
	if err != nil || !canManage(u, ch) {
		httpx.Error(w, http.StatusNotFound, "not_found", "这个频道不存在，或者你不能删除它")
		return
	}
	if err := s.St.Q.DeleteChannel(ctx, ch.ID); err != nil {
		internal(w, err)
		return
	}
	s.closeVoice(ctx, ch.ID, ch.Kind)
	slog.Info("channel deleted", "channel", ch.ID, "by", u.ID)
	if !ch.CreatedBy.Valid || ch.CreatedBy.String != u.ID {
		oplog.Write(ctx, s.St, u, "channel.delete", ch.Name, "")
	}
	s.channelsChanged(ch.SpaceID)
	w.WriteHeader(http.StatusNoContent)
}

// closeVoice 删除语音频道对应的 LiveKit 房间，里面的人会被断开。
func (s *Service) closeVoice(ctx context.Context, channelID, kind string) {
	if kind != "voice" || s.Rooms == nil {
		return
	}
	if err := s.Rooms.DeleteRoom(ctx, RoomName(channelID)); err != nil {
		slog.Debug("delete livekit room", "channel", channelID, "err", err)
	}
}

// Janitor 每分钟删除到期的频道（连同消息和访客口令，外键级联）。
func (s *Service) Janitor(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		s.expire(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Service) expire(ctx context.Context, now time.Time) {
	rows, err := s.St.Q.ListExpiredChannels(ctx, sql.NullInt64{Int64: now.UnixMilli(), Valid: true})
	if err != nil {
		slog.Warn("list expired channels", "err", err)
		return
	}
	spaces := map[string]bool{}
	for _, c := range rows {
		if err := s.St.Q.DeleteChannel(ctx, c.ID); err != nil {
			slog.Warn("delete expired channel", "channel", c.ID, "err", err)
			continue
		}
		s.closeVoice(ctx, c.ID, c.Kind)
		spaces[c.SpaceID] = true
	}
	for sid := range spaces {
		s.channelsChanged(sid)
	}
	if len(rows) > 0 {
		slog.Info("expired channels removed", "n", len(rows))
	}
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func nullMs(n sql.NullInt64) int64 {
	if n.Valid {
		return n.Int64
	}
	return 0
}
