// Package dj 是音乐机器人：每个房间一个 bot:dj 参与者，发布立体声 Opus 轨道并维护播放队列（docs/02 §8）。
// 播放状态写在参与者 attributes 里（lumo.dj），房间里所有人（含访客、晚进来的人）直接从 LiveKit 拿到。
// 音量和闪避由客户端各自处理，Bot 不重新编码。
package dj

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/livekit/protocol/auth"
	"github.com/livekit/protocol/livekit"
	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/livekit/server-sdk-go/v2/pkg/oggreader"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

const (
	KindLib = "lib"
	KindURL = "url"

	Identity  = "bot:dj"
	AttrState = "lumo.dj"

	maxQueue   = 50
	maxRooms   = 20
	emptyGrace = 60 * time.Second
)

// UserError 是可以直接展示给用户的错误。
type UserError struct {
	Status  int
	Code    string
	Message string
}

func (e *UserError) Error() string { return e.Message }

var (
	errAbsent   = &UserError{409, "bot_absent", "Bot 不在房间里"}
	errFull     = &UserError{409, "queue_full", "队列已经满了（最多 50 首）"}
	errBusy     = &UserError{503, "bot_busy", "同时开着的房间太多了，稍后再试"}
	errNotFound = &UserError{404, "not_found", "曲库里没有这首歌"}
	errBadIndex = &UserError{400, "bad_request", "这首歌已经不在队列里了"}
)

type Track struct {
	ID    string `json:"id"` // 队列条目 ID，同一首歌点两次也不同
	Kind  string `json:"kind"`
	Ref   string `json:"-"`
	Title string `json:"title"`
	By    string `json:"by"`
	DurMs int64  `json:"dur_ms"` // 0 = 未知（直链）
}

type Now struct {
	Track
	PosMs int64 `json:"pos_ms"` // 发布状态那一刻的位置；客户端按收到的时刻自己往后推
}

type State struct {
	Present bool    `json:"present"`
	Now     *Now    `json:"now"`
	Queue   []Track `json:"queue"`
	Paused  bool    `json:"paused"`
	Volume  float64 `json:"volume"`
}

type Command struct {
	Action string   `json:"action"` // join|leave|play|pause|skip|seek|volume|reorder|remove
	Kind   string   `json:"kind,omitempty"`
	Ref    string   `json:"ref,omitempty"`
	By     string   `json:"by,omitempty"`
	ID     string   `json:"id,omitempty"` // reorder/remove 的队列条目
	To     int      `json:"to,omitempty"`
	Ms     int64    `json:"ms,omitempty"`
	Volume *float64 `json:"volume,omitempty"`
}

type Manager struct {
	LiveKitURL string
	Keys       Keys
	FFmpeg     string
	FFprobe    string
	Library    *Library

	mu      sync.Mutex
	players map[string]*Player
}

type Player struct {
	m    *Manager
	name string

	mu     sync.Mutex
	room   *lksdk.Room
	track  *lksdk.LocalTrack
	queue  []Track
	now    *Track
	posMs  int64
	at     time.Time // posMs 对应的时刻
	paused bool
	resume chan struct{} // 暂停时非 nil，恢复时关闭
	volume float64
	cancel context.CancelFunc
	gen    int // 每次换流加一，旧的播放协程据此退出
	empty  time.Time
	closed bool
}

var opusTags = []byte("OpusTags")

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (m *Manager) get(name string) *Player {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.players[name]
}

func (m *Manager) drop(p *Player) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.players[p.name] == p {
		delete(m.players, p.name)
	}
}

// ensure 返回房间里的 Bot，不在就加入。
func (m *Manager) ensure(name string) (*Player, error) {
	m.mu.Lock()
	if m.players == nil {
		m.players = map[string]*Player{}
	}
	p := m.players[name]
	if p == nil {
		if len(m.players) >= maxRooms {
			m.mu.Unlock()
			return nil, errBusy
		}
		p = &Player{m: m, name: name, volume: 0.6}
		m.players[name] = p
	}
	m.mu.Unlock()

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil, &UserError{409, "bot_leaving", "Bot 正在离开，稍后再试"}
	}
	if p.room == nil {
		if err := p.connectLocked(); err != nil {
			p.closed = true
			m.drop(p)
			return nil, err
		}
		p.publishLocked()
	}
	return p, nil
}

func (p *Player) connectLocked() error {
	cb := lksdk.NewRoomCallback()
	cb.OnDisconnected = func() { go p.close() }
	// 自己签令牌：要更新自己的 attributes（canUpdateOwnMetadata），不需要订阅别人的声音
	yes, no := true, false
	at := auth.NewAccessToken(p.m.Keys.Key, p.m.Keys.Secret)
	at.SetIdentity(Identity).SetName("Lumo DJ").SetMetadata(`{"kind":"bot"}`).SetValidFor(time.Hour).
		SetVideoGrant(&auth.VideoGrant{
			RoomJoin: true, Room: p.name,
			CanPublish: &yes, CanPublishData: &yes, CanSubscribe: &no, CanUpdateOwnMetadata: &yes,
			CanPublishSources: []string{"microphone"},
		})
	tok, err := at.ToJWT()
	if err != nil {
		return err
	}
	room, err := lksdk.ConnectToRoomWithToken(p.m.LiveKitURL, tok, cb, lksdk.WithAutoSubscribe(false))
	if err != nil {
		return err
	}
	track, err := lksdk.NewLocalSampleTrack(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2})
	if err == nil {
		_, err = room.LocalParticipant.PublishTrack(track, &lksdk.TrackPublicationOptions{
			Name: "music", Source: livekit.TrackSource_MICROPHONE, Stereo: true, DisableDTX: true,
		})
	}
	if err != nil {
		room.Disconnect()
		return err
	}
	p.room, p.track, p.empty = room, track, time.Time{}
	slog.Info("bot joined", "room", p.name)
	return nil
}

// close 离开房间并停止播放；可重复调用。
func (p *Player) close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	if p.cancel != nil {
		p.cancel()
	}
	if p.resume != nil {
		close(p.resume)
		p.resume = nil
	}
	room := p.room
	p.mu.Unlock()
	if room != nil {
		room.Disconnect()
	}
	p.m.drop(p)
	slog.Info("bot left", "room", p.name)
}

func (p *Player) posLocked() int64 {
	if p.now == nil {
		return 0
	}
	if p.paused {
		return p.posMs
	}
	return p.posMs + time.Since(p.at).Milliseconds()
}

func (p *Player) stateLocked() State {
	s := State{Present: p.room != nil && !p.closed, Queue: append([]Track{}, p.queue...), Paused: p.paused, Volume: p.volume}
	if p.now != nil {
		s.Now = &Now{Track: *p.now, PosMs: p.posLocked()}
	}
	return s
}

func (p *Player) publishLocked() {
	if p.room == nil || p.closed {
		return
	}
	b, _ := json.Marshal(p.stateLocked())
	p.room.LocalParticipant.SetAttributes(map[string]string{AttrState: string(b)})
}

func (p *Player) setPausedLocked(v bool) {
	if v == p.paused {
		return
	}
	if v {
		p.posMs, p.at, p.paused = p.posLocked(), time.Now(), true
		p.resume = make(chan struct{})
		return
	}
	p.paused, p.at = false, time.Now()
	close(p.resume)
	p.resume = nil
}

// startLocked 停掉当前的流，从 startMs 开始播 t（nil 表示停下）。
func (p *Player) startLocked(t *Track, startMs int64) {
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.gen++
	p.setPausedLocked(false)
	p.now, p.posMs, p.at = t, startMs, time.Now()
	if t == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	go p.run(ctx, p.gen, *t, startMs)
}

func (p *Player) nextLocked() {
	if len(p.queue) == 0 {
		p.startLocked(nil, 0)
		return
	}
	t := p.queue[0]
	p.queue = p.queue[1:]
	p.startLocked(&t, 0)
}

func (p *Player) run(ctx context.Context, gen int, t Track, startMs int64) {
	err := p.stream(ctx, t, startMs)
	if ctx.Err() != nil {
		return // 被跳过、跳转或离开
	}
	if err != nil {
		slog.Warn("bot track failed", "room", p.name, "kind", t.Kind, "err", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.gen == gen && !p.closed {
		p.nextLocked()
		p.publishLocked()
	}
}

func (p *Player) pauseCh() chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.resume
}

// stream 把一首歌按实时速度写进轨道。
func (p *Player) stream(ctx context.Context, t Track, startMs int64) error {
	file := ""
	if t.Kind == KindLib {
		f, ok := p.m.Library.Resolve(t.Ref)
		if !ok {
			return errors.New("file gone")
		}
		file = f
	}
	s, err := Open(ctx, p.m.FFmpeg, t, file, startMs)
	if err != nil {
		return err
	}
	defer s.Close()
	ogg, _, err := oggreader.NewOggReader(s)
	if err != nil {
		return err
	}
	timer := time.NewTimer(0)
	defer timer.Stop()
	next := time.Now()
	for {
		if ch := p.pauseCh(); ch != nil {
			select {
			case <-ch:
				next = time.Now()
			case <-ctx.Done():
				return nil
			}
		}
		pkt, err := ogg.ReadPacket()
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil
		} else if err != nil {
			return err
		}
		d := opusDuration(pkt)
		if d <= 0 || bytes.HasPrefix(pkt, opusTags) { // 第二页是 OpusTags 元数据，不是音频
			continue
		}
		if err := p.track.WriteSample(media.Sample{Data: pkt, Duration: d}, nil); err != nil {
			return err
		}
		next = next.Add(d)
		wait := time.Until(next)
		if wait < -200*time.Millisecond {
			next = time.Now() // 机器卡顿后不追赶，避免一下子灌出一大串包
			continue
		}
		if wait > 0 {
			timer.Reset(wait)
			select {
			case <-timer.C:
			case <-ctx.Done():
				return nil
			}
		}
	}
}

// humans 返回房间里除 Bot 之外的人数。
func (p *Player) humans() int {
	p.mu.Lock()
	room := p.room
	p.mu.Unlock()
	if room == nil {
		return 0
	}
	n := 0
	for _, rp := range room.GetRemoteParticipants() {
		if !strings.HasPrefix(rp.Identity(), "bot:") {
			n++
		}
	}
	return n
}

// Janitor 定期检查：房间里没有真人 60 秒后 Bot 自动离开。
func (m *Manager) Janitor(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		m.mu.Lock()
		ps := make([]*Player, 0, len(m.players))
		for _, p := range m.players {
			ps = append(ps, p)
		}
		m.mu.Unlock()
		for _, p := range ps {
			n := p.humans()
			p.mu.Lock()
			if n > 0 || p.room == nil {
				p.empty = time.Time{}
			} else if p.empty.IsZero() {
				p.empty = time.Now()
			}
			idle := !p.empty.IsZero() && time.Since(p.empty) >= emptyGrace
			p.mu.Unlock()
			if idle {
				p.close()
			}
		}
	}
}

// Close 让 Bot 离开所有房间（进程退出时）。
func (m *Manager) Close() {
	m.mu.Lock()
	ps := make([]*Player, 0, len(m.players))
	for _, p := range m.players {
		ps = append(ps, p)
	}
	m.mu.Unlock()
	for _, p := range ps {
		p.close()
	}
}

// State 返回房间的播放状态；Bot 不在时 Present=false。
func (m *Manager) State(name string) State {
	if p := m.get(name); p != nil {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.stateLocked()
	}
	return State{Queue: []Track{}, Volume: 0.6}
}

// resolve 把点歌请求变成队列条目（读时长等慢操作放在锁外）。
func (m *Manager) resolve(ctx context.Context, c Command) (Track, error) {
	t := Track{ID: newID(), Kind: c.Kind, Ref: c.Ref, By: c.By}
	switch c.Kind {
	case KindLib:
		file, ok := m.Library.Resolve(c.Ref)
		if !ok {
			return t, errNotFound
		}
		t.Title, t.DurMs = titleOf(c.Ref), Probe(ctx, m.FFprobe, file)
	case KindURL:
		title, err := CheckURL(c.Ref)
		if err != nil {
			return t, &UserError{400, "bad_url", err.Error()}
		}
		t.Title, t.Ref = title, strings.TrimSpace(c.Ref)
	default:
		return t, &UserError{400, "bad_request", "不认识的音源"}
	}
	return t, nil
}

// Do 执行一条播放指令，返回新的状态。
func (m *Manager) Do(ctx context.Context, room string, c Command) (State, error) {
	switch c.Action {
	case "leave":
		if p := m.get(room); p != nil {
			p.close()
		}
		return m.State(room), nil
	case "join":
		if _, err := m.ensure(room); err != nil {
			return State{}, err
		}
		return m.State(room), nil
	case "play":
		if c.Ref != "" {
			t, err := m.resolve(ctx, c)
			if err != nil {
				return State{}, err
			}
			p, err := m.ensure(room)
			if err != nil {
				return State{}, err
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if len(p.queue) >= maxQueue {
				return State{}, errFull
			}
			p.queue = append(p.queue, t)
			if p.now == nil {
				p.nextLocked()
			}
			p.publishLocked()
			return p.stateLocked(), nil
		}
	}

	p := m.get(room)
	if p == nil {
		return State{}, errAbsent
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.room == nil || p.closed {
		return State{}, errAbsent
	}
	switch c.Action {
	case "play": // 不带 ref：继续播放
		p.setPausedLocked(false)
	case "pause":
		if p.now != nil {
			p.setPausedLocked(true)
		}
	case "skip":
		p.nextLocked()
	case "seek":
		if p.now == nil {
			return State{}, errBadIndex
		}
		ms := max(c.Ms, 0)
		if p.now.DurMs > 0 {
			ms = min(ms, p.now.DurMs)
		}
		p.startLocked(p.now, ms)
	case "volume":
		if c.Volume == nil || *c.Volume < 0 || *c.Volume > 1 {
			return State{}, &UserError{400, "bad_request", "音量在 0 到 1 之间"}
		}
		p.volume = *c.Volume
	case "reorder", "remove":
		i := -1
		for k, t := range p.queue {
			if t.ID == c.ID {
				i = k
			}
		}
		if i < 0 {
			return State{}, errBadIndex
		}
		t := p.queue[i]
		p.queue = append(p.queue[:i], p.queue[i+1:]...)
		if c.Action == "reorder" {
			to := min(max(c.To, 0), len(p.queue))
			p.queue = append(p.queue[:to], append([]Track{t}, p.queue[to:]...)...)
		}
	default:
		return State{}, &UserError{400, "bad_request", "不认识的指令"}
	}
	p.publishLocked()
	return p.stateLocked(), nil
}
