package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"lumospeak/server/internal/bootstrap"
	"lumospeak/server/internal/config"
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
