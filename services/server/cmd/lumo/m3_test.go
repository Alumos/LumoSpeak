package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"lumospeak/server/internal/bootstrap"
	"lumospeak/server/internal/config"
	"lumospeak/server/internal/store"
)

func TestM3Chat(t *testing.T) {
	dir := t.TempDir()
	if err := bootstrap.Run(dir, nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := store.Open(ctx, filepath.Join(dir, "lumo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	fake := &fakeLiveKit{}
	lks := httptest.NewServer(fake)
	defer lks.Close()
	tok, _ := bootstrap.EnsureSetupToken(dir)
	h, err := buildHandler(ctx, config.Config{DataDir: dir, LiveKitURL: lks.URL}, st)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewTLSServer(h)
	defer ts.Close()

	owner := newClient(t, ts)
	owner.do("POST", "/api/setup", map[string]string{"token": tok, "username": "lumo", "password": "hunter2hunter2"}, nil)
	var inv struct{ Code string }
	owner.do("POST", "/api/invites", map[string]int{}, &inv)
	kiwi := newClient(t, ts)
	kiwi.do("POST", "/api/auth/register", map[string]string{"username": "kiwi", "display_name": "Kiwi", "password": "hunter2hunter2", "invite": inv.Code}, nil)

	var spaces []struct{ ID string }
	owner.do("GET", "/api/spaces", nil, &spaces)
	var chans []struct{ ID, Kind, Name string }
	owner.do("GET", "/api/spaces/"+spaces[0].ID+"/channels", nil, &chans)
	text, voice := chans[0], chans[1]
	if text.Kind != "text" || text.Name != "闲聊" {
		t.Fatalf("text channel %+v", chans)
	}

	// kiwi 订阅社区，owner 在文字频道发言 → kiwi 经 /ws 收到
	conn, _, err := websocket.Dial(ctx, "wss"+strings.TrimPrefix(ts.URL, "https")+"/ws", &websocket.DialOptions{HTTPClient: kiwi.c})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	conn.Write(ctx, websocket.MessageText, []byte(`{"t":"sub","d":{"space_id":"`+spaces[0].ID+`"}}`))
	next := func(want string) map[string]any {
		for {
			rctx, c := context.WithTimeout(ctx, 3*time.Second)
			_, b, err := conn.Read(rctx)
			c()
			if err != nil {
				t.Fatalf("waiting for %s: %v", want, err)
			}
			var m map[string]any
			json.Unmarshal(b, &m)
			if m["t"] == want {
				d, _ := m["d"].(map[string]any)
				return d
			}
		}
	}

	type msg struct {
		ID, Body   string
		AuthorID   string `json:"author_id"`
		AuthorName string `json:"author_name"`
		Reactions  map[string][]string
	}
	var m1 msg
	if code := owner.do("POST", "/api/channels/"+text.ID+"/messages", map[string]string{"body": "  **今晚** 开黑？ @Kiwi "}, &m1); code != 200 || m1.Body != "**今晚** 开黑？ @Kiwi" || m1.AuthorName != "lumo" {
		t.Fatalf("send %d %+v", code, m1)
	}
	if d := next("msg.new"); d["id"] != m1.ID {
		t.Fatalf("ws msg.new %v", d)
	}
	if code := owner.do("POST", "/api/channels/"+voice.ID+"/messages", map[string]string{"body": "x"}, nil); code != 404 {
		t.Fatalf("posting to a voice channel as text: %d", code)
	}
	if code := owner.do("POST", "/api/channels/"+text.ID+"/messages", map[string]string{"body": strings.Repeat("长", 2001)}, nil); code != 400 {
		t.Fatalf("too long: %d", code)
	}

	// 表情反应与分页
	if code := kiwi.do("POST", "/api/messages/"+m1.ID+"/reactions", map[string]any{"emoji": "🔥", "on": true}, nil); code != 204 {
		t.Fatalf("react %d", code)
	}
	if d := next("reaction"); d["emoji"] != "🔥" || d["on"] != true {
		t.Fatalf("ws reaction %v", d)
	}
	if code := kiwi.do("POST", "/api/messages/"+m1.ID+"/reactions", map[string]any{"emoji": "💩", "on": true}, nil); code != 400 {
		t.Fatalf("unknown emoji %d", code)
	}
	var m2 msg
	kiwi.do("POST", "/api/channels/"+text.ID+"/messages", map[string]string{"body": "来"}, &m2)
	var page []msg
	kiwi.do("GET", "/api/channels/"+text.ID+"/messages", nil, &page)
	if len(page) != 2 || page[0].ID != m1.ID || len(page[0].Reactions["🔥"]) != 1 {
		t.Fatalf("history %+v", page)
	}
	kiwi.do("GET", "/api/channels/"+text.ID+"/messages?before="+m2.ID, nil, &page)
	if len(page) != 1 || page[0].ID != m1.ID {
		t.Fatalf("paged history %+v", page)
	}

	// 只能删自己的；站长能删别人的
	if code := kiwi.do("DELETE", "/api/messages/"+m1.ID, nil, nil); code != 403 {
		t.Fatalf("delete others %d", code)
	}
	if code := owner.do("DELETE", "/api/messages/"+m2.ID, nil, nil); code != 204 {
		t.Fatalf("admin delete %d", code)
	}
	if d := next("msg.del"); d["id"] != m2.ID {
		t.Fatalf("ws msg.del %v", d)
	}

	// 临时房间里访客聊天：走 LiveKit data；成员能读；房间关闭后消息删除
	var room struct{ Code string }
	owner.do("POST", "/api/rooms", map[string]any{}, &room)
	g := newClient(t, ts)
	g.do("POST", "/api/guest/join", map[string]string{"code": room.Code, "nickname": "路人"}, nil)
	var gm msg
	if code := g.do("POST", "/api/guest/messages", map[string]string{"body": "大家好"}, &gm); code != 200 || !strings.HasPrefix(gm.AuthorID, "guest:") {
		t.Fatalf("guest send %d %+v", code, gm)
	}
	if !fake.called("SendData", `"topic":"chat"`) {
		t.Fatalf("SendData not called: %v", fake.calls)
	}
	var roomMsgs []msg
	owner.do("GET", "/api/rooms/tmp_"+room.Code+"/messages", nil, &roomMsgs)
	if len(roomMsgs) != 1 || roomMsgs[0].AuthorName != "路人" {
		t.Fatalf("room history %+v", roomMsgs)
	}
	if code := g.do("GET", "/api/channels/"+text.ID+"/messages", nil, nil); code != 401 {
		t.Fatalf("guest reading text channel %d", code)
	}
	owner.do("DELETE", "/api/join-codes/"+room.Code, nil, nil)
	var n int
	st.DB.QueryRow(`SELECT count(*) FROM messages WHERE room_name = ?`, "tmp_"+room.Code).Scan(&n)
	if n != 0 {
		t.Fatalf("temp room messages left: %d", n)
	}
}
