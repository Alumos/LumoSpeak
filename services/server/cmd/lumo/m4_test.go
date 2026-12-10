package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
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

func testWAV(channels uint16, samples int) []byte {
	data := samples * 2 * int(channels)
	b := make([]byte, 44+data)
	copy(b[0:], "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+data))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], channels)
	binary.LittleEndian.PutUint32(b[24:], 24000)
	binary.LittleEndian.PutUint32(b[28:], 24000*2*uint32(channels))
	binary.LittleEndian.PutUint16(b[32:], 2*channels)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(data))
	return b
}

// upload 以 multipart 上传音效，返回状态码。
func (x *tc) upload(spaceID, name string, file []byte, out any) int {
	x.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("name", name)
	fw, _ := mw.CreateFormFile("file", "clip.wav")
	fw.Write(file)
	mw.Close()
	req, _ := http.NewRequest("POST", x.base+"/api/spaces/"+spaceID+"/sounds", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Lumo-CSRF", x.csrf)
	resp, err := x.c.Do(req)
	if err != nil {
		x.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

func TestM4Sounds(t *testing.T) {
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
	lks := httptest.NewServer(&fakeLiveKit{})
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
	sid := spaces[0].ID

	type snd struct {
		ID         string
		Name       string
		DurationMs int64 `json:"duration_ms"`
		Mine       bool
	}
	var s1 snd
	if code := kiwi.upload(sid, " 空枪 ", testWAV(1, 12000), &s1); code != 200 || s1.Name != "空枪" || s1.DurationMs != 500 || !s1.Mine {
		t.Fatalf("upload %d %+v", code, s1)
	}
	if code := kiwi.upload(sid, "立体声", testWAV(2, 1000), nil); code != 400 {
		t.Fatalf("stereo accepted: %d", code)
	}
	if code := kiwi.upload(sid, strings.Repeat("长", 21), testWAV(1, 1000), nil); code != 400 {
		t.Fatalf("long name accepted: %d", code)
	}
	anon := newClient(t, ts)
	if code := anon.upload(sid, "x", testWAV(1, 1000), nil); code != 401 {
		t.Fatalf("anonymous upload: %d", code)
	}

	var list []snd
	owner.do("GET", "/api/spaces/"+sid+"/sounds", nil, &list)
	if len(list) != 1 || list[0].ID != s1.ID || list[0].Mine {
		t.Fatalf("list %+v", list)
	}

	// 文件公开、长期缓存；非法 ID 404
	resp, err := anon.c.Get(ts.URL + "/api/sounds/" + s1.ID + ".wav")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") || resp.Header.Get("Content-Type") != "audio/wav" {
		t.Fatalf("file %d %v", resp.StatusCode, resp.Header)
	}
	if r2, _ := anon.c.Get(ts.URL + "/api/sounds/..%2Flumo.db"); r2.StatusCode != 404 {
		t.Fatalf("path traversal: %d", r2.StatusCode)
	}

	// 只能删自己的；管理员可以删别人的
	var s2 snd
	owner.upload(sid, "爆头", testWAV(1, 2400), &s2)
	if code := kiwi.do("DELETE", "/api/sounds/"+s2.ID, nil, nil); code != 403 {
		t.Fatalf("delete others: %d", code)
	}
	if code := owner.do("DELETE", "/api/sounds/"+s1.ID, nil, nil); code != 204 {
		t.Fatalf("admin delete: %d", code)
	}
	if r3, _ := anon.c.Get(ts.URL + "/api/sounds/" + s1.ID + ".wav"); r3.StatusCode != 404 {
		t.Fatalf("deleted file still served: %d", r3.StatusCode)
	}

	// 数量上限：调到 10，已有 1 个，owner 再传 9 个后满
	owner.do("PATCH", "/api/admin/settings", map[string]any{"settings": map[string]any{"sound_limit": 10}}, nil)
	for i := range 9 {
		if code := owner.upload(sid, "x", testWAV(1, 100), nil); code != 200 {
			t.Fatalf("upload %d: %d", i, code)
		}
	}
	if code := kiwi.upload(sid, "满了", testWAV(1, 100), nil); code != 409 {
		t.Fatalf("over limit: %d", code)
	}
	var storage struct {
		Usage struct{ Sounds struct{ Count, Bytes int64 } }
	}
	owner.do("GET", "/api/admin/storage", nil, &storage)
	if storage.Usage.Sounds.Count != 10 || storage.Usage.Sounds.Bytes == 0 {
		t.Fatalf("storage %+v", storage.Usage.Sounds)
	}
}

// fakeBot 记录 lumo-server 转发过来的请求，并校验令牌。
type fakeBot struct {
	keys lk.Keys
	mu   sync.Mutex
	last struct {
		Method, Path string
		Body         map[string]any
	}
}

func (b *fakeBot) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if c, err := b.keys.Verify(tok, time.Now()); err != nil || c.Subject != "lumo-server" {
		w.WriteHeader(401)
		return
	}
	b.mu.Lock()
	b.last.Method, b.last.Path, b.last.Body = r.Method, r.URL.RequestURI(), nil
	raw, _ := io.ReadAll(r.Body)
	json.Unmarshal(raw, &b.last.Body)
	b.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if strings.HasPrefix(r.URL.Path, "/library") {
		w.Write([]byte(`[{"id":"a/b.mp3","title":"b"}]`))
		return
	}
	w.Write([]byte(`{"present":true,"now":null,"queue":[],"paused":false,"volume":0.6}`))
}

func TestM4Bot(t *testing.T) {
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
	lks := httptest.NewServer(&fakeLiveKit{})
	defer lks.Close()
	keys, _ := lk.LoadKeyFile(filepath.Join(dir, bootstrap.FileLiveKitKeys))
	bot := &fakeBot{keys: keys}
	bs := httptest.NewServer(bot)
	defer bs.Close()
	tok, _ := bootstrap.EnsureSetupToken(dir)
	h, err := buildHandler(ctx, config.Config{DataDir: dir, LiveKitURL: lks.URL, BotURL: bs.URL}, st)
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
	var room struct{ Code string }
	owner.do("POST", "/api/rooms", map[string]any{"password": "abcd"}, &room)
	rn := "/api/rooms/tmp_" + room.Code + "/bot"

	// 成员点歌：点歌人以服务端身份为准
	if code := kiwi.do("POST", rn, map[string]any{"action": "play", "kind": "lib", "ref": " a/b.mp3 ", "by": "冒充"}, nil); code != 200 {
		t.Fatalf("member play %d", code)
	}
	if bot.last.Path != "/rooms/tmp_"+room.Code || bot.last.Body["by"] != "Kiwi" || bot.last.Body["ref"] != "a/b.mp3" {
		t.Fatalf("forwarded %+v", bot.last)
	}
	var st1 struct {
		Present, Control bool
	}
	if code := kiwi.do("GET", rn, nil, &st1); code != 200 || !st1.Present || !st1.Control {
		t.Fatalf("state %d %+v", code, st1)
	}
	var lib []struct{ ID string }
	if code := kiwi.do("GET", rn+"/library?q=%E6%99%B4", nil, &lib); code != 200 || len(lib) != 1 || bot.last.Path != "/library?q=%E6%99%B4" {
		t.Fatalf("library %d %+v %s", code, lib, bot.last.Path)
	}
	if code := kiwi.do("POST", rn, map[string]any{"action": "explode"}, nil); code != 400 {
		t.Fatalf("bad action %d", code)
	}

	// 仅管理员：普通成员不能控制，房主可以
	owner.do("PATCH", "/api/admin/settings", map[string]any{"settings": map[string]any{"bot_control": "admins"}}, nil)
	if code := kiwi.do("POST", rn, map[string]any{"action": "skip"}, nil); code != 403 {
		t.Fatalf("member under admins-only %d", code)
	}
	if code := owner.do("POST", rn, map[string]any{"action": "skip"}, nil); code != 200 {
		t.Fatalf("owner skip %d", code)
	}
	owner.do("PATCH", "/api/admin/settings", map[string]any{"settings": map[string]any{"bot_control": "members"}}, nil)
	// 备案号：未登录的 /api/session 也带出来，非法值拒绝
	if code := owner.do("PATCH", "/api/admin/settings", map[string]any{"settings": map[string]any{"icp": "京ICP备12345678号-1"}}, nil); code != 200 {
		t.Fatalf("save icp %d", code)
	}
	var pub struct{ ICP string }
	newClient(t, ts).do("GET", "/api/session", nil, &pub)
	if pub.ICP != "京ICP备12345678号-1" {
		t.Fatalf("public icp %q", pub.ICP)
	}
	if code := owner.do("PATCH", "/api/admin/settings", map[string]any{"settings": map[string]any{"icp": "a\nb"}}, nil); code != 400 {
		t.Fatalf("bad icp %d", code)
	}

	// 访客：默认没有点歌权限，但能看状态；不能碰别的房间
	g := newClient(t, ts)
	g.do("POST", "/api/guest/join", map[string]string{"code": room.Code, "password": "abcd", "nickname": "路人"}, nil)
	var gs struct{ Control bool }
	if code := g.do("GET", "/api/guest/bot", nil, &gs); code != 200 || gs.Control || bot.last.Path != "/rooms/tmp_"+room.Code {
		t.Fatalf("guest state %d %+v", code, gs)
	}
	if code := g.do("POST", "/api/guest/bot", map[string]any{"action": "skip"}, nil); code != 403 {
		t.Fatalf("guest without music %d", code)
	}
	if code := g.do("GET", rn, nil, nil); code != 401 { // 访客不能走成员路径指定房间
		t.Fatalf("guest on member path %d", code)
	}
	if code := newClient(t, ts).do("GET", "/api/guest/bot", nil, nil); code != 401 {
		t.Fatalf("anonymous %d", code)
	}

	// 默认访客权限打开点歌后，新口令的访客可以控制
	owner.do("PATCH", "/api/admin/settings", map[string]any{"settings": map[string]any{"guest_default_perms": map[string]bool{"speak": true, "chat": true, "music": true}}}, nil)
	var room2 struct{ Code string }
	owner.do("POST", "/api/rooms", map[string]any{"password": "abcd"}, &room2)
	g2 := newClient(t, ts)
	g2.do("POST", "/api/guest/join", map[string]string{"code": room2.Code, "password": "abcd", "nickname": "点歌人"}, nil)
	if code := g2.do("POST", "/api/guest/bot", map[string]any{"action": "play", "kind": "url", "ref": "https://example.com/a.mp3"}, nil); code != 200 || bot.last.Body["by"] != "点歌人" || bot.last.Path != "/rooms/tmp_"+room2.Code {
		t.Fatalf("guest with music %d %+v", code, bot.last)
	}

	// 没有部署 Bot
	h2, _ := buildHandler(ctx, config.Config{DataDir: dir, LiveKitURL: lks.URL}, st)
	ts2 := httptest.NewTLSServer(h2)
	defer ts2.Close()
	k2 := newClient(t, ts2)
	k2.do("POST", "/api/auth/login", map[string]string{"username": "kiwi", "password": "hunter2hunter2"}, nil)
	if code := k2.do("GET", rn, nil, nil); code != 503 {
		t.Fatalf("no bot %d", code)
	}
}
