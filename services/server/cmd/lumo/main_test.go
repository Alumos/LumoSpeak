package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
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

type tc struct {
	t    *testing.T
	base string
	c    *http.Client
	csrf string
}

func newClient(t *testing.T, ts *httptest.Server) *tc {
	jar, _ := cookiejar.New(nil)
	c := *ts.Client() // ts.Client() 每次返回同一个实例，复制一份以免共用 cookie jar
	c.Jar = jar
	x := &tc{t: t, base: ts.URL, c: &c}
	var s struct{ CSRF string }
	x.do("GET", "/api/session", nil, &s)
	x.csrf = s.CSRF
	return x
}

func (x *tc) do(method, path string, body any, out any) int {
	x.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, x.base+path, r)
	req.Header.Set("X-Lumo-CSRF", x.csrf)
	resp, err := x.c.Do(req)
	if err != nil {
		x.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

func TestM1Flow(t *testing.T) {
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
	tok, _ := bootstrap.EnsureSetupToken(dir)
	h, err := buildHandler(ctx, config.Config{DataDir: dir, LiveKitURL: "http://127.0.0.1:1"}, st)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewTLSServer(h)
	defer ts.Close()
	keys, _ := lk.LoadKeyFile(filepath.Join(dir, bootstrap.FileLiveKitKeys))

	owner := newClient(t, ts)
	if code := owner.do("POST", "/api/setup", map[string]string{"token": tok, "username": "lumo", "password": "hunter2hunter2"}, nil); code != 200 {
		t.Fatalf("setup %d", code)
	}
	var spaces []struct{ ID, Name, Role string }
	owner.do("GET", "/api/spaces", nil, &spaces)
	if len(spaces) != 1 || spaces[0].Role != "admin" {
		t.Fatalf("spaces %+v", spaces)
	}
	var chans []struct{ ID, Kind, Name, Room string }
	owner.do("GET", "/api/spaces/"+spaces[0].ID+"/channels", nil, &chans)
	if len(chans) != 3 || chans[0].Kind != "text" || chans[1].Kind != "voice" || chans[1].Room != "ch_"+chans[1].ID {
		t.Fatalf("channels %+v", chans)
	}
	chans = chans[1:] // 只看语音频道

	var inv struct{ Code string }
	if code := owner.do("POST", "/api/invites", map[string]int{"max_uses": 1}, &inv); code != 200 || len(inv.Code) != 8 {
		t.Fatalf("invite %d %+v", code, inv)
	}

	friend := newClient(t, ts)
	if code := friend.do("POST", "/api/auth/register", map[string]string{"username": "kiwi", "password": "hunter2hunter2"}, nil); code != 400 {
		t.Fatalf("register without invite: %d", code)
	}
	lower := strings.ToLower(inv.Code[:4]) + "-" + inv.Code[4:]
	if code := friend.do("POST", "/api/auth/register", map[string]string{"username": "kiwi", "display_name": "Kiwi", "password": "hunter2hunter2", "invite": lower}, nil); code != 204 {
		t.Fatalf("register: %d", code)
	}
	third := newClient(t, ts)
	if code := third.do("POST", "/api/auth/register", map[string]string{"username": "zed", "password": "hunter2hunter2", "invite": inv.Code}, nil); code != 400 {
		t.Fatalf("reused invite: %d", code)
	}
	if code := friend.do("POST", "/api/invites", map[string]int{}, nil); code != 403 {
		t.Fatalf("member creating invite: %d", code)
	}

	var rt struct{ Token, Room, Identity string }
	if code := friend.do("POST", "/api/channels/"+chans[0].ID+"/rtc-token", nil, &rt); code != 200 {
		t.Fatalf("rtc-token %d", code)
	}
	claims, err := keys.Verify(rt.Token, time.Now())
	if err != nil || claims.Video.Room != chans[0].Room || claims.Subject != rt.Identity || claims.Name != "Kiwi" {
		t.Fatalf("token claims %v %+v", err, claims)
	}
	if code := third.do("POST", "/api/channels/"+chans[0].ID+"/rtc-token", nil, nil); code != 401 {
		t.Fatalf("anon rtc-token %d", code)
	}

	// /ws 订阅后收到 webhook 触发的 voice.state
	wsURL := "wss" + strings.TrimPrefix(ts.URL, "https") + "/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPClient: friend.c})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	read := func() map[string]any {
		rctx, c := context.WithTimeout(ctx, 3*time.Second)
		defer c()
		_, b, err := conn.Read(rctx)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		json.Unmarshal(b, &m)
		return m
	}
	if m := read(); m["t"] != "hello" {
		t.Fatalf("first msg %v", m)
	}
	conn.Write(ctx, websocket.MessageText, []byte(`{"t":"sub","d":{"space_id":"`+spaces[0].ID+`"}}`))
	read() // 两个频道的初始快照
	read()

	body := []byte(`{"event":"participant_joined","room":{"name":"` + chans[0].Room + `"},"participant":{"identity":"` + rt.Identity + `","name":"Kiwi","metadata":"{\"kind\":\"user\"}"}}`)
	post := func(sign lk.Keys) int {
		sum := sha256.Sum256(body)
		auth, _ := sign.Sign(lk.Claims{Sha256: base64.StdEncoding.EncodeToString(sum[:])}, 5*time.Minute, time.Now())
		req, _ := http.NewRequest("POST", ts.URL+"/api/hooks/livekit", bytes.NewReader(body))
		req.Header.Set("Authorization", auth)
		resp, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := post(lk.Keys{Key: keys.Key, Secret: "forged-secret-forged-secret-forged!"}); code != 404 {
		t.Fatalf("forged webhook %d", code)
	}
	if code := post(keys); code != 200 {
		t.Fatalf("webhook %d", code)
	}
	m := read()
	d, _ := m["d"].(map[string]any)
	ps, _ := d["participants"].([]any)
	if m["t"] != "voice.state" || d["channel_id"] != chans[0].ID || len(ps) != 1 {
		t.Fatalf("voice.state %v", m)
	}
	var after []struct {
		ID           string
		Participants []struct{ Identity string }
	}
	owner.do("GET", "/api/spaces/"+spaces[0].ID+"/channels", nil, &after)
	if len(after[1].Participants) != 1 || after[1].Participants[0].Identity != rt.Identity {
		t.Fatalf("channel snapshot %+v", after)
	}
}
