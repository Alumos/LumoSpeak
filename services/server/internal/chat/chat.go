// Package chat 实现文字频道和语音房间的侧边聊天（docs/02 §6）。
// 文字频道消息经 /ws 推给社区订阅者；房间消息由服务器经 LiveKit data（topic=chat）
// 发给房间里的所有人，访客也能收到，且客户端无法冒充服务器。
package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/oklog/ulid/v2"

	"lumospeak/server/internal/auth"
	"lumospeak/server/internal/guest"
	"lumospeak/server/internal/httpx"
	"lumospeak/server/internal/lk"
	"lumospeak/server/internal/presence"
	"lumospeak/server/internal/ratelimit"
	"lumospeak/server/internal/space"
	"lumospeak/server/internal/store"
	"lumospeak/server/internal/store/db"
)

const (
	maxBody  = 2000
	pageSize = 50
	Topic    = "chat"
)

// Emojis 是可用的表情反应。
var Emojis = []string{"👍", "😂", "🔥", "❤️", "😮", "👀"}

type Service struct {
	St     *store.Store
	Auth   *auth.Service
	Space  *space.Service
	Guests *guest.Service
	Rooms  *lk.RoomService
	Hub    *presence.Hub

	once    sync.Once
	perUser *ratelimit.Limiter
}

// actor 是发消息的人：成员或访客。
type actor struct {
	id, name string
	user     *auth.User
	room     string // 访客所在房间
	chat     bool   // 访客是否允许聊天
}

// target 是消息所属的位置：文字频道或语音房间。
type target struct {
	channelID string
	spaceID   string
	room      string
	admin     bool // 当前用户能否删除别人的消息
}

func (s *Service) Routes(mux *http.ServeMux) {
	s.once.Do(func() { s.perUser = ratelimit.New(20, 10*time.Second) })
	member := func(h http.HandlerFunc) http.Handler { return s.Auth.CSRF(auth.Require(h)) }
	read := func(h http.HandlerFunc) http.Handler { return auth.Require(h) }

	mux.Handle("GET /api/channels/{id}/messages", read(s.memberChannel(s.list)))
	mux.Handle("POST /api/channels/{id}/messages", member(s.memberChannel(s.send)))
	mux.Handle("GET /api/rooms/{room}/messages", read(s.memberRoom(s.list)))
	mux.Handle("POST /api/rooms/{room}/messages", member(s.memberRoom(s.send)))
	mux.Handle("POST /api/messages/{id}/reactions", member(s.memberMessage(s.react)))
	mux.Handle("DELETE /api/messages/{id}", member(s.memberMessage(s.remove)))

	mux.HandleFunc("GET /api/guest/messages", s.guestRoom(s.list))
	mux.Handle("POST /api/guest/messages", s.Auth.CSRF(s.guestRoom(s.send)))
	mux.Handle("POST /api/guest/messages/{id}/reactions", s.Auth.CSRF(s.guestMessage(s.react)))
}

type handler func(w http.ResponseWriter, r *http.Request, a actor, t target)

func memberActor(u *auth.User) actor {
	return actor{id: "u:" + u.ID, name: u.DisplayName, user: u, chat: true}
}

var errNotFound = &auth.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "找不到这个聊天，刷新一下"}

func (s *Service) channelTarget(ctx context.Context, u *auth.User, channelID string) (target, bool) {
	ch, err := s.St.Q.GetChannel(ctx, channelID)
	if err != nil || ch.Kind != "text" {
		return target{}, false
	}
	role, ok := s.Space.SpaceRole(ctx, ch.SpaceID, u.ID)
	if !ok {
		return target{}, false
	}
	return target{channelID: ch.ID, spaceID: ch.SpaceID, admin: role == "admin" || u.Role == "owner" || u.Role == "admin"}, true
}

func (s *Service) memberChannel(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := auth.CurrentUser(r.Context())
		t, ok := s.channelTarget(r.Context(), u, r.PathValue("id"))
		if !ok {
			errNotFound.Write(w)
			return
		}
		h(w, r, memberActor(u), t)
	}
}

func (s *Service) memberRoom(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := auth.CurrentUser(r.Context())
		room := r.PathValue("room")
		access, admin := s.Guests.RoomAccess(r.Context(), u, room)
		if !access {
			errNotFound.Write(w)
			return
		}
		h(w, r, memberActor(u), target{room: room, admin: admin})
	}
}

// memberMessage 按消息所在位置检查权限。
func (s *Service) memberMessage(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		u := auth.CurrentUser(ctx)
		m, err := s.St.Q.GetMessage(ctx, r.PathValue("id"))
		if err != nil {
			errNotFound.Write(w)
			return
		}
		var t target
		var ok bool
		if m.ChannelID.Valid {
			t, ok = s.channelTarget(ctx, u, m.ChannelID.String)
		} else {
			var access bool
			access, t.admin = s.Guests.RoomAccess(ctx, u, m.RoomName.String)
			t.room, ok = m.RoomName.String, access
		}
		if !ok {
			errNotFound.Write(w)
			return
		}
		h(w, r, memberActor(u), t)
	}
}

func (s *Service) guestActor(r *http.Request) (actor, bool) {
	g, room, p, ok := s.Guests.Current(r)
	if !ok {
		return actor{}, false
	}
	return actor{id: "guest:" + g.ID, name: g.Nickname, room: room, chat: p.Chat}, true
}

func noGuest(w http.ResponseWriter) {
	httpx.Error(w, http.StatusUnauthorized, "no_guest", "访客身份已失效，重新输入房间信息")
}

func (s *Service) guestRoom(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := s.guestActor(r)
		if !ok {
			noGuest(w)
			return
		}
		h(w, r, a, target{room: a.room})
	}
}

func (s *Service) guestMessage(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := s.guestActor(r)
		if !ok {
			noGuest(w)
			return
		}
		m, err := s.St.Q.GetMessage(r.Context(), r.PathValue("id"))
		if err != nil || m.RoomName.String != a.room {
			errNotFound.Write(w)
			return
		}
		h(w, r, a, target{room: a.room})
	}
}

// ---- 数据与推送 ----

type MessageDTO struct {
	ID         string              `json:"id"`
	ChannelID  string              `json:"channel_id,omitempty"`
	Room       string              `json:"room,omitempty"`
	AuthorID   string              `json:"author_id"`
	AuthorName string              `json:"author_name"`
	Body       string              `json:"body"`
	ReplyTo    string              `json:"reply_to,omitempty"`
	CreatedAt  int64               `json:"created_at"`
	Reactions  map[string][]string `json:"reactions"` // emoji → 作者身份列表
}

func toDTO(m db.Message) MessageDTO {
	return MessageDTO{ID: m.ID, ChannelID: m.ChannelID.String, Room: m.RoomName.String, AuthorID: m.AuthorID,
		AuthorName: m.AuthorName, Body: m.Body, ReplyTo: m.ReplyTo.String, CreatedAt: m.CreatedAt, Reactions: map[string][]string{}}
}

// publish 把事件推给这个位置上的所有人。
func (s *Service) publish(ctx context.Context, t target, typ string, d any) {
	if t.channelID != "" {
		s.Hub.Send(t.spaceID, typ, d)
		return
	}
	b, _ := json.Marshal(map[string]any{"t": typ, "d": d})
	if err := s.Rooms.SendData(context.WithoutCancel(ctx), t.room, Topic, b); err != nil {
		slog.Debug("chat send data", "room", t.room, "err", err) // 房间里没人时 LiveKit 会拒绝，消息已入库
	}
}

func (s *Service) list(w http.ResponseWriter, r *http.Request, _ actor, t target) {
	ctx := r.Context()
	before := r.URL.Query().Get("before")
	if before == "" {
		before = "~" // 比任何 ULID 都大
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = pageSize
	}
	var rows []db.Message
	var err error
	if t.channelID != "" {
		rows, err = s.St.Q.ListChannelMessages(ctx, db.ListChannelMessagesParams{
			ChannelID: sql.NullString{String: t.channelID, Valid: true}, ID: before, Limit: int64(limit)})
	} else {
		rows, err = s.St.Q.ListRoomMessages(ctx, db.ListRoomMessagesParams{
			RoomName: sql.NullString{String: t.room, Valid: true}, ID: before, Limit: int64(limit)})
	}
	if err != nil {
		internal(w, err)
		return
	}
	out := make([]MessageDTO, len(rows))
	ids := make([]string, len(rows))
	for i, m := range rows { // 查询是倒序，返回正序
		out[len(rows)-1-i] = toDTO(m)
		ids[len(rows)-1-i] = m.ID
	}
	if len(ids) > 0 {
		rs, err := s.St.Q.ListReactions(ctx, ids)
		if err != nil {
			internal(w, err)
			return
		}
		idx := map[string]int{}
		for i, id := range ids {
			idx[id] = i
		}
		for _, x := range rs {
			m := &out[idx[x.MessageID]]
			m.Reactions[x.Emoji] = append(m.Reactions[x.Emoji], x.AuthorID)
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (s *Service) send(w http.ResponseWriter, r *http.Request, a actor, t target) {
	var req struct {
		Body    string `json:"body"`
		ReplyTo string `json:"reply_to"`
	}
	if !httpx.Decode(w, r, &req) {
		return
	}
	if !a.chat {
		httpx.Error(w, http.StatusForbidden, "forbidden", "这个房间不允许访客发言")
		return
	}
	if ok, _ := s.perUser.Allow(a.id); !ok {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "发得太快了，歇一下")
		return
	}
	body := strings.TrimSpace(req.Body)
	if n := utf8.RuneCountInString(body); n == 0 || n > maxBody {
		httpx.Error(w, http.StatusBadRequest, "bad_body", "消息不能为空，最多 2000 字")
		return
	}
	ctx := r.Context()
	m := db.CreateMessageParams{ID: ulid.Make().String(), AuthorID: a.id, AuthorName: a.name, Body: body, CreatedAt: time.Now().UnixMilli()}
	if t.channelID != "" {
		m.ChannelID = sql.NullString{String: t.channelID, Valid: true}
	} else {
		m.RoomName = sql.NullString{String: t.room, Valid: true}
	}
	if req.ReplyTo != "" {
		if p, err := s.St.Q.GetMessage(ctx, req.ReplyTo); err == nil && p.ChannelID == m.ChannelID && p.RoomName == m.RoomName {
			m.ReplyTo = sql.NullString{String: p.ID, Valid: true}
		}
	}
	if err := s.St.Q.CreateMessage(ctx, m); err != nil {
		internal(w, err)
		return
	}
	dto := toDTO(db.Message{ID: m.ID, ChannelID: m.ChannelID, RoomName: m.RoomName, AuthorID: m.AuthorID,
		AuthorName: m.AuthorName, Body: m.Body, ReplyTo: m.ReplyTo, CreatedAt: m.CreatedAt})
	s.publish(ctx, t, "msg.new", dto)
	httpx.JSON(w, http.StatusOK, dto)
}

type eventRef struct {
	ChannelID string `json:"channel_id,omitempty"`
	Room      string `json:"room,omitempty"`
}

func (s *Service) react(w http.ResponseWriter, r *http.Request, a actor, t target) {
	var req struct {
		Emoji string `json:"emoji"`
		On    bool   `json:"on"`
	}
	if !httpx.Decode(w, r, &req) {
		return
	}
	if !slices.Contains(Emojis, req.Emoji) {
		httpx.Error(w, http.StatusBadRequest, "bad_emoji", "不支持这个表情")
		return
	}
	if ok, _ := s.perUser.Allow(a.id); !ok {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "点得太快了，歇一下")
		return
	}
	ctx := r.Context()
	id := r.PathValue("id")
	var err error
	if req.On {
		err = s.St.Q.AddReaction(ctx, db.AddReactionParams{MessageID: id, AuthorID: a.id, Emoji: req.Emoji})
	} else {
		err = s.St.Q.RemoveReaction(ctx, db.RemoveReactionParams{MessageID: id, AuthorID: a.id, Emoji: req.Emoji})
	}
	if err != nil {
		internal(w, err)
		return
	}
	s.publish(ctx, t, "reaction", struct {
		eventRef
		MessageID string `json:"message_id"`
		Emoji     string `json:"emoji"`
		AuthorID  string `json:"author_id"`
		On        bool   `json:"on"`
	}{eventRef{t.channelID, t.room}, id, req.Emoji, a.id, req.On})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) remove(w http.ResponseWriter, r *http.Request, a actor, t target) {
	ctx := r.Context()
	m, err := s.St.Q.GetMessage(ctx, r.PathValue("id"))
	if err != nil {
		errNotFound.Write(w)
		return
	}
	if m.AuthorID != a.id && !t.admin {
		httpx.Error(w, http.StatusForbidden, "forbidden", "只能删除自己的消息")
		return
	}
	if err := s.St.Q.DeleteMessage(ctx, db.DeleteMessageParams{DeletedAt: sql.NullInt64{Int64: time.Now().UnixMilli(), Valid: true}, ID: m.ID}); err != nil {
		internal(w, err)
		return
	}
	s.publish(ctx, t, "msg.del", struct {
		eventRef
		ID string `json:"id"`
	}{eventRef{t.channelID, t.room}, m.ID})
	w.WriteHeader(http.StatusNoContent)
}

func internal(w http.ResponseWriter, err error) {
	slog.Error("internal error", "err", err)
	httpx.Error(w, http.StatusInternalServerError, "internal", "服务器出了点问题，稍后再试")
}
