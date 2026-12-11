package ncm

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// TestLive 连真实的网易云做一次只读冒烟测试（搜索、取地址、读歌单、生成扫码 key），默认跳过：
//
//	LUMO_NCM_LIVE=1 go test -run TestLive -v ./internal/ncm/
func TestLive(t *testing.T) {
	if os.Getenv("LUMO_NCM_LIVE") == "" {
		t.Skip("set LUMO_NCM_LIVE=1 to call the real NetEase API")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	c := &Client{HTTP: &http.Client{Timeout: 15 * time.Second}, Quality: "exhigh"}

	songs, err := c.Search(ctx, "周杰伦", 20)
	if err != nil || len(songs) == 0 {
		t.Fatalf("search: %d songs, %v", len(songs), err)
	}
	t.Logf("search: %d songs, first: %s - %s (%d ms, tag %q)",
		len(songs), songs[0].Name, songs[0].Artist, songs[0].DurMs, songs[0].Tag)

	ids := make([]string, len(songs))
	for i, s := range songs {
		ids[i] = s.ID
	}
	urls, fails, err := c.URLs(ctx, ids)
	if err != nil {
		t.Fatalf("urls: %v", err)
	}
	reasons := map[string]int{}
	for _, f := range fails {
		reasons[f.Code]++
	}
	t.Logf("urls: %d playable, failures %v", len(urls), reasons)
	for id, u := range urls {
		host := u
		if i := strings.Index(u[8:], "/"); i > 0 {
			host = u[:8+i]
		}
		t.Logf("sample url host for %s: %s", id, host)
		break
	}

	name, tracks, err := c.Playlist(ctx, "3778678") // 云音乐热歌榜
	if err != nil {
		t.Fatalf("playlist: %v", err)
	}
	t.Logf("playlist %q: %d tracks", name, len(tracks))

	key, qr, err := c.QRKey(ctx)
	if err != nil || key == "" {
		t.Fatalf("qr key: %v", err)
	}
	t.Logf("qr url prefix: %s", qr[:strings.Index(qr, "codekey=")+8])
}
