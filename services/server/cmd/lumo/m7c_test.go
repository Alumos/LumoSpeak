package main

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"lumospeak/server/internal/bootstrap"
	"lumospeak/server/internal/config"
	"lumospeak/server/internal/lk"
	"lumospeak/server/internal/store"
)

func TestM7Admin(t *testing.T) {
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
	reg := func(user, name string) *tc {
		c := newClient(t, ts)
		c.do("POST", "/api/auth/register", map[string]string{"username": user, "display_name": name, "password": "hunter2hunter2", "invite": inv.Code}, nil)
		return c
	}
	kiwi, pear := reg("kiwi", "Kiwi"), reg("pear", "Pear")

	type user struct {
		ID, Username string
		Role         string `json:"site_role"`
		DisplayName  string `json:"display_name"`
		DisabledAt   int64  `json:"disabled_at"`
		Voice        *struct {
			ChannelName string `json:"channel_name"`
		}
	}
	var users []user
	if code := kiwi.do("GET", "/api/admin/users", nil, nil); code != 403 {
		t.Fatalf("member lists users %d", code)
	}
	owner.do("GET", "/api/admin/users", nil, &users)
	if len(users) != 3 || users[0].Role != "owner" {
		t.Fatalf("users %+v", users)
	}
	id := map[string]string{}
	for _, u := range users {
		id[u.Username] = u.ID
	}

	// 站长提拔 Kiwi；管理员不能动站长、自己和其他管理员
	if code := owner.do("PATCH", "/api/admin/users/"+id["kiwi"], map[string]string{"site_role": "admin"}, nil); code != 204 {
		t.Fatalf("promote %d", code)
	}
	if code := owner.do("PATCH", "/api/admin/users/"+id["lumo"], map[string]any{"disabled": true}, nil); code != 403 {
		t.Fatalf("owner disables self %d", code)
	}
	if code := kiwi.do("PATCH", "/api/admin/users/"+id["lumo"], map[string]string{"display_name": "x"}, nil); code != 403 {
		t.Fatalf("admin edits owner %d", code)
	}
	if code := kiwi.do("PATCH", "/api/admin/users/"+id["kiwi"], map[string]string{"site_role": "member"}, nil); code != 403 {
		t.Fatalf("admin edits self %d", code)
	}
	if code := kiwi.do("PATCH", "/api/admin/users/"+id["pear"], map[string]string{"site_role": "owner"}, nil); code != 400 {
		t.Fatalf("grant owner %d", code)
	}

	// Pear 建一个临时频道，再进语音
	var spaces []struct{ ID string }
	pear.do("GET", "/api/spaces", nil, &spaces)
	var ch struct{ ID string }
	pear.do("POST", "/api/spaces/"+spaces[0].ID+"/channels", map[string]string{"kind": "voice", "name": "梨子的车"}, &ch)
	room := "ch_" + ch.ID
	webhook(t, ts, keys, `{"event":"participant_joined","room":{"name":"`+room+`"},"participant":{"identity":"u:`+id["pear"]+`","name":"Pear"}}`)
	var detail struct {
		user
		Sessions []struct{ IP string }
		Channels []struct{ Name string }
	}
	kiwi.do("GET", "/api/admin/users/"+id["pear"], nil, &detail)
	if len(detail.Sessions) != 1 || len(detail.Channels) != 1 || detail.Channels[0].Name != "梨子的车" || detail.Voice == nil || detail.Voice.ChannelName != "梨子的车" {
		t.Fatalf("detail %+v", detail)
	}

	// 改名、停用：会话失效并移出语音；启用；重设密码
	if code := kiwi.do("PATCH", "/api/admin/users/"+id["pear"], map[string]any{"display_name": " 梨子 ", "disabled": true}, nil); code != 204 {
		t.Fatalf("disable %d", code)
	}
	if !fake.called("RemoveParticipant", `"identity":"u:`+id["pear"]+`"`) {
		t.Fatalf("not removed from voice: %v", fake.calls)
	}
	var s struct{ Kind string }
	pear.do("GET", "/api/session", nil, &s)
	if s.Kind != "anon" {
		t.Fatalf("disabled session still valid: %s", s.Kind)
	}
	if code := newClient(t, ts).do("POST", "/api/auth/login", map[string]string{"username": "pear", "password": "hunter2hunter2"}, nil); code == 204 || code == 200 {
		t.Fatalf("disabled login %d", code)
	}
	kiwi.do("PATCH", "/api/admin/users/"+id["pear"], map[string]any{"disabled": false}, nil)
	if code := kiwi.do("POST", "/api/admin/users/"+id["pear"]+"/password", map[string]string{"password": "short"}, nil); code != 400 {
		t.Fatalf("short password %d", code)
	}
	if code := kiwi.do("POST", "/api/admin/users/"+id["pear"]+"/password", map[string]string{"password": "newpassword1"}, nil); code != 204 {
		t.Fatalf("reset password %d", code)
	}
	if code := newClient(t, ts).do("POST", "/api/auth/login", map[string]string{"username": "pear", "password": "newpassword1"}, nil); code != 204 && code != 200 {
		t.Fatalf("login after reset %d", code)
	}

	// 全站访客口令：管理员作废别人的口令要记录
	voiceCode(t, owner, "")
	var codes []struct {
		Code        string
		ChannelName string `json:"channel_name"`
		CreatorName string `json:"creator_name"`
	}
	kiwi.do("GET", "/api/admin/join-codes", nil, &codes)
	if len(codes) != 1 || codes[0].ChannelName == "" || codes[0].CreatorName != "lumo" {
		t.Fatalf("codes %+v", codes)
	}
	if code := kiwi.do("DELETE", "/api/join-codes/"+codes[0].Code, nil, nil); code != 204 {
		t.Fatalf("revoke %d", code)
	}

	var log []struct{ Actor, Action, Target, Detail string }
	owner.do("GET", "/api/admin/log", nil, &log)
	var actions []string
	for _, e := range log {
		actions = append(actions, e.Action)
	}
	got := strings.Join(actions, ",")
	if got != "code.revoke,user.password,user.update,user.update,user.update" || !strings.Contains(log[3].Detail, "停用") || log[4].Detail != "角色 成员 → 管理员" {
		t.Fatalf("log %s %+v", got, log)
	}
}
