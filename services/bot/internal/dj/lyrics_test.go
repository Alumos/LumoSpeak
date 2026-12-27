package dj

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"lumospeak/bot/internal/ncm"
)

func TestLyrics(t *testing.T) {
	var calls atomic.Int32
	var broken atomic.Bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		if broken.Load() {
			w.Write([]byte(`{"code":500}`))
			return
		}
		w.Write([]byte(`{"code":200,"lrc":{"lyric":"[00:01.00]a"}}`))
	}))
	defer ts.Close()
	m := &Manager{NCM: &ncm.Client{HTTP: ts.Client(), Web: ts.URL, EAPI: ts.URL}}
	p := &Player{m: m, name: "ch_test"}
	m.players = map[string]*Player{p.name: p}
	play := func(tr *Track) {
		p.mu.Lock()
		p.now = tr
		p.mu.Unlock()
	}
	ctx := context.Background()
	empty := func(room, id string) {
		t.Helper()
		if l, err := m.Lyrics(ctx, room); err != nil || l.ID != id || l.Lines == nil || len(l.Lines) != 0 {
			t.Fatalf("%+v %v", l, err)
		}
	}
	empty("ch_none", "") // Bot 不在
	empty(p.name, "")    // 没在播
	play(&Track{ID: "q0", Kind: KindLib, Ref: "a.mp3"})
	empty(p.name, "q0") // 本地曲库
	if calls.Load() != 0 {
		t.Fatal("不该请求网易云")
	}

	broken.Store(true)
	play(&Track{ID: "q1", Kind: KindNCM, Ref: "1"})
	if _, err := m.Lyrics(ctx, p.name); err == nil {
		t.Fatal("取歌词失败应返回错误")
	}
	broken.Store(false) // 失败不缓存；之后全房间同时来取只请求一次
	calls.Store(0)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if l, err := m.Lyrics(ctx, p.name); err != nil || l.ID != "q1" || len(l.Lines) != 1 {
				t.Errorf("%+v %v", l, err)
			}
		})
	}
	wg.Wait()
	play(&Track{ID: "q2", Kind: KindNCM, Ref: "1"}) // 同一首歌再点一次：用缓存，但 ID 是新的
	if l, err := m.Lyrics(ctx, p.name); err != nil || l.ID != "q2" || calls.Load() != 1 {
		t.Fatalf("%+v %v，请求了 %d 次", l, err, calls.Load())
	}
}
