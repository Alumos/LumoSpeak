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
	"maps"
	mrand "math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/livekit/protocol/auth"
	"github.com/livekit/protocol/livekit"
	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/livekit/server-sdk-go/v2/pkg/oggreader"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"

	"lumospeak/bot/internal/ncm"
)

const (
	KindLib = "lib"
	KindURL = "url"
	KindNCM = "ncm" // 网易云：Ref 是歌曲 ID，播放地址轮到时再取（大约 20 分钟过期）

	Identity  = "bot:dj"
	AttrState = "lumo.dj"

	maxQueue   = 50
	maxHistory = 20
	maxRooms   = 20
	emptyGrace = 60 * time.Second
	defVolume  = 0.6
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
	ID     string `json:"id"` // 队列条目 ID，同一首歌点两次也不同
	Kind   string `json:"kind"`
	Ref    string `json:"-"`
	Title  string `json:"title"`
	Artist string `json:"artist,omitempty"`
	Cover  string `json:"cover,omitempty"`
	By     string `json:"by"`
	DurMs  int64  `json:"dur_ms"` // 0 = 未知（直链）
}

// Notice 是一条要提示房间里所有人的消息（比如某首歌播放失败），客户端按 ID 去重。
type Notice struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type Now struct {
	Track
	PosMs int64 `json:"pos_ms"` // 发布状态那一刻的位置；客户端按收到的时刻自己往后推（loading 时不推）
}

type State struct {
	Present bool    `json:"present"`
	Now     *Now    `json:"now"`
	Queue   []Track `json:"queue"`
	Paused  bool    `json:"paused"`
	Loading bool    `json:"loading,omitempty"` // 正在取歌，还没出声：进度停在 pos_ms
	Volume  float64 `json:"volume"`
	Mode    string  `json:"mode"` // off | all（列表循环）| one（单曲循环）
	CanPrev bool    `json:"can_prev"`
	Notice  *Notice `json:"notice,omitempty"`
}

// Reply 是指令的返回：新状态，外加一句给点歌人看的说明（比如歌单跳过了几首）。
type Reply struct {
	State
	Note string `json:"note,omitempty"`
}

type Command struct {
	Action string   `json:"action"` // join|leave|play|pause|skip|prev|seek|volume|mode|shuffle|clear|reorder|remove
	Kind   string   `json:"kind,omitempty"`
	Ref    string   `json:"ref,omitempty"`
	By     string   `json:"by,omitempty"`
	Next   bool     `json:"next,omitempty"` // play：插到下一首
	Mode   string   `json:"mode,omitempty"`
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
	NCM        *ncm.Client // nil：不启用网易云

	// 测试用：替代真正的推流（出声时调用 began）和状态发布
	testStream  func(ctx context.Context, t Track, began func()) error
	testPublish func(State)

	mu      sync.Mutex
	players map[string]*Player

	lyricMu sync.Mutex
	lyrics  map[string]*lyricEntry // 按网易云歌曲 ID
}

type Player struct {
	m    *Manager
	name string

	mu     sync.Mutex
	room   *lksdk.Room
	track  *lksdk.LocalTrack
	queue  []Track
	now    *Track
	hist   []Track // 播过的歌，最近的在最后
	mode   string
	notice *Notice
	posMs  int64
	at     time.Time // posMs 对应的时刻
	live   bool      // 当前这个流已经出声；取歌、转码期间为 false，进度不走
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
		p = &Player{m: m, name: name, volume: defVolume}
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
	cb.OnParticipantConnected = func(*lksdk.RemoteParticipant) { p.refresh() }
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
	if p.paused || !p.live {
		return p.posMs
	}
	return p.posMs + time.Since(p.at).Milliseconds()
}

func (p *Player) stateLocked() State {
	s := State{Present: p.room != nil && !p.closed, Queue: append([]Track{}, p.queue...), Paused: p.paused, Loading: p.now != nil && !p.live, Volume: p.volume,
		Mode: p.modeLocked(), CanPrev: len(p.hist) > 0 || p.now != nil, Notice: p.notice}
	if p.now != nil {
		s.Now = &Now{Track: *p.now, PosMs: p.posLocked()}
	}
	return s
}

func (p *Player) publishLocked() {
	if p.m.testPublish != nil {
		p.m.testPublish(p.stateLocked())
		return
	}
	if p.room == nil || p.closed {
		return
	}
	b, _ := json.Marshal(p.stateLocked())
	p.room.LocalParticipant.SetAttributes(map[string]string{AttrState: string(b)})
}

// refresh 有人进房时重新发布一次：attributes 里的 pos_ms 是上次发布时的位置，
// 晚进来的人按收到的时刻往后推会偏小。
func (p *Player) refresh() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.now != nil && !p.closed {
		p.publishLocked()
	}
}

// began 在第 gen 个流写出第一个音频包时调用：进度从这里开始走。已经换流的旧协程不算。
func (p *Player) began(gen int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.gen != gen || p.closed || p.live {
		return
	}
	p.live, p.at = true, time.Now()
	p.publishLocked()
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
	p.now, p.posMs, p.at, p.live = t, startMs, time.Now(), false
	if t == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	go p.run(ctx, p.gen, *t, startMs)
}

func (p *Player) modeLocked() string {
	if p.mode == "" {
		return "off"
	}
	return p.mode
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

// advanceLocked 结束当前这首：记进历史，按循环模式决定下一首。natural=true 表示自然播完。
func (p *Player) advanceLocked(natural, failed bool) {
	if cur := p.now; cur != nil {
		if natural && !failed && p.mode == "one" {
			p.startLocked(cur, 0)
			return
		}
		p.hist = append(p.hist, *cur)
		if len(p.hist) > maxHistory {
			p.hist = p.hist[len(p.hist)-maxHistory:]
		}
		if p.mode == "all" && !failed && len(p.queue) < maxQueue {
			again := *cur
			again.ID = newID()
			p.queue = append(p.queue, again)
		}
	}
	p.nextLocked()
}

// prevLocked：播了超过 3 秒就回到开头，否则回到上一首（当前这首放回队首）。
func (p *Player) prevLocked() {
	if len(p.hist) == 0 || (p.now != nil && p.posLocked() > 3000) {
		if p.now != nil {
			p.startLocked(p.now, 0)
		}
		return
	}
	h := p.hist[len(p.hist)-1]
	p.hist = p.hist[:len(p.hist)-1]
	if p.now != nil {
		p.queue = append([]Track{*p.now}, p.queue...)
		if len(p.queue) > maxQueue {
			p.queue = p.queue[:maxQueue]
		}
	}
	p.startLocked(&h, 0)
}

func failText(t Track, err error) string {
	msg := "播放失败"
	if e, ok := ncm.IsUserError(err); ok {
		msg = e.Message
	}
	return "《" + t.Title + "》" + msg + "，已跳过"
}

func (p *Player) run(ctx context.Context, gen int, t Track, startMs int64) {
	var err error
	began := func() { p.began(gen) }
	if p.m.testStream != nil {
		err = p.m.testStream(ctx, t, began)
	} else {
		err = p.stream(ctx, t, startMs, began)
	}
	if ctx.Err() != nil {
		return // 被跳过、跳转或离开
	}
	if err != nil {
		slog.Warn("bot track failed", "room", p.name, "kind", t.Kind, "err", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.gen == gen && !p.closed {
		if err != nil {
			p.notice = &Notice{ID: newID(), Text: failText(t, err)}
		}
		p.advanceLocked(true, err != nil)
		p.publishLocked()
	}
}

func (p *Player) pauseCh() chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.resume
}

// stream 把一首歌按实时速度写进轨道，写出第一个音频包时调用 began。
func (p *Player) stream(ctx context.Context, t Track, startMs int64, began func()) error {
	var in Input
	switch t.Kind {
	case KindLib:
		f, ok := p.m.Library.Resolve(t.Ref)
		if !ok {
			return errors.New("file gone")
		}
		in.File = f
	case KindURL:
		in.URL = t.Ref
	case KindNCM:
		if p.m.NCM == nil {
			return errNCMOff
		}
		rctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		u, err := p.m.NCM.URL(rctx, t.Ref)
		cancel()
		if err != nil {
			return err
		}
		in.URL = u
	}
	s, err := Open(ctx, p.m.FFmpeg, in, startMs)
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
	next, first := time.Now(), true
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
		if first {
			first = false
			next = time.Now() // 打开音源花掉的时间不算落后
			began()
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
		for _, p := range m.all() {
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
	for _, p := range m.all() {
		p.close()
	}
}

// all 在锁内复制一份 player 列表，遍历时可以逐个加锁或关闭。
func (m *Manager) all() []*Player {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Collect(maps.Values(m.players))
}

// State 返回房间的播放状态；Bot 不在时 Present=false。
func (m *Manager) State(name string) State {
	if p := m.get(name); p != nil {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.stateLocked()
	}
	return (&Player{volume: defVolume}).stateLocked()
}

// resolve 把点歌请求变成队列条目（读时长、查网易云等慢操作放在锁外）。room 是队列还能放几首。
func (m *Manager) resolve(ctx context.Context, c Command, room int) ([]Track, string, error) {
	t := Track{ID: newID(), Kind: c.Kind, Ref: c.Ref, By: c.By}
	switch c.Kind {
	case KindLib:
		file, ok := m.Library.Resolve(c.Ref)
		if !ok {
			return nil, "", errNotFound
		}
		t.Title, t.DurMs = titleOf(c.Ref), Probe(ctx, m.FFprobe, file)
	case KindURL:
		if ncm.IsLink(c.Ref) { // 网易云链接按网易云点歌
			return m.resolveNCM(ctx, c, room)
		}
		title, err := CheckURL(c.Ref)
		if err != nil {
			return nil, "", &UserError{400, "bad_url", err.Error()}
		}
		t.Title, t.Ref = title, strings.TrimSpace(c.Ref)
	case KindNCM:
		return m.resolveNCM(ctx, c, room)
	default:
		return nil, "", &UserError{400, "bad_request", "不认识的音源"}
	}
	return []Track{t}, "", nil
}

// Do 执行一条播放指令，返回新的状态。
func (m *Manager) Do(ctx context.Context, room string, c Command) (Reply, error) {
	switch c.Action {
	case "leave":
		if p := m.get(room); p != nil {
			p.close()
		}
		return Reply{State: m.State(room)}, nil
	case "join":
		if _, err := m.ensure(room); err != nil {
			return Reply{}, err
		}
		return Reply{State: m.State(room)}, nil
	case "play":
		if c.Ref != "" {
			free := maxQueue
			if p := m.get(room); p != nil {
				p.mu.Lock()
				free = maxQueue - len(p.queue)
				p.mu.Unlock()
			}
			if free <= 0 {
				return Reply{}, errFull
			}
			ts, note, err := m.resolve(ctx, c, free)
			if err != nil {
				return Reply{}, err
			}
			p, err := m.ensure(room)
			if err != nil {
				return Reply{}, err
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if n := maxQueue - len(p.queue); len(ts) > n { // 解析期间别人也点了歌
				if n <= 0 {
					return Reply{}, errFull
				}
				ts = ts[:n]
			}
			if c.Next {
				p.queue = append(append([]Track{}, ts...), p.queue...)
			} else {
				p.queue = append(p.queue, ts...)
			}
			if p.now == nil {
				p.nextLocked()
			}
			p.publishLocked()
			return Reply{State: p.stateLocked(), Note: note}, nil
		}
	}

	p := m.get(room)
	if p == nil {
		return Reply{}, errAbsent
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.room == nil || p.closed {
		return Reply{}, errAbsent
	}
	switch c.Action {
	case "play": // 不带 ref：继续播放
		p.setPausedLocked(false)
	case "pause":
		if p.now != nil {
			p.setPausedLocked(true)
		}
	case "skip":
		p.advanceLocked(false, false)
	case "prev":
		p.prevLocked()
	case "seek":
		if p.now == nil {
			return Reply{}, errBadIndex
		}
		ms := max(c.Ms, 0)
		if p.now.DurMs > 0 {
			ms = min(ms, p.now.DurMs)
		}
		p.startLocked(p.now, ms)
	case "volume":
		if c.Volume == nil || *c.Volume < 0 || *c.Volume > 1 {
			return Reply{}, &UserError{400, "bad_request", "音量在 0 到 1 之间"}
		}
		p.volume = *c.Volume
	case "mode":
		if c.Mode != "off" && c.Mode != "all" && c.Mode != "one" {
			return Reply{}, &UserError{400, "bad_request", "不认识的循环模式"}
		}
		p.mode = c.Mode
	case "shuffle":
		mrand.Shuffle(len(p.queue), func(i, j int) { p.queue[i], p.queue[j] = p.queue[j], p.queue[i] })
	case "clear":
		p.queue = nil
	case "reorder", "remove":
		i := -1
		for k, t := range p.queue {
			if t.ID == c.ID {
				i = k
			}
		}
		if i < 0 {
			return Reply{}, errBadIndex
		}
		t := p.queue[i]
		p.queue = append(p.queue[:i], p.queue[i+1:]...)
		if c.Action == "reorder" {
			to := min(max(c.To, 0), len(p.queue))
			p.queue = append(p.queue[:to], append([]Track{t}, p.queue[to:]...)...)
		}
	default:
		return Reply{}, &UserError{400, "bad_request", "不认识的指令"}
	}
	p.publishLocked()
	return Reply{State: p.stateLocked()}, nil
}
