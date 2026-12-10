package settings

import "testing"

func TestParseFallsBackPerKey(t *testing.T) {
	v := parse(map[string]string{
		"registration_mode":      "open",
		"message_retention_days": "3",   // 超范围 → 默认
		"backup_keep":            "0",   // 合法：关闭备份
		"session_ttl_days":       "abc", // 无法解析 → 默认
		"guest_default_perms":    `{"speak":false,"chat":true}`,
		"anon_temp_rooms":        "true",
	})
	d := Defaults()
	if v.RegistrationMode != "open" || v.MessageRetentionDays != d.MessageRetentionDays || v.BackupKeep != 0 ||
		v.SessionTTLDays != d.SessionTTLDays || v.GuestPerms.Speak || !v.GuestPerms.Chat || !v.AnonTempRooms {
		t.Fatalf("%+v", v)
	}
}

func TestValidateAndDiff(t *testing.T) {
	v := Defaults()
	v.MessageRetentionDays = 0
	if e := v.Validate(); e != nil {
		t.Fatal(e)
	}
	v.TempRoomIdleMinutes = 2
	if e := v.Validate(); e == nil || e.Key != "temp_room_idle_minutes" {
		t.Fatalf("want temp_room_idle_minutes error, got %v", e)
	}
	for icp, ok := range map[string]bool{"": true, "京ICP备12345678号-1": true, " 京ICP备1号": false, "a\nb": false} {
		w := Defaults()
		w.ICP = icp
		if (w.Validate() == nil) != ok {
			t.Fatalf("icp %q: valid=%v", icp, !ok)
		}
	}
	b := Defaults()
	b.BackupKeep = 3
	if c := Diff(Defaults(), b); len(c) != 1 || c[0] != (Change{"backup_keep", "7", "3"}) {
		t.Fatalf("%+v", c)
	}
}
