package admin

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"lumospeak/server/internal/auth"
	"lumospeak/server/internal/httpx"
	"lumospeak/server/internal/lk"
	"lumospeak/server/internal/media"
	"lumospeak/server/internal/oplog"
	"lumospeak/server/internal/space"
	"lumospeak/server/internal/store/db"
)

// 语音里的人：实时统计、在线列表、踢出、移动；以及删除用户（docs/07 §4、§5）。

const (
	statsFresh = 30 * time.Second // 超过这么久没上报就不显示
	statsKeep  = time.Minute
	moveGrace  = 5 * time.Second // 客户端没自己切过去，就把他移出原频道
)

// rtcStats 是客户端每 10 秒上报的连接质量，只存在内存里。
type rtcStats struct {
	RTT       *int    `json:"rtt"`
	Loss      float64 `json:"loss"`
	Jitter    *int    `json:"jitter"`
	Transport string  `json:"transport"`
	IP        string  `json:"ip"`
	UA        string  `json:"ua"`
	At        int64   `json:"at"`
}

func (s *Service) voiceRoutes(mux *http.ServeMux) {
	read := func(h http.HandlerFunc) http.Handler { return auth.RequireAdmin(h) }
	write := func(h http.HandlerFunc) http.Handler { return s.Auth.CSRF(auth.RequireAdmin(h)) }
	mux.Handle("POST /api/rtc/stats", s.Auth.CSRF(auth.Require(http.HandlerFunc(s.reportStats))))
	mux.Handle("GET /api/admin/online", read(s.listOnline))
	mux.Handle("POST /api/admin/kick", write(s.kick))
	mux.Handle("POST /api/admin/move", write(s.move))
	mux.Handle("DELETE /api/admin/users/{id}", write(s.deleteUser))
}

func clampInt(p *int, lo, hi int) *int {
	if p == nil {
		return nil
	}
	v := min(max(*p, lo), hi)
	return &v
}

func (s *Service) reportStats(w http.ResponseWriter, r *http.Request) {
	var req rtcStats
	if !httpx.Decode(w, r, &req) {
		return
	}
	u := auth.CurrentUser(r.Context())
	switch req.Transport {
	case "UDP", "TCP", "TURN", "":
	default:
		req.Transport = ""
	}
	ua := r.UserAgent()
	if len(ua) > 300 {
		ua = ua[:300]
	}
	now := s.now()
	st := rtcStats{
		RTT: clampInt(req.RTT, 0, 60_000), Jitter: clampInt(req.Jitter, 0, 60_000),
		Loss: min(max(req.Loss, 0), 100), Transport: req.Transport,
		IP: s.Auth.IP.Get(r), UA: ua, At: now.UnixMilli(),
	}
	s.statsMu.Lock()
	if s.stats == nil {
		s.stats = map[string]rtcStats{}
	}
	s.stats["u:"+u.ID] = st
	for id, x := range s.stats {
		if now.Sub(time.UnixMilli(x.At)) > statsKeep {
			delete(s.stats, id)
		}
	}
	s.statsMu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

type onlineDTO struct {
	Identity    string    `json:"identity"`
	Name        string    `json:"name"`
	Avatar      string    `json:"avatar"`
	Kind        string    `json:"kind"`
	Since       int64     `json:"since"`
	Room        string    `json:"room"`
	SpaceID     string    `json:"space_id,omitempty"`
	SpaceName   string    `json:"space_name,omitempty"`
	ChannelID   string    `json:"channel_id,omitempty"`
	ChannelName string    `json:"channel_name,omitempty"`
	Stats       *rtcStats `json:"stats,omitempty"`
}

// where 把 LiveKit 房间名解析成房间 / 频道名字；访客口令的旧临时房间没有频道。
func (s *Service) where(ctx context.Context, room string) voiceDTO {
	info, ok := s.Space.Resolve(ctx, room)
	if !ok {
		return voiceDTO{ChannelName: "访客房间"}
	}
	v := voiceDTO{SpaceID: info.SpaceID, ChannelID: info.ChannelID}
	if ch, err := s.St.Q.GetChannel(ctx, info.ChannelID); err == nil {
		v.ChannelName = ch.Name
	}
	if sp, err := s.St.Q.GetSpace(ctx, info.SpaceID); err == nil {
		v.SpaceName = sp.Name
	}
	return v
}

func (s *Service) listOnline(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out := []onlineDTO{}
	if s.Presence != nil {
		now := s.now()
		s.statsMu.Lock()
		stats := make(map[string]rtcStats, len(s.stats))
		for id, x := range s.stats {
			if now.Sub(time.UnixMilli(x.At)) <= statsFresh {
				stats[id] = x
			}
		}
		s.statsMu.Unlock()
		for room, ms := range s.Presence.All() {
			v := s.where(ctx, room)
			for _, m := range ms {
				if m.Kind == "bot" {
					continue
				}
				d := onlineDTO{Identity: m.Identity, Name: m.Name, Avatar: m.Avatar, Kind: m.Kind, Since: m.Since, Room: room,
					SpaceID: v.SpaceID, SpaceName: v.SpaceName, ChannelID: v.ChannelID, ChannelName: v.ChannelName}
				if x, ok := stats[m.Identity]; ok {
					d.Stats = &x
				}
				out = append(out, d)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SpaceName+out[i].ChannelName != out[j].SpaceName+out[j].ChannelName {
			return out[i].SpaceName+out[i].ChannelName < out[j].SpaceName+out[j].ChannelName
		}
		return out[i].Since < out[j].Since
	})
	httpx.JSON(w, http.StatusOK, out)
}

// canTouch：访客谁都能管；用户沿用 canManage（站长管所有人，管理员只管成员）。
func (s *Service) canTouch(ctx context.Context, actor *auth.User, identity string) (name string, ok bool) {
	id, isUser := strings.CutPrefix(identity, "u:")
	if !isUser {
		return identity, strings.HasPrefix(identity, "guest:")
	}
	u, err := s.St.Q.GetUserAdmin(ctx, id)
	if err != nil {
		return "", false
	}
	return u.DisplayName, canManage(actor, u)
}

func (s *Service) kick(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := auth.CurrentUser(ctx)
	var req struct {
		Identity string `json:"identity"`
	}
	if !httpx.Decode(w, r, &req) {
		return
	}
	room, ok := s.Presence.Find(req.Identity)
	if !ok {
		httpx.Error(w, http.StatusNotFound, "not_found", "这个人已经不在语音里了")
		return
	}
	name, ok := s.canTouch(ctx, actor, req.Identity)
	if !ok {
		httpx.Error(w, http.StatusForbidden, "forbidden", "只有站长能移出管理员")
		return
	}
	if gid, isGuest := strings.CutPrefix(req.Identity, "guest:"); isGuest {
		// 访客记录作废，旧 Cookie 不能再进
		_ = s.St.Q.KickGuest(ctx, db.KickGuestParams{KickedAt: sql.NullInt64{Int64: s.now().UnixMilli(), Valid: true}, ID: gid})
		if m := s.memberOf(room, req.Identity); m != "" {
			name = m
		}
	}
	s.remove(ctx, room, req.Identity)
	v := s.where(ctx, room)
	oplog.Write(ctx, s.St, actor, "voice.kick", name, strings.Trim(v.SpaceName+" / "+v.ChannelName, " /"))
	w.WriteHeader(http.StatusNoContent)
}

// remove 把人移出 LiveKit 房间；LiveKit 里已经没有他时，直接从在线列表里去掉。
func (s *Service) remove(ctx context.Context, room, identity string) {
	err := s.Rooms.RemoveParticipant(ctx, room, identity)
	if errors.Is(err, lk.ErrNotFound) {
		s.Presence.Drop(ctx, room, identity)
	} else if err != nil {
		slog.Warn("remove participant", "room", room, "err", err)
	}
}

func (s *Service) memberOf(room, identity string) string {
	for _, m := range s.Presence.Snapshot(room) {
		if m.Identity == identity {
			return m.Name
		}
	}
	return ""
}

func (s *Service) move(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := auth.CurrentUser(ctx)
	var req struct {
		Identity  string `json:"identity"`
		ChannelID string `json:"channel_id"`
	}
	if !httpx.Decode(w, r, &req) {
		return
	}
	userID, isUser := strings.CutPrefix(req.Identity, "u:")
	if !isUser {
		httpx.Error(w, http.StatusBadRequest, "not_user", "访客不能移动，只能移出")
		return
	}
	ch, err := s.St.Q.GetChannel(ctx, req.ChannelID)
	if err != nil || ch.Kind != "voice" {
		httpx.Error(w, http.StatusNotFound, "not_found", "目标语音频道不存在了")
		return
	}
	from, ok := s.Presence.Find(req.Identity)
	if !ok {
		httpx.Error(w, http.StatusNotFound, "not_found", "这个人已经不在语音里了")
		return
	}
	to := space.RoomName(ch.ID)
	if from == to {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	name, ok := s.canTouch(ctx, actor, req.Identity)
	if !ok {
		httpx.Error(w, http.StatusForbidden, "forbidden", "只有站长能移动管理员")
		return
	}
	if !s.Presence.Hub.SendUser(userID, "move", map[string]string{"space_id": ch.SpaceID, "channel_id": ch.ID}) {
		httpx.Error(w, http.StatusConflict, "offline", "他的页面没连上，没法移动，可以先移出")
		return
	}
	// 客户端会自己切过去；5 秒后还在原频道就移出
	time.AfterFunc(moveGrace, func() {
		if now, ok := s.Presence.Find(req.Identity); ok && now == from {
			s.remove(context.Background(), from, req.Identity)
		}
	})
	a, b := s.where(ctx, from), s.where(ctx, to)
	oplog.Write(ctx, s.St, actor, "voice.move", name, a.SpaceName+" / "+a.ChannelName+" → "+b.SpaceName+" / "+b.ChannelName)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) deleteUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := auth.CurrentUser(ctx)
	u, ok := s.target(w, r)
	if !ok {
		return
	}
	if !canManage(actor, u) || actor.ID == u.ID || u.SiteRole == "owner" {
		httpx.Error(w, http.StatusForbidden, "forbidden", "不能删除站长或自己")
		return
	}
	s.signOut(ctx, u.ID)
	if err := s.St.Q.ReassignSpaceOwner(ctx, db.ReassignSpaceOwnerParams{OwnerID: actor.ID, OwnerID_2: u.ID}); err != nil {
		internal(w, err)
		return
	}
	if err := s.St.Q.DeleteUser(ctx, u.ID); err != nil {
		internal(w, err)
		return
	}
	media.RemoveIcon(s.DataDir, u.AvatarUrl)
	oplog.Write(ctx, s.St, actor, "user.delete", u.DisplayName, "@"+u.Username)
	w.WriteHeader(http.StatusNoContent)
}
