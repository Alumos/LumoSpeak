package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"lumospeak/server/internal/bootstrap"
	"lumospeak/server/internal/config"
	"lumospeak/server/internal/lk"
	"lumospeak/server/internal/store"
)

// fakeLiveKit 记录 lumo-server 对 RoomService 的调用。
type fakeLiveKit struct {
	mu    sync.Mutex
	calls []string
}

func (f *fakeLiveKit) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.calls = append(f.calls, path.Base(r.URL.Path)+" "+string(b))
	f.mu.Unlock()
	w.Write([]byte("{}"))
}

func (f *fakeLiveKit) called(method, contains string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if strings.HasPrefix(c, method+" ") && strings.Contains(c, contains) {
			return true
		}
	}
	return false
}

func TestM2Guests(t *testing.T) {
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

	// 成员开临时房间
	var room struct {
		Code, Title, Kind string
		NeedsPassword     bool `json:"needs_password"`
	}
	if code := owner.do("POST", "/api/rooms", map[string]any{"password": "abcd"}, &room); code != 200 || len(room.Code) != 6 || room.Kind != "temp" || !room.NeedsPassword {
		t.Fatalf("create room %d %+v", code, room)
	}
	if code := owner.do("POST", "/api/rooms", map[string]any{"password": "ab"}, nil); code != 400 {
		t.Fatalf("short room password: %d", code)
	}
	roomName := "tmp_" + room.Code
	pretty := strings.ToLower(room.Code[:3]) + "-" + room.Code[3:]

	g := newClient(t, ts)
	var info struct {
		Title         string
		NeedsPassword bool `json:"needs_password"`
		CanManage     bool `json:"can_manage"`
	}
	if code := g.do("GET", "/api/join/"+pretty, nil, &info); code != 200 || !info.NeedsPassword || info.CanManage || info.Title != "lumo 的房间" {
		t.Fatalf("info %d %+v", code, info)
	}
	if code := g.do("GET", "/api/join/ZZZZZZ", nil, nil); code != 404 {
		t.Fatalf("unknown code %d", code)
	}

	// 访客：密码错 → 对 → 会话 → 令牌
	if code := g.do("POST", "/api/guest/join", map[string]string{"code": pretty, "password": "nope", "nickname": "路人"}, nil); code != 403 {
		t.Fatalf("bad password %d", code)
	}
	var gs struct{ ID, Nickname, Code string }
	if code := g.do("POST", "/api/guest/join", map[string]string{"code": pretty, "password": "abcd", "nickname": " 路人 "}, &gs); code != 200 || gs.Nickname != "路人" || gs.Code != room.Code {
		t.Fatalf("join %d %+v", code, gs)
	}
	if code := g.do("GET", "/api/guest/session", nil, nil); code != 200 {
		t.Fatalf("guest session %d", code)
	}
	var rt struct{ Token, Room, Identity string }
	if code := g.do("POST", "/api/guest/rtc-token", nil, &rt); code != 200 || rt.Room != roomName || rt.Identity != "guest:"+gs.ID {
		t.Fatalf("guest token %d %+v", code, rt)
	}
	c, err := keys.Verify(rt.Token, time.Now())
	if err != nil || c.Video.Room != roomName || len(c.Video.CanPublishSources) != 1 || !strings.Contains(c.Metadata, `"guest"`) {
		t.Fatalf("guest claims %v %+v", err, c)
	}
	var anon map[string]any
	g.do("GET", "/api/session", nil, &anon)
	if anon["kind"] != "anon" {
		t.Fatalf("guest must not be a member: %v", anon)
	}
	if code := g.do("POST", "/api/rooms", map[string]any{}, nil); code != 401 {
		t.Fatalf("guest creating room %d", code)
	}

	// 访客进入房间（webhook），成员凭口令拿令牌
	webhook(t, ts, keys, `{"event":"participant_joined","room":{"name":"`+roomName+`"},"participant":{"identity":"guest:`+gs.ID+`","name":"路人","metadata":"{\"kind\":\"guest\"}"}}`)
	var mt struct{ Identity string }
	if code := owner.do("POST", "/api/join/"+room.Code+"/rtc-token", nil, &mt); code != 200 || !strings.HasPrefix(mt.Identity, "u:") {
		t.Fatalf("member token %d %+v", code, mt)
	}

	// 踢出访客：LiveKit 收到移除请求，旧 Cookie 失效
	if code := owner.do("POST", "/api/rooms/"+roomName+"/kick", map[string]string{"identity": "guest:" + gs.ID}, nil); code != 204 {
		t.Fatalf("kick %d", code)
	}
	if !fake.called("RemoveParticipant", gs.ID) {
		t.Fatalf("RemoveParticipant not called: %v", fake.calls)
	}
	if code := g.do("POST", "/api/guest/rtc-token", nil, nil); code != 401 {
		t.Fatalf("kicked guest token %d", code)
	}

	// 另一个访客原地注册
	var inv struct{ Code string }
	owner.do("POST", "/api/invites", map[string]int{"max_uses": 1}, &inv)
	g2 := newClient(t, ts)
	g2.do("POST", "/api/guest/join", map[string]string{"code": room.Code, "password": "abcd", "nickname": "Kiwi"}, nil)
	if code := g2.do("POST", "/api/guest/upgrade", map[string]string{"username": "kiwi", "password": "hunter2hunter2", "invite": inv.Code}, nil); code != 204 {
		t.Fatalf("upgrade %d", code)
	}
	var me struct {
		Kind string
		User struct {
			DisplayName string `json:"display_name"`
		}
	}
	g2.do("GET", "/api/session", nil, &me)
	if me.Kind != "user" || me.User.DisplayName != "Kiwi" {
		t.Fatalf("after upgrade %+v", me)
	}
	if code := g2.do("GET", "/api/guest/session", nil, nil); code != 401 {
		t.Fatalf("guest cookie should be gone: %d", code)
	}

	// 常驻频道的访客口令只有管理员能建
	var spaces []struct{ ID string }
	owner.do("GET", "/api/spaces", nil, &spaces)
	var chans []struct{ ID string }
	owner.do("GET", "/api/spaces/"+spaces[0].ID+"/channels", nil, &chans)
	chans = chans[1:] // 第一个是文字频道
	var cc struct{ Code, Kind, Title string }
	if code := owner.do("POST", "/api/channels/"+chans[0].ID+"/join-codes", map[string]any{"ttl_hours": 48}, &cc); code != 200 || cc.Kind != "channel" || cc.Title != "排位冲分" {
		t.Fatalf("channel code %d %+v", code, cc)
	}
	if code := g2.do("POST", "/api/channels/"+chans[0].ID+"/join-codes", map[string]any{}, nil); code != 403 {
		t.Fatalf("member channel code %d", code)
	}
	g3 := newClient(t, ts)
	var rt3 struct{ Room string }
	g3.do("POST", "/api/guest/join", map[string]string{"code": cc.Code, "nickname": "访客3"}, nil)
	if code := g3.do("POST", "/api/guest/rtc-token", nil, &rt3); code != 200 || rt3.Room != "ch_"+chans[0].ID {
		t.Fatalf("channel guest token %d %+v", code, rt3)
	}

	// 作废临时房间：查询变 404，房间被关闭
	if code := g2.do("DELETE", "/api/join-codes/"+room.Code, nil, nil); code != 404 {
		t.Fatalf("non-creator revoke %d", code)
	}
	if code := owner.do("DELETE", "/api/join-codes/"+room.Code, nil, nil); code != 204 {
		t.Fatalf("revoke %d", code)
	}
	if code := g.do("GET", "/api/join/"+room.Code, nil, nil); code != 404 {
		t.Fatalf("revoked info %d", code)
	}
	if !fake.called("DeleteRoom", roomName) {
		t.Fatalf("DeleteRoom not called: %v", fake.calls)
	}
}

func webhook(t *testing.T, ts *httptest.Server, keys lk.Keys, body string) {
	t.Helper()
	sum := sha256.Sum256([]byte(body))
	auth, _ := keys.Sign(lk.Claims{Sha256: base64.StdEncoding.EncodeToString(sum[:])}, 5*time.Minute, time.Now())
	req, _ := http.NewRequest("POST", ts.URL+"/api/hooks/livekit", bytes.NewReader([]byte(body)))
	req.Header.Set("Authorization", auth)
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("webhook %d", resp.StatusCode)
	}
}
