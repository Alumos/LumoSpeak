package dj

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/livekit/server-sdk-go/v2/pkg/oggreader"

	"lumospeak/bot/internal/ncm"
)

func ids(ts []Track) string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.Ref
	}
	return strings.Join(out, ",")
}

func blockStream(ctx context.Context, _ Track, _ func()) error {
	<-ctx.Done()
	return nil
}

func newTestPlayer(refs ...string) *Player {
	p := &Player{m: &Manager{testStream: blockStream}, name: "ch_test"}
	for _, r := range refs {
		p.queue = append(p.queue, Track{ID: newID(), Kind: KindLib, Ref: r, Title: r})
	}
	return p
}

func TestQueueControls(t *testing.T) {
	p := newTestPlayer("a", "b", "c")
	p.mu.Lock()
	defer p.mu.Unlock()
	now := func() string {
		if p.now == nil {
			return ""
		}
		return p.now.Ref
	}
	p.nextLocked()
	if now() != "a" || p.stateLocked().CanPrev != true {
		t.Fatal(now())
	}
	p.advanceLocked(false, false) // 下一首
	if now() != "b" || ids(p.hist) != "a" || ids(p.queue) != "c" {
		t.Fatal(now(), ids(p.hist), ids(p.queue))
	}
	p.prevLocked() // 刚开始播：回到上一首，b 放回队首
	if now() != "a" || ids(p.queue) != "b,c" || len(p.hist) != 0 {
		t.Fatal(now(), ids(p.queue))
	}
	p.posMs = 10_000 // 播了 10 秒：上一首 = 从头再来
	p.prevLocked()
	if now() != "a" || p.posMs != 0 || ids(p.queue) != "b,c" {
		t.Fatal(now(), p.posMs)
	}

	p.mode = "one"
	p.advanceLocked(true, false) // 单曲循环：自然播完还是这首
	if now() != "a" || ids(p.queue) != "b,c" {
		t.Fatal(now())
	}
	p.advanceLocked(true, true) // 但播放失败要往下走
	if now() != "b" {
		t.Fatal(now())
	}
	p.mode = "all"
	p.advanceLocked(false, false) // 列表循环：b 回到队尾，换新 ID
	if now() != "c" || ids(p.queue) != "b" || p.queue[0].ID == p.hist[len(p.hist)-1].ID {
		t.Fatal(now(), ids(p.queue))
	}
	p.mode = "off"
	p.advanceLocked(true, false)
	p.advanceLocked(true, false)
	if now() != "" || p.stateLocked().Mode != "off" {
		t.Fatal(now())
	}
	if len(p.hist) > maxHistory {
		t.Fatal("history not capped")
	}
	p.cancel = nil
}

func TestFailureNotice(t *testing.T) {
	fail := &ncm.Error{Code: "vip_required", Message: "需要网易云会员，播不了"}
	m := &Manager{testStream: func(ctx context.Context, tr Track, _ func()) error {
		if tr.Ref == "bad" {
			return fail
		}
		<-ctx.Done()
		return nil
	}}
	p := &Player{m: m, name: "ch_test"}
	p.queue = []Track{{ID: newID(), Kind: KindNCM, Ref: "bad", Title: "晴天"}, {ID: newID(), Kind: KindNCM, Ref: "ok", Title: "稻香"}}
	p.mu.Lock()
	p.nextLocked()
	p.mu.Unlock()
	deadline := time.Now().Add(2 * time.Second)
	for {
		p.mu.Lock()
		s := p.stateLocked()
		p.mu.Unlock()
		if s.Now != nil && s.Now.Ref == "ok" {
			if s.Notice == nil || s.Notice.Text != "《晴天》需要网易云会员，播不了，已跳过" {
				t.Fatalf("notice %+v", s.Notice)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("bot stuck on failed track")
		}
		time.Sleep(5 * time.Millisecond)
	}
	p.close()
}

// fakeNCM 是假的网易云接口，只认几首歌和两个歌单。
func fakeNCM(t *testing.T) *ncm.Client {
	songs := map[string]string{
		"1": `{"id":1,"name":"晴天","ar":[{"name":"周杰伦"}],"al":{"name":"叶惠美","picUrl":"https://p1.music.126.net/a.jpg"},"dt":269000,"fee":1}`,
		"2": `{"id":2,"name":"稻香","ar":[{"name":"周杰伦"}],"al":{"name":"魔杰座"},"dt":223000,"fee":8}`,
		"3": `{"id":3,"name":"七里香","ar":[{"name":"周杰伦"}],"al":{"name":"七里香"},"dt":299000,"fee":8}`,
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		path, text, ok := ncm.DecryptEAPI(r.PostForm.Get("params"))
		if !ok {
			w.Write([]byte(`{"code":200}`)) // weapi（匿名注册）
			return
		}
		var data map[string]any
		_ = json.Unmarshal([]byte(text), &data)
		switch path {
		case "/api/v3/song/detail":
			var want []map[string]any
			_ = json.Unmarshal([]byte(data["c"].(string)), &want)
			var out []string
			for _, x := range want {
				if s, ok := songs[jsonNum(x["id"])]; ok {
					out = append(out, s)
				}
			}
			w.Write([]byte(`{"code":200,"songs":[` + strings.Join(out, ",") + `],"privileges":[]}`))
		case "/api/song/enhance/player/url/v1":
			var items []string
			for _, id := range strings.Split(strings.Trim(data["ids"].(string), "[]"), ",") {
				switch id {
				case "1":
					items = append(items, `{"id":1,"url":null,"code":200,"fee":1,"payed":0}`)
				case "2", "3":
					items = append(items, `{"id":`+id+`,"url":"http://m701.music.126.net/`+id+`.mp3","code":200,"fee":8}`)
				default:
					items = append(items, `{"id":`+id+`,"url":null,"code":404}`)
				}
			}
			w.Write([]byte(`{"code":200,"data":[` + strings.Join(items, ",") + `]}`))
		case "/api/v6/playlist/detail":
			switch data["id"] {
			case "10":
				w.Write([]byte(`{"code":200,"playlist":{"name":"跑步","trackIds":[{"id":1},{"id":2},{"id":404},{"id":3}]}}`))
			default:
				w.Write([]byte(`{"code":200,"playlist":{"name":"全付费","trackIds":[{"id":1}]}}`))
			}
		default:
			w.Write([]byte(`{"code":200}`))
		}
	}))
	t.Cleanup(ts.Close)
	return &ncm.Client{HTTP: ts.Client(), Web: ts.URL, EAPI: ts.URL, Quality: "standard"}
}

func jsonNum(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestResolveNCM(t *testing.T) {
	m := &Manager{NCM: fakeNCM(t)}
	ctx := context.Background()

	ts, note, err := m.resolve(ctx, Command{Kind: KindNCM, Ref: "2", By: "kiwi"}, 50)
	if err != nil || len(ts) != 1 || ts[0].Title != "稻香" || ts[0].Artist != "周杰伦" || ts[0].DurMs != 223000 || ts[0].By != "kiwi" || note != "" {
		t.Fatalf("%+v %q %v", ts, note, err)
	}
	// 粘贴的网易云链接即使按直链提交也走网易云
	ts, _, err = m.resolve(ctx, Command{Kind: KindURL, Ref: "分享 https://music.163.com/#/song?id=3 （来自@网易云音乐）"}, 50)
	if err != nil || len(ts) != 1 || ts[0].Kind != KindNCM || ts[0].Ref != "3" {
		t.Fatalf("%+v %v", ts, err)
	}

	var ue *UserError
	_, _, err = m.resolve(ctx, Command{Kind: KindNCM, Ref: "1"}, 50)
	if !errors.As(err, &ue) || ue.Status != 422 || ue.Message != "《晴天》需要网易云会员，播不了" {
		t.Fatalf("vip: %v", err)
	}
	_, _, err = m.resolve(ctx, Command{Kind: KindNCM, Ref: "99"}, 50)
	if !errors.As(err, &ue) || ue.Status != 404 {
		t.Fatalf("missing: %v", err)
	}
	_, _, err = m.resolve(ctx, Command{Kind: KindNCM, Ref: "https://music.163.com/#/album?id=1"}, 50)
	if !errors.As(err, &ue) || ue.Code != "bad_url" {
		t.Fatalf("album: %v", err)
	}

	ts, note, err = m.resolve(ctx, Command{Kind: KindNCM, Ref: "https://music.163.com/playlist?id=10"}, 50)
	if err != nil || ids(ts) != "2,3" || note != "已加入歌单《跑步》的 2 首，跳过 2 首播不了的" {
		t.Fatalf("%v %q %v", ids(ts), note, err)
	}
	ts, note, err = m.resolve(ctx, Command{Kind: KindNCM, Ref: "https://music.163.com/playlist?id=10"}, 1)
	if err != nil || ids(ts) != "2" || !strings.HasSuffix(note, "（队列最多 50 首）") {
		t.Fatalf("%v %q %v", ids(ts), note, err)
	}
	_, _, err = m.resolve(ctx, Command{Kind: KindNCM, Ref: "https://music.163.com/playlist?id=11"}, 50)
	if !errors.As(err, &ue) || ue.Code != "ncm_unplayable" {
		t.Fatalf("all vip: %v", err)
	}

	off := &Manager{}
	if _, _, err := off.resolve(ctx, Command{Kind: KindNCM, Ref: "2"}, 50); !errors.Is(err, errNCMOff) {
		t.Fatalf("disabled: %v", err)
	}
}

// TestLiveNCMStream 连真实网易云：取一首能播的歌，走和播放时一样的下载 + ffmpeg 转码，
// 读出 2 秒以上的 Opus 包。默认跳过：LUMO_NCM_LIVE=1 go test -run TestLiveNCMStream ./internal/dj/
func TestLiveNCMStream(t *testing.T) {
	if os.Getenv("LUMO_NCM_LIVE") == "" {
		t.Skip("set LUMO_NCM_LIVE=1 to call the real NetEase API")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	m := &Manager{NCM: &ncm.Client{HTTP: PublicClient(10 * time.Second), Quality: "exhigh"}}
	songs, err := m.NCM.Search(ctx, "周杰伦", 20)
	if err != nil {
		t.Fatal(err)
	}
	var pick ncm.Song
	for _, s := range songs {
		if s.Tag == "" {
			pick = s
			break
		}
	}
	ts, _, err := m.resolve(ctx, Command{Kind: KindNCM, Ref: pick.ID, By: "test"}, 50)
	if err != nil {
		t.Fatalf("resolve %s: %v", pick.Name, err)
	}
	u, err := m.NCM.URL(ctx, ts[0].Ref)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, envOr("FFMPEG", "ffmpeg"), Input{URL: u}, 30_000)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ogg, _, err := oggreader.NewOggReader(s)
	if err != nil {
		t.Fatal(err)
	}
	var total time.Duration
	for total < 2*time.Second {
		pkt, err := ogg.ReadPacket()
		if err != nil {
			t.Fatalf("after %v: %v", total, err)
		}
		if !bytes.HasPrefix(pkt, opusTags) {
			total += opusDuration(pkt)
		}
	}
	t.Logf("streamed %v of 《%s》 (%s, %d ms) from 30 s", total, ts[0].Title, ts[0].Artist, ts[0].DurMs)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
