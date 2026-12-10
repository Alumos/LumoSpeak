package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"lumospeak/server/internal/bootstrap"
	"lumospeak/server/internal/config"
	"lumospeak/server/internal/store"
)

func (x *tc) put(path, ctype string, body []byte, out any) int {
	x.t.Helper()
	req, _ := http.NewRequest("PUT", x.base+path, bytes.NewReader(body))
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

type m7Chan struct {
	XID       string `json:"id"`
	XKind     string `json:"kind"`
	XName     string `json:"name"`
	ExpiresAt int64  `json:"expires_at"`
	CanManage bool   `json:"can_manage"`
}

func TestM7RoomsAndChannels(t *testing.T) {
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
	pear := newClient(t, ts)
	pear.do("POST", "/api/auth/register", map[string]string{"username": "pear", "display_name": "Pear", "password": "hunter2hunter2", "invite": inv.Code}, nil)

	// 房间：只有管理员能建；建好后所有人都能看到，带一个文字和一个语音频道
	if code := kiwi.do("POST", "/api/spaces", map[string]string{"name": "开黑"}, nil); code != 403 {
		t.Fatalf("member create space %d", code)
	}
	var sp struct{ ID, Name string }
	if code := owner.do("POST", "/api/spaces", map[string]string{"name": "开黑"}, &sp); code != 201 || sp.ID == "" {
		t.Fatalf("create space %d", code)
	}
	var spaces []struct{ ID, Name, Icon string }
	kiwi.do("GET", "/api/spaces", nil, &spaces)
	if len(spaces) != 2 || spaces[1].Name != "开黑" {
		t.Fatalf("kiwi spaces %+v", spaces)
	}
	var chans []m7Chan
	kiwi.do("GET", "/api/spaces/"+sp.ID+"/channels", nil, &chans)
	if len(chans) != 2 || chans[0].XKind != "text" || chans[1].XKind != "voice" || chans[0].CanManage {
		t.Fatalf("default channels %+v", chans)
	}
	if code := owner.do("PATCH", "/api/spaces/"+sp.ID, map[string]string{"name": "  "}, nil); code != 400 {
		t.Fatalf("blank name %d", code)
	}

	// 临时频道：普通用户建的自动带时效，最多 3 个，只能改名
	var tmp m7Chan
	if code := kiwi.do("POST", "/api/spaces/"+sp.ID+"/channels", map[string]any{"kind": "voice", "name": "五排", "hours": 0}, &tmp); code != 201 {
		t.Fatalf("temp channel %d", code)
	}
	if d := time.Until(time.UnixMilli(tmp.ExpiresAt)); d < 23*time.Hour || d > 25*time.Hour {
		t.Fatalf("temp expiry %v", d)
	}
	for i := 0; i < 2; i++ {
		kiwi.do("POST", "/api/spaces/"+sp.ID+"/channels", map[string]any{"kind": "text", "name": "临时"}, nil)
	}
	if code := kiwi.do("POST", "/api/spaces/"+sp.ID+"/channels", map[string]any{"kind": "text", "name": "第四个"}, nil); code != 409 {
		t.Fatalf("fourth temp %d", code)
	}
	if code := kiwi.do("PATCH", "/api/channels/"+tmp.XID, map[string]any{"name": "五排车队"}, nil); code != 204 {
		t.Fatalf("rename own %d", code)
	}
	if code := kiwi.do("PATCH", "/api/channels/"+tmp.XID, map[string]any{"hours": 0}, nil); code != 403 {
		t.Fatalf("member make permanent %d", code)
	}
	if code := pear.do("DELETE", "/api/channels/"+tmp.XID, nil, nil); code != 404 {
		t.Fatalf("other deletes %d", code)
	}
	if code := kiwi.do("DELETE", "/api/channels/"+chans[0].XID, nil, nil); code != 404 {
		t.Fatalf("member deletes permanent %d", code)
	}
	kiwi.do("GET", "/api/spaces/"+sp.ID+"/channels", nil, &chans)
	mine := 0
	for _, c := range chans {
		if c.CanManage {
			mine++
		}
	}
	if mine != 3 {
		t.Fatalf("can_manage count %d", mine)
	}
	if code := kiwi.do("DELETE", "/api/channels/"+tmp.XID, nil, nil); code != 204 || !lk.called("DeleteRoom", "ch_"+tmp.XID) {
		t.Fatalf("delete own %d", code)
	}

	// 管理员：永久或任意时效
	var perm m7Chan
	owner.do("POST", "/api/spaces/"+sp.ID+"/channels", map[string]any{"kind": "voice", "name": "排位", "hours": 0, "voice_quality": "hd"}, &perm)
	if perm.ExpiresAt != 0 {
		t.Fatalf("admin permanent %+v", perm)
	}
	if code := owner.do("PATCH", "/api/channels/"+perm.XID, map[string]any{"hours": 2}, nil); code != 204 {
		t.Fatalf("admin set hours %d", code)
	}
	if code := owner.do("PATCH", "/api/channels/"+perm.XID, map[string]any{"voice_quality": "ultra"}, nil); code != 400 {
		t.Fatalf("bad quality %d", code)
	}

	// 图标和头像
	var icon struct{ Icon string }
	if code := owner.put("/api/spaces/"+sp.ID+"/icon", "image/jpeg", jpegOf(128, 128, false), &icon); code != 200 || icon.Icon == "" {
		t.Fatalf("icon %d", code)
	}
	if resp, err := owner.c.Get(ts.URL + icon.Icon); err != nil || resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("get icon %v", resp.StatusCode)
	}
	if code := kiwi.put("/api/spaces/"+sp.ID+"/icon", "image/jpeg", jpegOf(64, 64, false), nil); code != 403 {
		t.Fatalf("member icon %d", code)
	}
	if code := owner.put("/api/spaces/"+sp.ID+"/icon", "image/jpeg", jpegOf(1024, 1024, false), nil); code != 400 {
		t.Fatalf("huge icon %d", code)
	}
	var av struct {
		AvatarURL string `json:"avatar_url"`
	}
	if code := kiwi.put("/api/me/avatar", "image/jpeg", jpegOf(96, 96, false), &av); code != 200 {
		t.Fatalf("avatar %d", code)
	}
	var me struct {
		User struct {
			AvatarURL string `json:"avatar_url"`
		}
	}
	kiwi.do("GET", "/api/session", nil, &me)
	if me.User.AvatarURL != av.AvatarURL {
		t.Fatalf("session avatar %q", me.User.AvatarURL)
	}

	// 删除房间：图标文件一起删；最后一个房间不能删
	if code := owner.do("DELETE", "/api/spaces/"+sp.ID, nil, nil); code != 204 {
		t.Fatalf("delete space %d", code)
	}
	if resp, _ := owner.c.Get(ts.URL + icon.Icon); resp.StatusCode != 404 {
		t.Fatalf("icon kept %d", resp.StatusCode)
	}
	owner.do("GET", "/api/spaces", nil, &spaces)
	if code := owner.do("DELETE", "/api/spaces/"+spaces[0].ID, nil, nil); code != 409 {
		t.Fatalf("last space %d", code)
	}
}

// voiceCode 为第一个房间的第一个语音频道生成访客口令，返回口令和 LiveKit 房间名。
func voiceCode(t *testing.T, owner *tc, password string) (code, room string) {
	t.Helper()
	var spaces []struct{ ID string }
	owner.do("GET", "/api/spaces", nil, &spaces)
	var chans []struct{ ID, Kind string }
	owner.do("GET", "/api/spaces/"+spaces[0].ID+"/channels", nil, &chans)
	for _, c := range chans {
		if c.Kind != "voice" {
			continue
		}
		var jc struct{ Code string }
		if st := owner.do("POST", "/api/channels/"+c.ID+"/join-codes", map[string]string{"password": password}, &jc); st != 200 || jc.Code == "" {
			t.Fatalf("channel code %d", st)
		}
		return jc.Code, "ch_" + c.ID
	}
	t.Fatal("no voice channel")
	return "", ""
}
