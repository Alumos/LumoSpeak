package ncm

import (
	"context"
	"errors"
	"net/http"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestBuildLyric(t *testing.T) {
	none := Lyric{Lines: []LyricLine{}}
	cases := []struct {
		name, lrc, tr string
		want          Lyric
	}{
		{"原文加翻译，跳过制作人员和元数据",
			"{\"t\":0,\"c\":[{\"tx\":\"作词: \"},{\"tx\":\"A\"}]}\n[by:x]\n[00:16.660]one\r\n[00:20.84]two\n[00:24.9]three\n[00:30.000]\n",
			"[by:y]\n[00:16.66]一\n[00:20.840]二\n[00:24.900]three",
			Lyric{true, []LyricLine{{16660, "one", "一"}, {20840, "two", "二"}, {24900, "three", ""}}}},
		{"一行多个时间戳，按时间排好",
			"[00:10.00][01:05.50]副歌\n[00:20]主歌", "[00:10.00][01:05.50]chorus",
			Lyric{true, []LyricLine{{10000, "副歌", "chorus"}, {20000, "主歌", ""}, {65500, "副歌", "chorus"}}}},
		{"offset 为正提前，不早于 0",
			"[offset:+500]\n[00:00.20]a\n[00:02.00]b", "",
			Lyric{true, []LyricLine{{0, "a", ""}, {1500, "b", ""}}}},
		{"offset 为负推后", "[offset:-500]\n[00:02.00]b", "", Lyric{true, []LyricLine{{2500, "b", ""}}}},
		{"无时间轴", "第一行\n\n第二行", "", Lyric{false, []LyricLine{{0, "第一行", ""}, {0, "第二行", ""}}}},
		{"有时间轴时忽略没标时间的行", "说明\n[00:01.00]a", "", Lyric{true, []LyricLine{{1000, "a", ""}}}},
		{"空", "", "", none},
		{"只有时间戳", "[00:01.00]\n[00:02.00]", "", none},
		{"纯音乐", "{\"t\":0,\"c\":[{\"tx\":\"作曲: \"}]}\n[00:05.00]纯音乐，请欣赏\n", "", none},
		{"暂无歌词", "[00:00.00]暂无歌词", "", none},
	}
	for _, c := range cases {
		if got := buildLyric(c.lrc, c.tr); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, c.want)
		}
	}
}

func TestLyric(t *testing.T) {
	c, _ := newFake(t, func(path string, data map[string]any, w http.ResponseWriter) {
		if path != "/api/song/lyric/v1" {
			http.NotFound(w, nil)
			return
		}
		switch data["id"] {
		case "1":
			w.Write([]byte(`{"code":200,"lrc":{"lyric":"[00:01.00]a"},"tlyric":{"lyric":"[00:01.00]甲"}}`))
		case "2": // 纯音乐：即使带着歌词也不显示
			w.Write([]byte(`{"code":200,"pureMusic":true,"lrc":{"lyric":"[00:01.00]a"}}`))
		case "3":
			w.Write([]byte(`{"code":200,"uncollected":true}`))
		default:
			w.Write([]byte(`{"code":500}`))
		}
	})
	ctx := context.Background()
	if l, err := c.Lyric(ctx, "1"); err != nil || !l.Synced || len(l.Lines) != 1 || l.Lines[0].Tr != "甲" {
		t.Fatalf("%+v %v", l, err)
	}
	for _, id := range []string{"2", "3"} {
		if l, err := c.Lyric(ctx, id); err != nil || l.Lines == nil || len(l.Lines) != 0 {
			t.Fatalf("%s: %+v %v", id, l, err)
		}
	}
	if _, err := c.Lyric(ctx, "4"); !errors.Is(err, errUpstream) {
		t.Fatal(err)
	}
}

// TestLiveLyric 用不登录的客户端取一首带翻译的歌：LUMO_NCM_LIVE=1 go test -run TestLiveLyric -v ./internal/ncm/
func TestLiveLyric(t *testing.T) {
	if os.Getenv("LUMO_NCM_LIVE") == "" {
		t.Skip("set LUMO_NCM_LIVE=1 to call the real NetEase API")
	}
	c := &Client{HTTP: &http.Client{Timeout: 15 * time.Second}}
	l, err := c.Lyric(context.Background(), "27759600")
	if err != nil || !l.Synced || len(l.Lines) < 10 || l.Lines[0].Tr == "" {
		t.Fatalf("%d lines, synced %v, %v", len(l.Lines), l.Synced, err)
	}
	t.Logf("%d lines, first at %d ms", len(l.Lines), l.Lines[0].T)
}
