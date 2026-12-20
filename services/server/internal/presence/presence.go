// Package presence 维护"谁在哪个语音房间"（来自 LiveKit webhook）并通过 /ws 推送给已订阅的客户端。
package presence

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"lumospeak/server/internal/lk"
)

// Member 是频道树中显示的在线成员。
type Member struct {
	Identity string `json:"identity"`
	Name     string `json:"name"`
	Avatar   string `json:"avatar"`
	Kind     string `json:"kind"`            // user | guest | bot
	Since    int64  `json:"since,omitempty"` // 本服务第一次看到他在这个房间的时间（毫秒）
}

// RoomInfo 把 LiveKit 房间名映射到社区和频道；ok=false 表示不是我们管理的房间。
type RoomInfo struct {
	SpaceID   string
	ChannelID string
}

type Resolver func(ctx context.Context, room string) (RoomInfo, bool)

type Presence struct {
	Keys    lk.Keys
	Rooms   *lk.RoomService
	Resolve Resolver
	Hub     *Hub

	mu    sync.RWMutex
	rooms map[string]map[string]Member // room -> identity -> member
}

func New(keys lk.Keys, rs *lk.RoomService, resolve Resolver) *Presence {
	p := &Presence{Keys: keys, Rooms: rs, Resolve: resolve, rooms: map[string]map[string]Member{}}
	p.Hub = newHub(p)
	return p
}

// Snapshot 返回房间当前成员（按名字排序）。
func (p *Presence) Snapshot(room string) []Member {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]Member, 0, len(p.rooms[room]))
	for _, m := range p.rooms[room] {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// All 返回所有房间的成员快照。
func (p *Presence) All() map[string][]Member {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make(map[string][]Member, len(p.rooms))
	for room, ms := range p.rooms {
		for _, m := range ms {
			out[room] = append(out[room], m)
		}
	}
	return out
}

// Find 返回某个身份当前所在的房间。
func (p *Presence) Find(identity string) (room string, ok bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for r, ms := range p.rooms {
		if _, ok := ms[identity]; ok {
			return r, true
		}
	}
	return "", false
}

// Member 查房间里的某个参与者，不复制整个房间。
func (p *Presence) Member(room, identity string) (Member, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	m, ok := p.rooms[room][identity]
	return m, ok
}

// EchoPrefix 是回声测试房间的前缀，不计入在线状态。
const EchoPrefix = "echo_"

func (p *Presence) set(room string, members map[string]Member) {
	p.mu.Lock()
	now := time.Now().UnixMilli()
	for id, m := range members {
		m.Since = now
		if old, ok := p.rooms[room][id]; ok {
			m.Since = old.Since
		}
		members[id] = m
	}
	if len(members) == 0 {
		delete(p.rooms, room)
	} else {
		p.rooms[room] = members
	}
	p.mu.Unlock()
}

func (p *Presence) apply(ev *lk.WebhookEvent) (room string, changed bool) {
	if ev.Room == nil || ev.Room.Name == "" {
		return "", false
	}
	room = ev.Room.Name
	if strings.HasPrefix(room, EchoPrefix) {
		return room, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	switch ev.Event {
	case "participant_joined":
		if ev.Participant == nil {
			return room, false
		}
		if p.rooms[room] == nil {
			p.rooms[room] = map[string]Member{}
		}
		m := toMember(*ev.Participant)
		m.Since = time.Now().UnixMilli()
		if old, ok := p.rooms[room][m.Identity]; ok {
			m.Since = old.Since
		}
		p.rooms[room][m.Identity] = m
		return room, true
	case "participant_left", "participant_connection_aborted":
		if ev.Participant == nil {
			return room, false
		}
		delete(p.rooms[room], ev.Participant.Identity)
		if len(p.rooms[room]) == 0 {
			delete(p.rooms, room)
		}
		return room, true
	case "room_finished":
		delete(p.rooms, room)
		return room, true
	}
	return room, false
}

func toMember(lp lk.Participant) Member {
	m := Member{Identity: lp.Identity, Name: lp.Name, Kind: "user"}
	var meta struct {
		Kind   string `json:"kind"`
		Avatar string `json:"avatar"`
	}
	if json.Unmarshal([]byte(lp.Metadata), &meta) == nil {
		if meta.Kind != "" {
			m.Kind = meta.Kind
		}
		m.Avatar = meta.Avatar
	}
	if m.Name == "" {
		m.Name = lp.Identity
	}
	return m
}

// HandleWebhook 处理 LiveKit webhook。签名校验失败一律返回 404（docs/04 §3.5）。
func (p *Presence) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	ev, err := p.Keys.ReceiveWebhook(r, time.Now())
	if err != nil {
		slog.Warn("livekit webhook rejected", "err", err)
		http.NotFound(w, r)
		return
	}
	if room, changed := p.apply(ev); changed {
		p.broadcastRoom(r.Context(), room)
	}
	w.WriteHeader(http.StatusOK)
}

// Rebuild 在 lumo-server 启动后通过 RoomService 重建内存状态；LiveKit 还没就绪时按退避重试。
func (p *Presence) Rebuild(ctx context.Context) {
	if p.Rooms == nil {
		return
	}
	for delay := time.Second; ; delay = min(delay*2, 30*time.Second) {
		err := p.rebuildOnce(ctx)
		if err == nil {
			return
		}
		slog.Info("presence rebuild pending", "err", err, "retry_in", delay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (p *Presence) rebuildOnce(ctx context.Context) error {
	rooms, err := p.Rooms.ListRooms(ctx)
	if err != nil {
		return err
	}
	for _, r := range rooms {
		if strings.HasPrefix(r.Name, EchoPrefix) {
			continue
		}
		ps, err := p.Rooms.ListParticipants(ctx, r.Name)
		if err != nil {
			return err
		}
		m := map[string]Member{}
		for _, lp := range ps {
			m[lp.Identity] = toMember(lp)
		}
		p.set(r.Name, m)
		p.broadcastRoom(ctx, r.Name)
	}
	slog.Info("presence rebuilt", "rooms", len(rooms))
	return nil
}

// VoiceState 是 /ws 推送的 voice.state 负载。
type VoiceState struct {
	Room         string   `json:"room"`
	SpaceID      string   `json:"space_id"`
	ChannelID    string   `json:"channel_id"`
	Participants []Member `json:"participants"`
}

// Drop 删掉一个 LiveKit 已经没有的参与者（丢了 participant_left 的情况），并广播。
func (p *Presence) Drop(ctx context.Context, room, identity string) {
	p.mu.Lock()
	_, had := p.rooms[room][identity]
	delete(p.rooms[room], identity)
	if len(p.rooms[room]) == 0 {
		delete(p.rooms, room)
	}
	p.mu.Unlock()
	if had {
		p.broadcastRoom(ctx, room)
	}
}

func (p *Presence) broadcastRoom(ctx context.Context, room string) {
	info, ok := p.Resolve(ctx, room)
	if !ok {
		return
	}
	p.Hub.Broadcast(info.SpaceID, envelope{T: "voice.state", D: VoiceState{
		Room: room, SpaceID: info.SpaceID, ChannelID: info.ChannelID, Participants: p.Snapshot(room),
	}})
}
