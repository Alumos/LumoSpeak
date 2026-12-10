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
	"lumospeak/server/internal/lk"
	"lumospeak/server/internal/store"
)

func TestM7Voice(t *testing.T) {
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
	keys, _ := lk.LoadKeyFile(filepath.Join(dir, bootstrap.FileLiveKitKeys))

	owner := newClient(t, ts)
	owner.do("POST", "/api/setup", map[string]string{"token": tok, "username": "lumo", "password": "hunter2hunter2"}, nil)
	var inv struct{ Code string }
	owner.do("POST", "/api/invites", map[string]int{}, &inv)
	reg := func(user, name string) (*tc, string) {
		c := newClient(t, ts)
		c.do("POST", "/api/auth/register", map[string]string{"username": user, "display_name": name, "password": "hunter2hunter2", "invite": inv.Code}, nil)
		var s struct{ User struct{ ID string } }
		c.do("GET", "/api/session", nil, &s)
		return c, s.User.ID
	}
	kiwi, kiwiID := reg("kiwi", "Kiwi")
	pear, pearID := reg("pear", "Pear")

	var spaces []struct{ ID string }
	owner.do("GET", "/api/spaces", nil, &spaces)
	var chans []struct{ ID, Kind, Name string }
	owner.do("GET", "/api/spaces/"+spaces[0].ID+"/channels", nil, &chans)
	var voice []string
	for _, c := range chans {
		if c.Kind == "voice" {
			voice = append(voice, c.ID)
		}
	}
	roomA := "ch_" + voice[0]
	join := func(identity, name, kind string) {
		webhook(t, ts, keys, `{"event":"participant_joined","room":{"name":"`+roomA+`"},"participant":{"identity":"`+identity+`","name":"`+name+`","metadata":"{\"kind\":\"`+kind+`\"}"}}`)
	}
	join("u:"+kiwiID, "Kiwi", "user")
	join("u:"+pearID, "Pear", "user")
	code, _ := voiceCode(t, owner, "")
	g := newClient(t, ts)
	var gs struct{ ID string }
	g.do("POST", "/api/guest/join", map[string]string{"code": code, "nickname": "路人"}, &gs)
	join("guest:"+gs.ID, "路人", "guest")

	// 统计上报与在线列表
	if code := kiwi.do("POST", "/api/rtc/stats", map[string]any{"rtt": 42, "loss": 1.5, "transport": "UDP"}, nil); code != 204 {
		t.Fatalf("stats %d", code)
	}
	if code := kiwi.do("GET", "/api/admin/online", nil, nil); code != 403 {
		t.Fatalf("member online %d", code)
	}
	var online []struct {
		Identity, Kind string
		Since          int64
		ChannelName    string `json:"channel_name"`
		Stats          *struct {
			RTT       int
			Transport string
			IP        string
		}
	}
	owner.do("GET", "/api/admin/online", nil, &online)
	if len(online) != 3 {
		t.Fatalf("online %+v", online)
	}
	for _, o := range online {
		if o.Since == 0 || o.ChannelName == "" {
			t.Fatalf("online row %+v", o)
		}
		if o.Identity == "u:"+kiwiID && (o.Stats == nil || o.Stats.RTT != 42 || o.Stats.Transport != "UDP" || o.Stats.IP == "") {
			t.Fatalf("kiwi stats %+v", o.Stats)
		}
	}

	// 移动：Kiwi 的页面收到 move；访客不能移动；页面没连上的人 409
	conn, _, err := websocket.Dial(ctx, "wss"+strings.TrimPrefix(ts.URL, "https")+"/ws", &websocket.DialOptions{HTTPClient: kiwi.c})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	time.Sleep(100 * time.Millisecond) // 等连接登记到 Hub
	if code := owner.do("POST", "/api/admin/move", map[string]string{"identity": "u:" + kiwiID, "channel_id": voice[1]}, nil); code != 204 {
		t.Fatalf("move %d", code)
	}
	for {
		rctx, c := context.WithTimeout(ctx, 3*time.Second)
		_, b, err := conn.Read(rctx)
		c()
		if err != nil {
			t.Fatalf("waiting for move: %v", err)
		}
		var m struct {
			T string
			D struct {
				ChannelID string `json:"channel_id"`
			}
		}
		json.Unmarshal(b, &m)
		if m.T == "move" {
			if m.D.ChannelID != voice[1] {
				t.Fatalf("move to %s", m.D.ChannelID)
			}
			break
		}
	}
	if code := owner.do("POST", "/api/admin/move", map[string]string{"identity": "guest:" + gs.ID, "channel_id": voice[1]}, nil); code != 400 {
		t.Fatalf("move guest %d", code)
	}
	if code := owner.do("POST", "/api/admin/move", map[string]string{"identity": "u:" + pearID, "channel_id": voice[1]}, nil); code != 409 {
		t.Fatalf("move offline page %d", code)
	}

	// 回声测试：发 / 收两个令牌；回声房间不进在线列表
	var echo struct{ Send, Recv string }
	if code := pear.do("POST", "/api/rtc/echo-token", nil, &echo); code != 200 || echo.Send == "" || echo.Recv == "" {
		t.Fatalf("echo token %d", code)
	}
	webhook(t, ts, keys, `{"event":"participant_joined","room":{"name":"echo_`+pearID+`"},"participant":{"identity":"echo:send","name":"echo"}}`)
	owner.do("GET", "/api/admin/online", nil, &online)
	if len(online) != 3 {
		t.Fatalf("echo room counted: %d", len(online))
	}

	// 踢出访客：旧 Cookie 不能再拿令牌
	if code := owner.do("POST", "/api/admin/kick", map[string]string{"identity": "guest:" + gs.ID}, nil); code != 204 {
		t.Fatalf("kick %d", code)
	}
	if !fake.called("RemoveParticipant", `"identity":"guest:`+gs.ID+`"`) {
		t.Fatalf("not removed: %v", fake.calls)
	}
	if code := g.do("POST", "/api/guest/rtc-token", nil, nil); code != 401 {
		t.Fatalf("kicked guest token %d", code)
	}

	// 删除一个建过房间的管理员：房间转给执行删除的人
	owner.do("PATCH", "/api/admin/users/"+kiwiID, map[string]string{"site_role": "admin"}, nil)
	if code := kiwi.do("POST", "/api/spaces", map[string]string{"name": "Kiwi 的房间"}, nil); code != 201 {
		t.Fatalf("kiwi space %d", code)
	}
	if code := kiwi.do("DELETE", "/api/admin/users/"+kiwiID, nil, nil); code != 403 {
		t.Fatalf("delete self %d", code)
	}
	if code := owner.do("DELETE", "/api/admin/users/"+kiwiID, nil, nil); code != 204 {
		t.Fatalf("delete user %d", code)
	}
	var s struct{ Kind string }
	kiwi.do("GET", "/api/session", nil, &s)
	if s.Kind != "anon" {
		t.Fatalf("deleted user session %s", s.Kind)
	}
	owner.do("GET", "/api/spaces", nil, &spaces)
	if len(spaces) != 2 {
		t.Fatalf("spaces after delete %d", len(spaces))
	}

	var log []struct{ Action, Target string }
	owner.do("GET", "/api/admin/log", nil, &log)
	var acts []string
	for _, e := range log {
		acts = append(acts, e.Action)
	}
	if got := strings.Join(acts, ","); !strings.HasPrefix(got, "user.delete,space.create,user.update,voice.kick,voice.move") {
		t.Fatalf("log %s", got)
	}
}
