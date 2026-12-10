// Package guest 实现房间口令：临时房间、常驻频道的访客链接，以及无需注册的访客进房（docs/02 §4）。
package guest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/oklog/ulid/v2"

	"lumospeak/server/internal/auth"
	"lumospeak/server/internal/bootstrap"
	"lumospeak/server/internal/httpx"
	"lumospeak/server/internal/lk"
	"lumospeak/server/internal/presence"
	"lumospeak/server/internal/ratelimit"
	"lumospeak/server/internal/settings"
	"lumospeak/server/internal/space"
	"lumospeak/server/internal/store"
	"lumospeak/server/internal/store/db"
)

const (
	CookieGuest = "lumo_g"
	TempPrefix  = "tmp_"
	codeLen     = 6
	guestTTL    = 12 * time.Hour
)

type Service struct {
	St       *store.Store
	Auth     *auth.Service
	Space    *space.Service
	Keys     lk.Keys
	Rooms    *lk.RoomService
	Presence *presence.Presence
	Settings *settings.Service
	Now      func() time.Time

	once   sync.Once
	byIP   *ratelimit.Limiter // 访客加入：每个 IP 每分钟 5 次
	byCode *ratelimit.Limiter // 每个口令每分钟 20 次，防分布式爆破
	lookup *ratelimit.Limiter // 公开查询口令：每个 IP 每分钟 30 次
	fails  *ratelimit.Backoff // 连续输错后指数退避
	anon   *ratelimit.Limiter // 匿名建房：每个 IP 每小时 3 次
}

// Perms 是访客在房间里能做的事。
type Perms struct {
	Speak  bool `json:"speak"`
	Chat   bool `json:"chat"`
	Screen bool `json:"screen"`
	Music  bool `json:"music"`
}

var defaultPerms = Perms{Speak: true, Chat: true}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) init() {
	s.once.Do(func() {
		s.byIP = ratelimit.New(5, time.Minute)
		s.byCode = ratelimit.New(20, time.Minute)
		s.lookup = ratelimit.New(30, time.Minute)
		s.fails = ratelimit.NewBackoff(3, 30*time.Second, 15*time.Minute)
		s.anon = ratelimit.New(3, time.Hour)
	})
}

func (s *Service) Routes(mux *http.ServeMux) {
	s.init()
	member := func(h http.HandlerFunc) http.Handler { return s.Auth.CSRF(auth.Require(h)) }
	mux.HandleFunc("GET /api/join/{code}", s.handleInfo)
	mux.Handle("POST /api/join/{code}/rtc-token", member(s.handleMemberToken))
	mux.Handle("POST /api/rooms", s.Auth.CSRF(http.HandlerFunc(s.handleCreateRoom))) // 匿名建房开关打开时不要求登录
	mux.Handle("POST /api/rooms/{room}/kick", member(s.handleKick))
	mux.Handle("POST /api/rooms/{room}/replay", member(s.handleMemberReplay))
	mux.Handle("GET /api/channels/{id}/join-codes", auth.Require(http.HandlerFunc(s.handleListChannelCodes)))
	mux.Handle("POST /api/channels/{id}/join-codes", member(s.handleCreateChannelCode))
	mux.Handle("DELETE /api/join-codes/{code}", member(s.handleRevoke))

	mux.Handle("POST /api/guest/join", s.Auth.CSRF(http.HandlerFunc(s.handleJoin)))
	mux.HandleFunc("GET /api/guest/session", s.handleSession)
	mux.Handle("POST /api/guest/rtc-token", s.Auth.CSRF(http.HandlerFunc(s.handleGuestToken)))
	mux.Handle("POST /api/guest/leave", s.Auth.CSRF(http.HandlerFunc(s.handleLeave)))
	mux.Handle("POST /api/guest/upgrade", s.Auth.CSRF(http.HandlerFunc(s.handleUpgrade)))
	mux.Handle("POST /api/guest/replay", s.Auth.CSRF(http.HandlerFunc(s.handleGuestReplay)))
}

// ---- 口令查询与成员进房 ----

type infoDTO struct {
	Code          string `json:"code"`
	Title         string `json:"title"`
	Kind          string `json:"kind"` // temp | channel
	NeedsPassword bool   `json:"needs_password"`
	MemberCount   int    `json:"member_count"`
	ExpiresAt     int64  `json:"expires_at"`
	CanManage     bool   `json:"can_manage"`
}

var errNotFound = &auth.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "房间不存在或已经关闭"}

func (s *Service) active(ctx context.Context, code string) (db.JoinCode, error) {
	return s.St.Q.GetActiveJoinCode(ctx, db.GetActiveJoinCodeParams{Code: auth.NormalizeCode(code), ExpiresAt: s.now().UnixMilli()})
}

func (s *Service) handleInfo(w http.ResponseWriter, r *http.Request) {
	if ok, _ := s.lookup.Allow(s.Auth.IP.Get(r)); !ok {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "查询太频繁了，过一分钟再试")
		return
	}
	jc, err := s.active(r.Context(), r.PathValue("code"))
	if err != nil {
		errNotFound.Write(w)
		return
	}
	u := auth.CurrentUser(r.Context())
	httpx.JSON(w, http.StatusOK, infoDTO{
		Code: jc.Code, Title: jc.Title, Kind: jc.TargetKind, NeedsPassword: jc.PwHash.Valid,
		MemberCount: len(s.Presence.Snapshot(jc.RoomName)), ExpiresAt: jc.ExpiresAt,
		CanManage: u != nil && s.canManage(r.Context(), u, jc),
	})
}

func siteAdmin(u *auth.User) bool { return u.Role == "owner" || u.Role == "admin" }

// canManage：站长/站点管理员、口令创建者、频道所在社区的管理员。
func (s *Service) canManage(ctx context.Context, u *auth.User, jc db.JoinCode) bool {
	if siteAdmin(u) || (jc.CreatedBy.Valid && jc.CreatedBy.String == u.ID) {
		return true
	}
	if jc.TargetKind == "channel" {
		if ch, err := s.St.Q.GetChannel(ctx, jc.ChannelID.String); err == nil {
			role, ok := s.Space.SpaceRole(ctx, ch.SpaceID, u.ID)
			return ok && role == "admin"
		}
	}
	return false
}

// RoomAccess 判断成员能否进入房间、能否管理房间里的人。
func (s *Service) RoomAccess(ctx context.Context, u *auth.User, room string) (access, admin bool) {
	return s.roomAccess(ctx, u, room)
}

// Current 返回当前请求的访客身份（lumo_g Cookie）及其房间、权限。
func (s *Service) Current(r *http.Request) (g db.Guest, room string, p Perms, ok bool) {
	g, jc, ok := s.current(r)
	if !ok {
		return g, "", p, false
	}
	return g, jc.RoomName, perms(jc), true
}

func (s *Service) roomAccess(ctx context.Context, u *auth.User, room string) (access, admin bool) {
	if id, ok := strings.CutPrefix(room, space.RoomPrefix); ok {
		ch, err := s.St.Q.GetChannel(ctx, id)
		if err != nil {
			return false, false
		}
		role, ok := s.Space.SpaceRole(ctx, ch.SpaceID, u.ID)
		return ok, ok && (role == "admin" || siteAdmin(u))
	}
	if code, ok := strings.CutPrefix(room, TempPrefix); ok {
		jc, err := s.active(ctx, code)
		if err != nil {
			return false, false
		}
		return true, siteAdmin(u) || (jc.CreatedBy.Valid && jc.CreatedBy.String == u.ID)
	}
	return false, false
}

func (s *Service) voiceQuality(ctx context.Context, jc db.JoinCode) string {
	if jc.TargetKind == "channel" {
		if ch, err := s.St.Q.GetChannel(ctx, jc.ChannelID.String); err == nil {
			return ch.VoiceQuality
		}
	}
	return "standard"
}

func (s *Service) handleMemberToken(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := auth.CurrentUser(ctx)
	jc, err := s.active(ctx, r.PathValue("code"))
	if err != nil {
		errNotFound.Write(w)
		return
	}
	access, _ := s.roomAccess(ctx, u, jc.RoomName)
	if !access {
		errNotFound.Write(w)
		return
	}
	role := "member"
	if jc.TargetKind == "channel" {
		if ch, err := s.St.Q.GetChannel(ctx, jc.ChannelID.String); err == nil {
			role, _ = s.Space.SpaceRole(ctx, ch.SpaceID, u.ID)
		}
	}
	tok, err := s.Space.MemberToken(u, role, jc.RoomName)
	if err != nil {
		internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{
		"token": tok, "room": jc.RoomName, "identity": "u:" + u.ID, "voice_quality": s.voiceQuality(ctx, jc),
	})
}

// ---- 创建与作废口令 ----

type codeReq struct {
	Title     string `json:"title"`
	Password  string `json:"password"`
	TTLHours  int64  `json:"ttl_hours"`
	MaxGuests int64  `json:"max_guests"`
}

type codeDTO struct {
	Code          string `json:"code"`
	Title         string `json:"title"`
	Kind          string `json:"kind"`
	NeedsPassword bool   `json:"needs_password"`
	MaxGuests     int64  `json:"max_guests"`
	ExpiresAt     int64  `json:"expires_at"`
}

func toDTO(jc db.JoinCode) codeDTO {
	return codeDTO{Code: jc.Code, Title: jc.Title, Kind: jc.TargetKind, NeedsPassword: jc.PwHash.Valid, MaxGuests: jc.MaxGuests, ExpiresAt: jc.ExpiresAt}
}

func (req *codeReq) validate(maxTTL int64) *auth.Problem {
	req.Title = strings.TrimSpace(req.Title)
	if utf8.RuneCountInString(req.Title) > 32 {
		return &auth.Problem{Status: http.StatusBadRequest, Code: "bad_title", Message: "房间名最多 32 个字"}
	}
	if n := utf8.RuneCountInString(req.Password); req.Password != "" && (n < 4 || n > 32) {
		return &auth.Problem{Status: http.StatusBadRequest, Code: "bad_password", Message: "房间密码需要 4–32 位，或者留空"}
	}
	if req.TTLHours == 0 {
		req.TTLHours = 24
	}
	if req.TTLHours < 1 || req.TTLHours > maxTTL {
		return &auth.Problem{Status: http.StatusBadRequest, Code: "bad_ttl", Message: fmt.Sprintf("有效期 1–%d 小时", maxTTL)}
	}
	if req.MaxGuests < 0 || req.MaxGuests > 50 {
		return &auth.Problem{Status: http.StatusBadRequest, Code: "bad_max_guests", Message: "访客上限 0–50（0 为不限）"}
	}
	return nil
}

// insertCode 生成不重复的口令并写库；room 为空时用 tmp_<code>。
func (s *Service) insertCode(ctx context.Context, req codeReq, kind, channelID, room, createdBy string) (db.JoinCode, error) {
	now := s.now()
	dp := defaultPerms
	if s.Settings != nil {
		g := s.Settings.Must(ctx).GuestPerms
		dp.Speak, dp.Chat, dp.Music = g.Speak, g.Chat, g.Music
	}
	perms, _ := json.Marshal(dp)
	p := db.CreateJoinCodeParams{
		TargetKind: kind, Title: req.Title, CreatedBy: sql.NullString{String: createdBy, Valid: createdBy != ""},
		MaxGuests: req.MaxGuests, GuestPerms: string(perms),
		ExpiresAt: now.Add(time.Duration(req.TTLHours) * time.Hour).UnixMilli(), LastActiveAt: now.UnixMilli(), CreatedAt: now.UnixMilli(),
	}
	if channelID != "" {
		p.ChannelID = sql.NullString{String: channelID, Valid: true}
	}
	if req.Password != "" {
		p.PwHash = sql.NullString{String: auth.HashPassword(req.Password), Valid: true}
	}
	for range 5 {
		p.Code = auth.RandomCode(codeLen)
		p.RoomName = room
		if p.RoomName == "" {
			p.RoomName = TempPrefix + p.Code
		}
		err := s.St.Q.CreateJoinCode(ctx, p)
		if err == nil {
			return s.St.Q.GetJoinCode(ctx, p.Code)
		}
		if !strings.Contains(err.Error(), "UNIQUE") {
			return db.JoinCode{}, err
		}
	}
	return db.JoinCode{}, errors.New("join code space exhausted")
}

func (s *Service) handleCreateRoom(w http.ResponseWriter, r *http.Request) {
	var req codeReq
	if !httpx.Decode(w, r, &req) {
		return
	}
	u := auth.CurrentUser(r.Context())
	maxTTL, createdBy := int64(7*24), ""
	if u == nil {
		// 未登录：需要站长打开"允许匿名创建临时房间"，并按 IP 限流
		if s.Settings == nil || !s.Settings.Must(r.Context()).AnonTempRooms {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "登录后才能开房间")
			return
		}
		s.init()
		if ok, _ := s.anon.Allow(s.Auth.IP.Get(r)); !ok {
			httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "开房间太频繁了，过一会儿再试")
			return
		}
		maxTTL = 24
	} else {
		createdBy = u.ID
	}
	if p := req.validate(maxTTL); p != nil {
		p.Write(w)
		return
	}
	if req.Title == "" {
		req.Title = "临时房间"
		if u != nil {
			req.Title = u.DisplayName + " 的房间"
		}
	}
	jc, err := s.insertCode(r.Context(), req, "temp", "", "", createdBy)
	if err != nil {
		internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, toDTO(jc))
}

// channelAdmin 返回语音频道，并要求当前用户是该社区或站点的管理员。
func (s *Service) channelAdmin(w http.ResponseWriter, r *http.Request) (db.GetChannelRow, bool) {
	ctx := r.Context()
	u := auth.CurrentUser(ctx)
	ch, err := s.St.Q.GetChannel(ctx, r.PathValue("id"))
	if err != nil || ch.Kind != "voice" {
		httpx.Error(w, http.StatusNotFound, "not_found", "这个语音频道不存在了，刷新一下")
		return ch, false
	}
	role, ok := s.Space.SpaceRole(ctx, ch.SpaceID, u.ID)
	if !ok {
		httpx.Error(w, http.StatusNotFound, "not_found", "这个语音频道不存在了，刷新一下")
		return ch, false
	}
	if role != "admin" && !siteAdmin(u) {
		httpx.Error(w, http.StatusForbidden, "forbidden", "只有管理员可以邀请访客进常驻频道")
		return ch, false
	}
	return ch, true
}

func (s *Service) handleCreateChannelCode(w http.ResponseWriter, r *http.Request) {
	var req codeReq
	if !httpx.Decode(w, r, &req) {
		return
	}
	ch, ok := s.channelAdmin(w, r)
	if !ok {
		return
	}
	if p := req.validate(30 * 24); p != nil {
		p.Write(w)
		return
	}
	req.Title = ch.Name
	jc, err := s.insertCode(r.Context(), req, "channel", ch.ID, space.RoomName(ch.ID), auth.CurrentUser(r.Context()).ID)
	if err != nil {
		internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, toDTO(jc))
}

func (s *Service) handleListChannelCodes(w http.ResponseWriter, r *http.Request) {
	ch, ok := s.channelAdmin(w, r)
	if !ok {
		return
	}
	rows, err := s.St.Q.ListChannelJoinCodes(r.Context(), db.ListChannelJoinCodesParams{
		ChannelID: sql.NullString{String: ch.ID, Valid: true}, ExpiresAt: s.now().UnixMilli(),
	})
	if err != nil {
		internal(w, err)
		return
	}
	out := make([]codeDTO, 0, len(rows))
	for _, jc := range rows {
		out = append(out, toDTO(jc))
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (s *Service) handleRevoke(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	jc, err := s.St.Q.GetJoinCode(ctx, auth.NormalizeCode(r.PathValue("code")))
	if err != nil || jc.RevokedAt.Valid || !s.canManage(ctx, auth.CurrentUser(ctx), jc) {
		errNotFound.Write(w)
		return
	}
	if err := s.destroy(ctx, jc); err != nil {
		internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// destroy 作废口令并立即移出在线访客；临时房间连同房间一起关闭。
func (s *Service) destroy(ctx context.Context, jc db.JoinCode) error {
	now := s.now().UnixMilli()
	if _, err := s.St.Q.RevokeJoinCode(ctx, db.RevokeJoinCodeParams{RevokedAt: sql.NullInt64{Int64: now, Valid: true}, Code: jc.Code}); err != nil {
		return err
	}
	ids, err := s.St.Q.ListGuestIDsByCode(ctx, jc.Code)
	if err != nil {
		return err
	}
	for _, id := range ids {
		_ = s.St.Q.KickGuest(ctx, db.KickGuestParams{KickedAt: sql.NullInt64{Int64: now, Valid: true}, ID: id})
		if s.online(jc.RoomName, "guest:"+id) {
			if err := s.Rooms.RemoveParticipant(ctx, jc.RoomName, "guest:"+id); err != nil {
				slog.Warn("remove guest", "room", jc.RoomName, "err", err)
			}
		}
	}
	if jc.TargetKind == "temp" && len(s.Presence.Snapshot(jc.RoomName)) > 0 {
		if err := s.Rooms.DeleteRoom(ctx, jc.RoomName); err != nil {
			slog.Warn("delete temp room", "room", jc.RoomName, "err", err)
		}
	}
	if jc.TargetKind == "temp" {
		if _, err := s.St.Q.DeleteRoomMessages(ctx, sql.NullString{String: jc.RoomName, Valid: true}); err != nil {
			slog.Warn("delete temp room messages", "err", err)
		}
	}
	slog.Info("join code closed", "kind", jc.TargetKind, "room", jc.RoomName)
	return nil
}

func (s *Service) online(room, identity string) bool {
	for _, m := range s.Presence.Snapshot(room) {
		if m.Identity == identity {
			return true
		}
	}
	return false
}

func (s *Service) handleKick(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Identity string `json:"identity"`
	}
	if !httpx.Decode(w, r, &req) {
		return
	}
	ctx := r.Context()
	u := auth.CurrentUser(ctx)
	room := r.PathValue("room")
	access, admin := s.roomAccess(ctx, u, room)
	if !access {
		errNotFound.Write(w)
		return
	}
	if id, ok := strings.CutPrefix(req.Identity, "guest:"); ok {
		g, err := s.St.Q.GetGuest(ctx, id)
		if err != nil {
			httpx.Error(w, http.StatusNotFound, "not_found", "这个人已经不在房间里了")
			return
		}
		if jc, err := s.St.Q.GetJoinCode(ctx, g.JoinCode); err != nil || jc.RoomName != room {
			httpx.Error(w, http.StatusNotFound, "not_found", "这个人已经不在房间里了")
			return
		}
		_ = s.St.Q.KickGuest(ctx, db.KickGuestParams{KickedAt: sql.NullInt64{Int64: s.now().UnixMilli(), Valid: true}, ID: id})
	} else if !admin {
		httpx.Error(w, http.StatusForbidden, "forbidden", "只有管理员可以把成员移出房间")
		return
	}
	if err := s.Rooms.RemoveParticipant(ctx, room, req.Identity); err != nil {
		slog.Warn("kick", "room", room, "err", err)
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- 30 秒回放的透明性标记 ----

// 开启回放缓存的人，名字旁向所有人显示一个标记（docs/02 §5.4）。
// 标记由服务器写进参与者 attributes，客户端没有改自己元数据的权限，开着缓存就藏不住标记。
func (s *Service) setReplay(w http.ResponseWriter, r *http.Request, room, identity string) {
	var req struct {
		On bool `json:"on"`
	}
	if !httpx.Decode(w, r, &req) {
		return
	}
	v := ""
	if req.On {
		v = "1"
	}
	if err := s.Rooms.SetAttributes(r.Context(), room, identity, map[string]string{"replay": v}); err != nil {
		slog.Warn("set replay attribute", "room", room, "err", err)
		httpx.Error(w, http.StatusConflict, "not_in_room", "还没进入房间，稍后再试")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) handleMemberReplay(w http.ResponseWriter, r *http.Request) {
	u := auth.CurrentUser(r.Context())
	room := r.PathValue("room")
	if access, _ := s.roomAccess(r.Context(), u, room); !access {
		errNotFound.Write(w)
		return
	}
	s.setReplay(w, r, room, "u:"+u.ID)
}

func (s *Service) handleGuestReplay(w http.ResponseWriter, r *http.Request) {
	g, room, _, ok := s.Current(r)
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "no_guest", "访客身份已失效，重新输入房间信息")
		return
	}
	s.setReplay(w, r, room, "guest:"+g.ID)
}

// ---- 访客 ----

type guestDTO struct {
	ID       string `json:"id"`
	Nickname string `json:"nickname"`
	Code     string `json:"code"`
	Title    string `json:"title"`
	Perms    Perms  `json:"perms"`
}

func perms(jc db.JoinCode) Perms {
	p := defaultPerms
	_ = json.Unmarshal([]byte(jc.GuestPerms), &p)
	return p
}

func (s *Service) handleJoin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code     string `json:"code"`
		Password string `json:"password"`
		Nickname string `json:"nickname"`
	}
	if !httpx.Decode(w, r, &req) {
		return
	}
	ctx := r.Context()
	ip := s.Auth.IP.Get(r)
	code := auth.NormalizeCode(req.Code)
	if ok, wait := s.fails.Check(ip); !ok {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "输错太多次了，"+humanWait(wait)+"后再试")
		return
	}
	okIP, _ := s.byIP.Allow(ip)
	okCode, _ := s.byCode.Allow(code)
	if !okIP || !okCode {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "尝试太频繁了，过一分钟再试")
		return
	}
	nick := strings.TrimSpace(req.Nickname)
	if n := utf8.RuneCountInString(nick); n < 1 || n > 24 {
		httpx.Error(w, http.StatusBadRequest, "bad_nickname", "昵称需要 1–24 个字")
		return
	}
	jc, err := s.active(ctx, code)
	if err != nil {
		s.fails.Fail(ip)
		errNotFound.Write(w)
		return
	}
	if jc.PwHash.Valid {
		if ok, _ := auth.VerifyPassword(req.Password, jc.PwHash.String); !ok {
			s.fails.Fail(ip)
			httpx.Error(w, http.StatusForbidden, "bad_password", "房间密码不对，再试一次")
			return
		}
	}
	s.fails.Reset(ip)
	if jc.MaxGuests > 0 {
		n := 0
		for _, m := range s.Presence.Snapshot(jc.RoomName) {
			if m.Kind == "guest" {
				n++
			}
		}
		if int64(n) >= jc.MaxGuests {
			httpx.Error(w, http.StatusConflict, "room_full", "房间的访客名额满了")
			return
		}
	}

	now := s.now()
	exp := min(now.Add(guestTTL).UnixMilli(), jc.ExpiresAt)
	tok := bootstrap.RandomToken(32)
	g := db.CreateGuestParams{
		ID: ulid.Make().String(), JoinCode: jc.Code, Nickname: nick, TokenHash: auth.HashToken(tok),
		Ip: ip, CreatedAt: now.UnixMilli(), ExpiresAt: exp,
	}
	if err := s.St.Q.CreateGuest(ctx, g); err != nil {
		internal(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: CookieGuest, Value: tok, Path: "/api/guest", MaxAge: int((exp - now.UnixMilli()) / 1000),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
	httpx.JSON(w, http.StatusOK, guestDTO{ID: g.ID, Nickname: nick, Code: jc.Code, Title: jc.Title, Perms: perms(jc)})
}

func humanWait(d time.Duration) string {
	if d < time.Minute {
		return strconv.Itoa(int(d.Seconds())+1) + " 秒"
	}
	return strconv.Itoa(int(d.Minutes())+1) + " 分钟"
}

// current 从 lumo_g Cookie 解析访客；被踢、过期或口令失效时返回 false。
func (s *Service) current(r *http.Request) (db.Guest, db.JoinCode, bool) {
	c, err := r.Cookie(CookieGuest)
	if err != nil || c.Value == "" {
		return db.Guest{}, db.JoinCode{}, false
	}
	ctx := r.Context()
	g, err := s.St.Q.GetGuestByTokenHash(ctx, auth.HashToken(c.Value))
	if err != nil || g.KickedAt.Valid || g.ExpiresAt <= s.now().UnixMilli() {
		return db.Guest{}, db.JoinCode{}, false
	}
	jc, err := s.active(ctx, g.JoinCode)
	if err != nil {
		return db.Guest{}, db.JoinCode{}, false
	}
	return g, jc, true
}

func clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: CookieGuest, Value: "", Path: "/api/guest", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
}

func noGuest(w http.ResponseWriter) {
	clearCookie(w)
	httpx.Error(w, http.StatusUnauthorized, "no_guest", "访客身份已失效，重新输入房间信息")
}

func (s *Service) handleSession(w http.ResponseWriter, r *http.Request) {
	g, jc, ok := s.current(r)
	if !ok {
		noGuest(w)
		return
	}
	httpx.JSON(w, http.StatusOK, guestDTO{ID: g.ID, Nickname: g.Nickname, Code: jc.Code, Title: jc.Title, Perms: perms(jc)})
}

func (s *Service) handleGuestToken(w http.ResponseWriter, r *http.Request) {
	g, jc, ok := s.current(r)
	if !ok {
		noGuest(w)
		return
	}
	p := perms(jc)
	grant := &lk.VideoGrant{RoomJoin: true, Room: jc.RoomName, CanSubscribe: lk.Bool(true),
		CanPublish: lk.Bool(p.Speak), CanPublishData: lk.Bool(p.Speak || p.Chat)}
	if p.Speak {
		grant.CanPublishSources = []string{"microphone"}
		if p.Screen {
			grant.CanPublishSources = append(grant.CanPublishSources, "screen_share", "screen_share_audio")
		}
	}
	meta, _ := json.Marshal(map[string]any{"kind": "guest", "role": "guest", "avatar": "", "replay": false})
	tok, err := s.Keys.Sign(lk.Claims{Subject: "guest:" + g.ID, Name: g.Nickname, Metadata: string(meta), Video: grant}, 10*time.Minute, s.now())
	if err != nil {
		internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{
		"token": tok, "room": jc.RoomName, "identity": "guest:" + g.ID, "voice_quality": s.voiceQuality(r.Context(), jc),
	})
}

func (s *Service) handleLeave(w http.ResponseWriter, r *http.Request) {
	if g, _, ok := s.current(r); ok {
		_ = s.St.Q.DeleteGuest(r.Context(), g.ID)
	}
	clearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// handleUpgrade 访客原地注册为成员：不用重新进房，只把房间里的访客标记去掉。
func (s *Service) handleUpgrade(w http.ResponseWriter, r *http.Request) {
	var req auth.Account
	if !httpx.Decode(w, r, &req) {
		return
	}
	g, jc, ok := s.current(r)
	if !ok {
		noGuest(w)
		return
	}
	if !s.Auth.AllowRegister(r) {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "注册太频繁了，过一会儿再试")
		return
	}
	if strings.TrimSpace(req.DisplayName) == "" {
		req.DisplayName = g.Nickname
	}
	ctx := r.Context()
	uid, prob, err := s.Auth.CreateAccount(ctx, req)
	if err != nil {
		internal(w, err)
		return
	}
	if prob != nil {
		prob.Write(w)
		return
	}
	if err := s.Auth.StartSession(w, r, uid); err != nil {
		internal(w, err)
		return
	}
	_ = s.St.Q.DeleteGuest(ctx, g.ID)
	clearCookie(w)
	if s.online(jc.RoomName, "guest:"+g.ID) {
		meta, _ := json.Marshal(map[string]any{"kind": "user", "role": "member", "avatar": "", "replay": false})
		if err := s.Rooms.UpdateParticipant(ctx, jc.RoomName, "guest:"+g.ID, strings.TrimSpace(req.DisplayName), string(meta)); err != nil {
			slog.Warn("upgrade participant", "err", err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- 后台清理 ----

// Janitor 每分钟检查临时房间：到期或空闲超时即销毁；每小时清理过期的访客、会话和口令（docs/04 §5）。
func (s *Service) Janitor(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	var lastSweep time.Time
	for {
		s.tick(ctx)
		if now := s.now(); now.Sub(lastSweep) >= time.Hour {
			s.sweep(ctx)
			lastSweep = now
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Service) idleLimit(ctx context.Context) time.Duration {
	if v, err := s.St.Q.GetSetting(ctx, "temp_room_idle_minutes"); err == nil {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return time.Duration(n) * time.Minute
		}
	}
	return 30 * time.Minute
}

func (s *Service) tick(ctx context.Context) {
	rows, err := s.St.Q.ListActiveTempRooms(ctx)
	if err != nil {
		slog.Warn("janitor", "err", err)
		return
	}
	now := s.now()
	idle := s.idleLimit(ctx)
	for _, t := range rows {
		occupied := len(s.Presence.Snapshot(t.RoomName)) > 0
		switch {
		case t.ExpiresAt <= now.UnixMilli(), !occupied && now.Sub(time.UnixMilli(t.LastActiveAt)) >= idle:
			if jc, err := s.St.Q.GetJoinCode(ctx, t.Code); err == nil {
				if err := s.destroy(ctx, jc); err != nil {
					slog.Warn("janitor destroy", "err", err)
				}
			}
		case occupied:
			_ = s.St.Q.TouchJoinCode(ctx, db.TouchJoinCodeParams{LastActiveAt: now.UnixMilli(), Code: t.Code})
		}
	}
}

func (s *Service) sweep(ctx context.Context) {
	now := s.now().UnixMilli()
	g, _ := s.St.Q.DeleteExpiredGuests(ctx, now)
	ss, _ := s.St.Q.DeleteExpiredSessions(ctx, now)
	jc, _ := s.St.Q.DeleteDeadJoinCodes(ctx, now)
	if g+ss+jc > 0 {
		slog.Info("cleanup", "guests", g, "sessions", ss, "join_codes", jc)
	}
}

func internal(w http.ResponseWriter, err error) {
	slog.Error("internal error", "err", err)
	httpx.Error(w, http.StatusInternalServerError, "internal", "服务器出了点问题，稍后再试")
}
