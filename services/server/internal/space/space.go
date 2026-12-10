// Package space 管理社区与频道，并为语音频道签发 LiveKit 令牌。
package space

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"

	"lumospeak/server/internal/auth"
	"lumospeak/server/internal/httpx"
	"lumospeak/server/internal/lk"
	"lumospeak/server/internal/media"
	"lumospeak/server/internal/presence"
	"lumospeak/server/internal/settings"
	"lumospeak/server/internal/store"
	"lumospeak/server/internal/store/db"
)

const RoomPrefix = "ch_"

type Service struct {
	St       *store.Store
	Keys     lk.Keys
	Presence *presence.Presence
	Auth     *auth.Service
	Rooms    *lk.RoomService
	Settings *settings.Service
	DataDir  string
}

func RoomName(channelID string) string { return RoomPrefix + channelID }

// CreateDefault 为新站点建一个默认社区和两个语音频道，站长为管理员。
func (s *Service) CreateDefault(ctx context.Context, ownerID string) error {
	now := time.Now().UnixMilli()
	tx, err := s.St.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := s.St.Q.WithTx(tx)
	sid := ulid.Make().String()
	if err := q.CreateSpace(ctx, db.CreateSpaceParams{ID: sid, Name: "LumoSpeak", OwnerID: ownerID, CreatedAt: now}); err != nil {
		return err
	}
	if err := q.AddSpaceMember(ctx, db.AddSpaceMemberParams{SpaceID: sid, UserID: ownerID, Role: "admin", JoinedAt: now}); err != nil {
		return err
	}
	if err := q.CreateChannel(ctx, db.CreateChannelParams{
		ID: ulid.Make().String(), SpaceID: sid, Kind: "text", Name: "闲聊", VoiceQuality: "standard", CreatedAt: now,
	}); err != nil {
		return err
	}
	for i, name := range []string{"排位冲分", "娱乐局"} {
		if err := q.CreateChannel(ctx, db.CreateChannelParams{
			ID: ulid.Make().String(), SpaceID: sid, Kind: "voice", Name: name,
			Position: int64(i + 1), VoiceQuality: "standard", CreatedAt: now,
		}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// EnsureDefault 兼容旧库：已有站长但还没有社区时补建默认社区；每个社区至少有一个文字频道。
func (s *Service) EnsureDefault(ctx context.Context) error {
	if n, err := s.St.Q.CountSpaces(ctx); err != nil {
		return err
	} else if n > 0 {
		return s.ensureTextChannels(ctx)
	}
	var ownerID string
	err := s.St.DB.QueryRowContext(ctx, `SELECT id FROM users WHERE site_role = 'owner' ORDER BY created_at LIMIT 1`).Scan(&ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	slog.Info("creating default space")
	return s.CreateDefault(ctx, ownerID)
}

func (s *Service) ensureTextChannels(ctx context.Context) error {
	ids, err := s.St.Q.ListSpaceIDs(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		n, err := s.St.Q.CountTextChannels(ctx, id)
		if err != nil || n > 0 {
			continue
		}
		slog.Info("adding default text channel", "space", id)
		if err := s.St.Q.CreateChannel(ctx, db.CreateChannelParams{
			ID: ulid.Make().String(), SpaceID: id, Kind: "text", Name: "闲聊", Position: -1,
			VoiceQuality: "standard", CreatedAt: time.Now().UnixMilli(),
		}); err != nil {
			return err
		}
	}
	return nil
}

// JoinAll 让新注册的用户加入站点上的所有社区（私用站点，社区即全站）。
func (s *Service) JoinAll(ctx context.Context, userID string) error {
	ids, err := s.St.Q.ListSpaceIDs(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	for _, id := range ids {
		if err := s.St.Q.AddSpaceMember(ctx, db.AddSpaceMemberParams{SpaceID: id, UserID: userID, Role: "member", JoinedAt: now}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Routes(mux *http.ServeMux) {
	mux.Handle("GET /api/spaces", auth.Require(http.HandlerFunc(s.listSpaces)))
	mux.Handle("GET /api/spaces/{id}/channels", auth.Require(http.HandlerFunc(s.listChannels)))
	mux.Handle("POST /api/channels/{id}/rtc-token", auth.Require(http.HandlerFunc(s.rtcToken)))
	mux.Handle("POST /api/rtc/echo-token", auth.Require(http.HandlerFunc(s.echoToken)))
	mux.Handle("PUT /api/me/avatar", s.Auth.CSRF(auth.Require(http.HandlerFunc(s.putAvatar))))
	mux.Handle("DELETE /api/me/avatar", s.Auth.CSRF(auth.Require(http.HandlerFunc(s.deleteAvatar))))
	s.manageRoutes(mux)
}

func (s *Service) putAvatar(w http.ResponseWriter, r *http.Request) {
	u := auth.CurrentUser(r.Context())
	url, ok := saveIcon(w, r, s.DataDir)
	if !ok {
		return
	}
	if err := s.St.Q.UpdateAvatar(r.Context(), db.UpdateAvatarParams{AvatarUrl: url, ID: u.ID}); err != nil {
		media.RemoveIcon(s.DataDir, url)
		internal(w, err)
		return
	}
	media.RemoveIcon(s.DataDir, u.AvatarURL)
	httpx.JSON(w, http.StatusOK, map[string]string{"avatar_url": url})
}

func (s *Service) deleteAvatar(w http.ResponseWriter, r *http.Request) {
	u := auth.CurrentUser(r.Context())
	if err := s.St.Q.UpdateAvatar(r.Context(), db.UpdateAvatarParams{AvatarUrl: "", ID: u.ID}); err != nil {
		internal(w, err)
		return
	}
	media.RemoveIcon(s.DataDir, u.AvatarURL)
	w.WriteHeader(http.StatusNoContent)
}

type spaceDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
	Role string `json:"role"`
}

func (s *Service) listSpaces(w http.ResponseWriter, r *http.Request) {
	rows, err := s.St.Q.ListUserSpaces(r.Context(), auth.CurrentUser(r.Context()).ID)
	if err != nil {
		internal(w, err)
		return
	}
	out := make([]spaceDTO, 0, len(rows))
	for _, x := range rows {
		out = append(out, spaceDTO{ID: x.ID, Name: x.Name, Icon: x.Icon, Role: x.Role})
	}
	httpx.JSON(w, http.StatusOK, out)
}

type channelDTO struct {
	ID           string            `json:"id"`
	Kind         string            `json:"kind"`
	Name         string            `json:"name"`
	Position     int64             `json:"position"`
	GroupName    string            `json:"group_name"`
	UserLimit    int64             `json:"user_limit"`
	VoiceQuality string            `json:"voice_quality"`
	CreatedBy    string            `json:"created_by,omitempty"`
	CreatorName  string            `json:"creator_name,omitempty"`
	ExpiresAt    int64             `json:"expires_at,omitempty"` // 毫秒；0 = 永久
	CanManage    bool              `json:"can_manage,omitempty"` // 当前用户能改名 / 删除
	Room         string            `json:"room,omitempty"`
	Participants []presence.Member `json:"participants,omitempty"`
}

func (s *Service) member(ctx context.Context, spaceID, userID string) (string, bool) {
	role, err := s.St.Q.GetMemberRole(ctx, db.GetMemberRoleParams{SpaceID: spaceID, UserID: userID})
	return role, err == nil
}

func (s *Service) listChannels(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sid := r.PathValue("id")
	if _, ok := s.member(ctx, sid, auth.CurrentUser(ctx).ID); !ok {
		httpx.Error(w, http.StatusNotFound, "not_found", "这个社区不存在，或者你还没加入")
		return
	}
	rows, err := s.St.Q.ListChannels(ctx, sid)
	if err != nil {
		internal(w, err)
		return
	}
	u := auth.CurrentUser(ctx)
	now := time.Now().UnixMilli()
	out := make([]channelDTO, 0, len(rows))
	for _, c := range rows {
		if c.ExpiresAt.Valid && c.ExpiresAt.Int64 <= now {
			continue // 已到期，等清理任务删除
		}
		d := channelDTO{ID: c.ID, Kind: c.Kind, Name: c.Name, Position: c.Position, GroupName: c.GroupName, UserLimit: c.UserLimit, VoiceQuality: c.VoiceQuality,
			CreatedBy: c.CreatedBy.String, CreatorName: c.CreatorName, ExpiresAt: nullMs(c.ExpiresAt),
			CanManage: canManage(u, db.GetChannelRow{ExpiresAt: c.ExpiresAt, CreatedBy: c.CreatedBy})}
		if c.Kind == "voice" {
			d.Room = RoomName(c.ID)
			d.Participants = s.Presence.Snapshot(d.Room)
		}
		out = append(out, d)
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (s *Service) rtcToken(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := auth.CurrentUser(ctx)
	ch, err := s.St.Q.GetChannel(ctx, r.PathValue("id"))
	if err != nil || ch.Kind != "voice" {
		httpx.Error(w, http.StatusNotFound, "not_found", "这个语音频道不存在了，刷新一下")
		return
	}
	role, ok := s.member(ctx, ch.SpaceID, u.ID)
	if !ok {
		httpx.Error(w, http.StatusNotFound, "not_found", "这个语音频道不存在了，刷新一下")
		return
	}
	room := RoomName(ch.ID)
	identity := "u:" + u.ID
	if ch.UserLimit > 0 {
		members := s.Presence.Snapshot(room)
		already := false
		for _, m := range members {
			already = already || m.Identity == identity
		}
		if !already && int64(len(members)) >= ch.UserLimit {
			httpx.Error(w, http.StatusConflict, "channel_full", "频道满员了，换个频道或者等等")
			return
		}
	}
	tok, err := s.MemberToken(u, role, room)
	if err != nil {
		internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{
		"token": tok, "room": room, "identity": identity, "voice_quality": ch.VoiceQuality,
	})
}

// MemberToken 为成员签发进入房间的 LiveKit 令牌（10 分钟，只用于建立连接）。
func (s *Service) MemberToken(u *auth.User, spaceRole, room string) (string, error) {
	role := spaceRole
	if u.Role == "owner" || u.Role == "admin" {
		role = "admin"
	}
	meta, _ := json.Marshal(map[string]any{"kind": "user", "role": role, "avatar": u.AvatarURL, "replay": false})
	return s.Keys.Sign(lk.Claims{
		Subject:  "u:" + u.ID,
		Name:     u.DisplayName,
		Metadata: string(meta),
		Video: &lk.VideoGrant{
			RoomJoin: true, Room: room,
			CanPublish: lk.Bool(true), CanSubscribe: lk.Bool(true), CanPublishData: lk.Bool(true),
			CanPublishSources: []string{"microphone", "screen_share", "screen_share_audio"},
		},
	}, 10*time.Minute, time.Now())
}

// SpaceRole 返回用户在社区中的角色（admin | member）。
func (s *Service) SpaceRole(ctx context.Context, spaceID, userID string) (string, bool) {
	return s.member(ctx, spaceID, userID)
}

// Resolve 实现 presence.Resolver：ch_<channel_id> → 社区与频道。
func (s *Service) Resolve(ctx context.Context, room string) (presence.RoomInfo, bool) {
	id, ok := strings.CutPrefix(room, RoomPrefix)
	if !ok {
		return presence.RoomInfo{}, false
	}
	ch, err := s.St.Q.GetChannel(ctx, id)
	if err != nil {
		return presence.RoomInfo{}, false
	}
	return presence.RoomInfo{SpaceID: ch.SpaceID, ChannelID: ch.ID}, true
}

// WSAuth 实现 presence.Auth。
type WSAuth struct{ S *Service }

func (a WSAuth) UserID(r *http.Request) (string, bool) {
	if u := auth.CurrentUser(r.Context()); u != nil {
		return u.ID, true
	}
	return "", false
}

func (a WSAuth) CanSubscribe(ctx context.Context, userID, spaceID string) bool {
	_, ok := a.S.member(ctx, spaceID, userID)
	return ok
}

func (a WSAuth) VoiceRooms(ctx context.Context, spaceID string) []string {
	rows, err := a.S.St.Q.ListChannels(ctx, spaceID)
	if err != nil {
		return nil
	}
	var out []string
	for _, c := range rows {
		if c.Kind == "voice" {
			out = append(out, RoomName(c.ID))
		}
	}
	return out
}

func internal(w http.ResponseWriter, err error) {
	slog.Error("internal error", "err", err)
	httpx.Error(w, http.StatusInternalServerError, "internal", "服务器出了点问题，稍后再试")
}
