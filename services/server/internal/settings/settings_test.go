package settings

import "testing"

func TestParseFallsBackPerKey(t *testing.T) {
	v := parse(map[string]string{
		"registration_mode":      "open",
		"message_retention_days": "3",   // 超范围 → 默认
		"backup_keep":            "0",   // 合法：关闭备份
		"session_ttl_days":       "abc", // 无法解析 → 默认
		"guest_default_perms":    `{"speak":false,"chat":true}`,
	})
	d := Defaults()
	if v.RegistrationMode != "open" || v.MessageRetentionDays != d.MessageRetentionDays || v.BackupKeep != 0 ||
		v.SessionTTLDays != d.SessionTTLDays || v.GuestPerms.Speak || !v.GuestPerms.Chat {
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

	for u, ok := range map[string]bool{
		"":                                true,
		"https://api.example.com/img?x=1": true,
		"http://api.example.com/":         false,
		"javascript:alert(1)":             false,
		"https://":                        false,
		"https://a b.com/":                false,
		"https://u:p@example.com/":        false,
		" https://example.com/":           false,
	} {
		w := Defaults()
		w.WallpaperURL = u
		if (w.Validate() == nil) != ok {
			t.Fatalf("wallpaper_url %q: valid=%v", u, !ok)
		}
	}
}

func TestParseLook(t *testing.T) {
	v := parse(map[string]string{"wallpaper": "false", "wallpaper_url": "http://x.com/", "glass_blur": "99", "glass_opacity": "35"})
	if v.Wallpaper || v.WallpaperURL != "" || v.GlassBlur != Defaults().GlassBlur || v.GlassOpacity != 35 {
		t.Fatalf("%+v", v)
	}
	if d := parse(map[string]string{}); !d.Wallpaper {
		t.Fatal("wallpaper should default on")
	}
}
