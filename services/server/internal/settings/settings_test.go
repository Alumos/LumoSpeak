package settings

import (
	"strconv"
	"testing"
)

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

// 重构前逐项手写的范围，作为 intFields 的独立对照。
func TestIntFieldRanges(t *testing.T) {
	want := map[string]struct {
		lo, hi int
		zero   bool
	}{
		"message_retention_days": {7, 3650, true}, "temp_room_idle_minutes": {5, 1440, false},
		"session_ttl_days": {1, 365, false}, "backup_keep": {0, 60, false}, "sound_limit": {10, 500, false},
		"image_retention_days": {1, 365, true}, "media_quota_mb": {100, 51200, false},
		"image_max_kb": {100, 2048, false}, "temp_channel_hours": {1, 720, false},
		"glass_blur": {0, 40, false}, "glass_opacity": {10, 100, false},
	}
	if len(intFields) != len(want) {
		t.Fatalf("intFields has %d entries, want %d", len(intFields), len(want))
	}
	for _, f := range intFields {
		r := want[f.key]
		for n, ok := range map[int]bool{r.lo: true, r.hi: true, r.lo - 1: r.zero && r.lo-1 == 0, r.hi + 1: false, 0: r.zero || r.lo == 0} {
			v := Defaults()
			*f.ptr(&v) = n
			if e := v.Validate(); (e == nil) != ok || (e != nil && e.Key != f.key) {
				t.Errorf("%s=%d: Validate() = %v, want ok=%v", f.key, n, e, ok)
			}
			p := parse(map[string]string{f.key: strconv.Itoa(n)})
			if got := *f.ptr(&p); ok != (got == n) {
				t.Errorf("%s=%d: parse kept %d", f.key, n, got)
			}
		}
	}
	v := Defaults()
	v.MessageRetentionDays = 3
	if e := v.Validate(); e == nil || e.Message != "范围是 7–3650 天，0 表示永久" {
		t.Errorf("message_retention_days message = %v", e)
	}
}
