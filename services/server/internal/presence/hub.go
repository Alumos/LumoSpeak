package presence

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

type envelope struct {
	T string `json:"t"`
	D any    `json:"d"`
}

// Auth 由调用方提供：返回当前连接的用户 ID，以及他可以订阅的社区（及其语音房间）。
type Auth interface {
	UserID(r *http.Request) (string, bool)
	CanSubscribe(ctx context.Context, userID, spaceID string) bool
	VoiceRooms(ctx context.Context, spaceID string) []string
}

type Hub struct {
	p    *Presence
	Auth Auth

	mu      sync.Mutex
	clients map[*client]struct{}
}

type client struct {
	userID string
	send   chan []byte
	spaces map[string]bool
	cancel context.CancelFunc
}

func newHub(p *Presence) *Hub { return &Hub{p: p, clients: map[*client]struct{}{}} }

const sendQueue = 64

// Broadcast 发给订阅了该社区的所有客户端；发送队列满的慢客户端会被断开，不阻塞其他人。
func (h *Hub) Broadcast(spaceID string, msg envelope) {
	b, err := json.Marshal(msg)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		if !c.spaces[spaceID] {
			continue
		}
		select {
		case c.send <- b:
		default:
			c.cancel()
		}
	}
}

// ServeWS 处理 /ws。Origin 校验使用 coder/websocket 默认的同源规则。
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	uid, ok := h.Auth.UserID(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(8 << 10)
	ctx, cancel := context.WithCancel(context.Background())
	c := &client{userID: uid, send: make(chan []byte, sendQueue), spaces: map[string]bool{}, cancel: cancel}
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
		cancel()
		conn.CloseNow()
	}()

	go h.writeLoop(ctx, conn, c)
	h.enqueue(c, envelope{T: "hello", D: map[string]string{"user_id": uid}})

	for {
		rctx, rcancel := context.WithTimeout(ctx, 75*time.Second) // 客户端每 25 秒 ping 一次
		_, data, err := conn.Read(rctx)
		rcancel()
		if err != nil {
			return
		}
		var m struct {
			T string          `json:"t"`
			D json.RawMessage `json:"d"`
		}
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		switch m.T {
		case "sub":
			var d struct {
				SpaceID string `json:"space_id"`
			}
			if json.Unmarshal(m.D, &d) != nil || !h.Auth.CanSubscribe(ctx, uid, d.SpaceID) {
				continue
			}
			h.mu.Lock()
			c.spaces = map[string]bool{d.SpaceID: true}
			h.mu.Unlock()
			for _, room := range h.Auth.VoiceRooms(ctx, d.SpaceID) {
				info, _ := h.p.Resolve(ctx, room)
				h.enqueue(c, envelope{T: "voice.state", D: VoiceState{
					Room: room, SpaceID: d.SpaceID, ChannelID: info.ChannelID, Participants: h.p.Snapshot(room),
				}})
			}
		case "ping":
			h.enqueue(c, envelope{T: "pong", D: struct{}{}})
		}
	}
}

func (h *Hub) enqueue(c *client, msg envelope) {
	b, err := json.Marshal(msg)
	if err != nil {
		return
	}
	select {
	case c.send <- b:
	default:
		c.cancel()
	}
}

func (h *Hub) writeLoop(ctx context.Context, conn *websocket.Conn, c *client) {
	for {
		select {
		case <-ctx.Done():
			conn.CloseNow()
			return
		case b := <-c.send:
			wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := conn.Write(wctx, websocket.MessageText, b)
			cancel()
			if err != nil {
				slog.Debug("ws write", "err", err)
				c.cancel()
				return
			}
		}
	}
}

// SendAll 推送给所有在线连接（例如房间列表变了）。
func (h *Hub) SendAll(t string, d any) {
	h.each(func(*client) bool { return true }, envelope{T: t, D: d})
}

// SendUser 推送给某个用户的所有连接，返回他是否在线。
func (h *Hub) SendUser(userID, t string, d any) bool {
	return h.each(func(c *client) bool { return c.userID == userID }, envelope{T: t, D: d}) > 0
}

func (h *Hub) each(match func(*client) bool, msg envelope) int {
	b, err := json.Marshal(msg)
	if err != nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for c := range h.clients {
		if !match(c) {
			continue
		}
		n++
		select {
		case c.send <- b:
		default:
			c.cancel()
		}
	}
	return n
}

// Send 向订阅了某个社区的所有连接推送一条消息 {t, d}。
func (h *Hub) Send(spaceID, t string, d any) { h.Broadcast(spaceID, envelope{T: t, D: d}) }
