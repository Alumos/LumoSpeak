package media

import (
	"bytes"
	"image"
	"image/jpeg"
	"testing"
	"time"

	"lumospeak/server/internal/settings"
)

func jpg(w, h int) []byte {
	var b bytes.Buffer
	jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)), nil)
	return b.Bytes()
}

func TestCheck(t *testing.T) {
	if ext, w, h, err := Check(jpg(320, 200)); err != nil || ext != "jpg" || w != 320 || h != 200 {
		t.Fatalf("%s %d %d %v", ext, w, h, err)
	}
	if _, _, _, err := Check(jpg(1601, 10)); err == nil {
		t.Fatal("oversized accepted")
	}
	for _, bad := range [][]byte{nil, []byte("GIF89a......"), []byte("RIFF\x00\x00\x00\x00WEBPjunk"), []byte("<svg onload=alert(1)>")} {
		if _, _, _, err := Check(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestPlan(t *testing.T) {
	now := time.UnixMilli(100 * 86400000)
	day := int64(86400000)
	imgs := []Img{
		{ID: "a", Bytes: 400 << 20, CreatedAt: now.UnixMilli() - 40*day},
		{ID: "b", Bytes: 400 << 20, CreatedAt: now.UnixMilli() - 10*day},
		{ID: "c", Bytes: 400 << 20, CreatedAt: now.UnixMilli() - 5*day},
		{ID: "d", Bytes: 100 << 20, CreatedAt: now.UnixMilli() - day},
	}
	v := settings.Defaults() // 30 天、1024 MB
	ids := func(d []Img) (s string) {
		for _, x := range d {
			s += x.ID
		}
		return
	}
	// a 过期；剩 900 MB 不超额
	if got := ids(Plan(imgs, v, now)); got != "a" {
		t.Fatalf("default %q", got)
	}
	// 上限 500 MB：a 过期，再删 b，剩 500 MB 正好不超额
	v.MediaQuotaMB = 500
	if got := ids(Plan(imgs, v, now)); got != "ab" {
		t.Fatalf("quota %q", got)
	}
	// 永久保留、上限足够：什么都不删
	v.ImageRetentionDays, v.MediaQuotaMB = 0, 51200
	if got := ids(Plan(imgs, v, now)); got != "" {
		t.Fatalf("keep %q", got)
	}
}
