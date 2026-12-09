package main

import (
	"bytes"
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"lumospeak/server/internal/bootstrap"
	"lumospeak/server/internal/config"
	"lumospeak/server/internal/store"
)

func TestM3Settings(t *testing.T) {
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

	type values struct {
		RegistrationMode     string `json:"registration_mode"`
		AnonTempRooms        bool   `json:"anon_temp_rooms"`
		MessageRetentionDays int    `json:"message_retention_days"`
		BackupKeep           int    `json:"backup_keep"`
	}
	var v values
	if code := owner.do("GET", "/api/admin/settings", nil, &v); code != 200 || v.RegistrationMode != "invite" || v.MessageRetentionDays != 180 || v.BackupKeep != 7 {
		t.Fatalf("defaults %d %+v", code, v)
	}
	if code := kiwi.do("GET", "/api/admin/settings", nil, nil); code != 403 {
		t.Fatalf("member reading admin settings: %d", code)
	}

	// 不删数据的修改：直接保存，留下修改记录
	if code := owner.do("PATCH", "/api/admin/settings", map[string]any{"settings": map[string]any{
		"anon_temp_rooms": true, "guest_default_perms": map[string]bool{"speak": false, "chat": true},
	}}, nil); code != 200 {
		t.Fatalf("save %d", code)
	}
	if code := owner.do("PATCH", "/api/admin/settings", map[string]any{"settings": map[string]any{"backup_keep": 99}}, nil); code != 400 {
		t.Fatalf("out of range: %d", code)
	}
	var audit []struct{ Key, Old, New, By string }
	owner.do("GET", "/api/admin/settings/audit", nil, &audit)
	if len(audit) != 2 || audit[0].By != "lumo" {
		t.Fatalf("audit %+v", audit)
	}

	// 调短消息保留期：先预览，不带令牌 409，带令牌保存并立即清理
	now := time.Now().UnixMilli()
	var chID string
	st.DB.QueryRow(`SELECT id FROM channels WHERE kind = 'text'`).Scan(&chID)
	for i, age := range []int64{100, 1} {
		st.DB.Exec(`INSERT INTO messages (id, channel_id, author_id, author_name, body, created_at) VALUES (?, ?, 'u:x', 'x', 'hello', ?)`,
			"01OLD000000000000000000000"[:25]+string(rune('A'+i)), chID, now-age*24*3600*1000)
	}
	next := map[string]any{"message_retention_days": 30}
	var pv struct {
		Messages     int64
		ConfirmToken string `json:"confirm_token"`
	}
	if code := owner.do("POST", "/api/admin/storage/preview", map[string]any{"settings": next}, &pv); code != 200 || pv.Messages != 1 || pv.ConfirmToken == "" {
		t.Fatalf("preview %d %+v", code, pv)
	}
	if code := owner.do("PATCH", "/api/admin/settings", map[string]any{"settings": next}, nil); code != 409 {
		t.Fatalf("save without confirm: %d", code)
	}
	var saved struct {
		Cleaned struct{ Messages int64 }
	}
	if code := owner.do("PATCH", "/api/admin/settings", map[string]any{"settings": next, "confirm_token": pv.ConfirmToken}, &saved); code != 200 || saved.Cleaned.Messages != 1 {
		t.Fatalf("confirmed save %d %+v", code, saved)
	}
	var left int
	st.DB.QueryRow(`SELECT count(*) FROM messages`).Scan(&left)
	if left != 1 {
		t.Fatalf("messages left %d", left)
	}

	// 匿名建房：开关已打开；访客权限取自设置
	anon := newClient(t, ts)
	if code := anon.do("POST", "/api/rooms", map[string]any{"ttl_hours": 48}, nil); code != 400 {
		t.Fatalf("anon ttl > 24h: %d", code)
	}
	var room struct{ Code, Title string }
	if code := anon.do("POST", "/api/rooms", map[string]any{}, &room); code != 200 || room.Title != "临时房间" {
		t.Fatalf("anon room %d %+v", code, room)
	}
	var g struct {
		Perms struct{ Speak, Chat bool }
	}
	anon.do("POST", "/api/guest/join", map[string]string{"code": room.Code, "nickname": "路人"}, &g)
	if g.Perms.Speak || !g.Perms.Chat {
		t.Fatalf("guest perms %+v", g.Perms)
	}

	// 账号：改显示名、看设备、改密码后其他设备下线
	var me struct {
		User struct {
			DisplayName string `json:"display_name"`
		}
	}
	if code := kiwi.do("PATCH", "/api/me", map[string]string{"display_name": " 奇异果 "}, &me); code != 200 || me.User.DisplayName != "奇异果" {
		t.Fatalf("rename %d %+v", code, me)
	}
	phone := newClient(t, ts)
	phone.do("POST", "/api/auth/login", map[string]string{"username": "kiwi", "password": "hunter2hunter2"}, nil)
	var sess []struct {
		ID      string
		Current bool
	}
	kiwi.do("GET", "/api/me/sessions", nil, &sess)
	if len(sess) != 2 {
		t.Fatalf("sessions %+v", sess)
	}
	if code := kiwi.do("POST", "/api/me/password", map[string]string{"old_password": "wrong-password", "new_password": "newpassword1"}, nil); code != 401 {
		t.Fatalf("wrong old password: %d", code)
	}
	if code := kiwi.do("POST", "/api/me/password", map[string]string{"old_password": "hunter2hunter2", "new_password": "newpassword1"}, nil); code != 204 {
		t.Fatalf("change password: %d", code)
	}
	var s1, s2 struct{ Kind string }
	kiwi.do("GET", "/api/session", nil, &s1)
	phone.do("GET", "/api/session", nil, &s2)
	if s1.Kind != "user" || s2.Kind != "anon" {
		t.Fatalf("after password change: this=%s other=%s", s1.Kind, s2.Kind)
	}

	// 启动时的 Daily 会写出一份备份（合法的 SQLite 文件）
	var files []string
	for range 50 {
		files, _ = filepath.Glob(filepath.Join(dir, "backups", "lumo-*.db"))
		if len(files) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(files) != 1 {
		t.Fatalf("backups %v", files)
	}
	head, _ := os.ReadFile(files[0])
	if !bytes.HasPrefix(head, []byte("SQLite format 3")) {
		t.Fatal("backup is not a SQLite file")
	}
	var storage struct {
		DBBytes int64 `json:"db_bytes"`
		Usage   struct {
			Messages struct{ Count int64 }
			Backups  struct{ Count int64 }
		}
	}
	if code := owner.do("GET", "/api/admin/storage", nil, &storage); code != 200 || storage.DBBytes == 0 || storage.Usage.Messages.Count != 1 || storage.Usage.Backups.Count != 1 {
		t.Fatalf("storage %d %+v", code, storage)
	}
}
