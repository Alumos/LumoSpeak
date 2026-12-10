package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lumospeak/server/internal/bootstrap"
	"lumospeak/server/internal/config"
	"lumospeak/server/internal/store"
)

func jpegOf(w, h int, noise bool) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if noise {
		for i := range img.Pix {
			img.Pix[i] = uint8(rand.IntN(256))
		}
	} else {
		img.Set(0, 0, color.White)
	}
	var b bytes.Buffer
	jpeg.Encode(&b, img, &jpeg.Options{Quality: 100})
	return b.Bytes()
}

// raw 发送原始请求体（图片上传）。
func (x *tc) raw(path, ctype string, body []byte, out any) int {
	x.t.Helper()
	req, _ := http.NewRequest("POST", x.base+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", ctype)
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

func TestM5Images(t *testing.T) {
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
	var chans []struct{ ID, Kind string }
	owner.do("GET", "/api/spaces/"+spaces[0].ID+"/channels", nil, &chans)
	text := chans[0].ID
	up := "/api/channels/" + text + "/images"
	msgs := "/api/channels/" + text + "/messages"

	var sess struct {
		ImageMaxKB int `json:"image_max_kb"`
	}
	owner.do("GET", "/api/session", nil, &sess)
	if sess.ImageMaxKB != 300 {
		t.Fatalf("session image_max_kb %d", sess.ImageMaxKB)
	}

	type img struct {
		ID, URL string
		W, H    int
	}
	var a, b img
	if code := owner.raw(up, "image/jpeg", jpegOf(320, 200, false), &a); code != 200 || a.W != 320 || a.H != 200 || !strings.HasSuffix(a.URL, ".jpg") {
		t.Fatalf("upload %d %+v", code, a)
	}
	kiwi.raw(up, "image/jpeg", jpegOf(10, 10, false), &b)
	for name, body := range map[string][]byte{"svg": []byte("<svg onload=alert(1)>"), "huge": jpegOf(2000, 10, false)} {
		if code := owner.raw(up, "image/svg+xml", body, nil); code != 400 {
			t.Fatalf("%s accepted: %d", name, code)
		}
	}
	big := jpegOf(400, 400, true) // 约 400 KB
	if code := owner.raw(up, "image/jpeg", big, nil); code != 413 {
		t.Fatalf("over size: %d (%d bytes)", code, len(big))
	}
	resp, err := newClient(t, ts).c.Get(ts.URL + a.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/jpeg" || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("serve %d %v", resp.StatusCode, resp.Header)
	}

	// 别人的图挂不上；纯图片消息可以没有正文
	if code := owner.do("POST", msgs, map[string]any{"body": "", "images": []string{b.ID}}, nil); code != 400 {
		t.Fatalf("attach others' image: %d", code)
	}
	var m1 struct {
		ID     string
		Images []img
	}
	if code := owner.do("POST", msgs, map[string]any{"images": []string{a.ID}}, &m1); code != 200 || len(m1.Images) != 1 || m1.Images[0].W != 320 {
		t.Fatalf("image message %d %+v", code, m1)
	}
	if code := owner.do("POST", msgs, map[string]any{"body": "again", "images": []string{a.ID}}, nil); code != 400 {
		t.Fatalf("reuse attached image: %d", code)
	}
	var list []struct {
		ID     string
		Images []img
	}
	kiwi.do("GET", msgs, nil, &list)
	if len(list) != 1 || list[0].ID != m1.ID || len(list[0].Images) != 1 {
		t.Fatalf("list %+v", list)
	}

	// 删除消息：图片文件一起删
	var m2 struct{ ID string }
	kiwi.do("POST", msgs, map[string]any{"body": "看图", "images": []string{b.ID}}, &m2)
	kiwi.do("DELETE", "/api/messages/"+m2.ID, nil, nil)
	if _, err := os.Stat(filepath.Join(dir, "media", "images", b.ID+".jpg")); !os.IsNotExist(err) {
		t.Fatalf("deleted message image still on disk: %v", err)
	}

	// 过期：把第一张图改成 40 天前，调到 7 天要先确认，确认后消息不再出现
	st.DB.Exec(`UPDATE attachments SET created_at = ? WHERE id = ?`, time.Now().AddDate(0, 0, -40).UnixMilli(), a.ID)
	next := map[string]any{"image_retention_days": 7}
	var pv struct {
		Images       int64
		ConfirmToken string `json:"confirm_token"`
	}
	if code := owner.do("POST", "/api/admin/storage/preview", map[string]any{"settings": next}, &pv); code != 200 || pv.Images != 1 || pv.ConfirmToken == "" {
		t.Fatalf("preview %d %+v", code, pv)
	}
	var saved struct{ Cleaned struct{ Images int64 } }
	if code := owner.do("PATCH", "/api/admin/settings", map[string]any{"settings": next, "confirm_token": pv.ConfirmToken}, &saved); code != 200 || saved.Cleaned.Images != 1 {
		t.Fatalf("save %d %+v", code, saved)
	}
	kiwi.do("GET", msgs, nil, &list)
	for _, m := range list {
		if m.ID == m1.ID {
			t.Fatal("expired image-only message still listed")
		}
	}
	if r2, _ := newClient(t, ts).c.Get(ts.URL + a.URL); r2.StatusCode != 404 {
		t.Fatalf("expired image still served: %d", r2.StatusCode)
	}
	var storage struct {
		Usage struct{ Images struct{ Count int64 } }
	}
	owner.do("GET", "/api/admin/storage", nil, &storage)
	if storage.Usage.Images.Count != 0 {
		t.Fatalf("storage %+v", storage.Usage.Images)
	}
}

func TestM5ReplayMark(t *testing.T) {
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
	lk := &fakeLiveKit{}
	lks := httptest.NewServer(lk)
	defer lks.Close()
	tok, _ := bootstrap.EnsureSetupToken(dir)
	h, _ := buildHandler(ctx, config.Config{DataDir: dir, LiveKitURL: lks.URL}, st)
	ts := httptest.NewTLSServer(h)
	defer ts.Close()

	owner := newClient(t, ts)
	owner.do("POST", "/api/setup", map[string]string{"token": tok, "username": "lumo", "password": "hunter2hunter2"}, nil)
	var me struct{ User struct{ ID string } }
	owner.do("GET", "/api/session", nil, &me)
	var room struct{ Code string }
	owner.do("POST", "/api/rooms", map[string]any{"password": "abcd"}, &room)
	rn := "tmp_" + room.Code

	if code := owner.do("POST", "/api/rooms/"+rn+"/replay", map[string]bool{"on": true}, nil); code != 204 {
		t.Fatalf("member replay on %d", code)
	}
	if !lk.called("UpdateParticipant", `"identity":"u:`+me.User.ID+`"`) || !lk.called("UpdateParticipant", `"replay":"1"`) {
		t.Fatalf("no attribute update: %v", lk.calls)
	}
	if code := owner.do("POST", "/api/rooms/tmp_NOPE00/replay", map[string]bool{"on": true}, nil); code != 404 {
		t.Fatalf("other room %d", code)
	}
	g := newClient(t, ts)
	g.do("POST", "/api/guest/join", map[string]string{"code": room.Code, "password": "abcd", "nickname": "路人"}, nil)
	if code := g.do("POST", "/api/guest/replay", map[string]bool{"on": false}, nil); code != 204 || !lk.called("UpdateParticipant", `"replay":""`) {
		t.Fatalf("guest replay off %d", code)
	}
	if code := newClient(t, ts).do("POST", "/api/guest/replay", map[string]bool{"on": true}, nil); code != 401 {
		t.Fatalf("anonymous %d", code)
	}
}
