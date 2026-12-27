package dj

import (
	"context"
	"sync"
	"time"

	"lumospeak/bot/internal/ncm"
)

const lyricCache = 100 // 最多缓存多少首歌的歌词

// Lyrics 是当前曲目的歌词。ID 是队列条目 ID，客户端据此丢掉切歌前的旧结果。
type Lyrics struct {
	ID string `json:"id"`
	ncm.Lyric
}

type lyricEntry struct {
	once sync.Once
	val  ncm.Lyric
	err  error
}

// Lyrics 返回房间当前曲目的歌词；没在播或不是网易云的歌时 Lines 为空。
// 切歌时全房间会同时来取，同一首歌只向网易云请求一次；失败不缓存。
func (m *Manager) Lyrics(ctx context.Context, room string) (Lyrics, error) {
	out := Lyrics{Lyric: ncm.Lyric{Lines: []ncm.LyricLine{}}}
	p := m.get(room)
	if p == nil {
		return out, nil
	}
	p.mu.Lock()
	now := p.now
	p.mu.Unlock()
	if now == nil {
		return out, nil
	}
	out.ID = now.ID
	if now.Kind != KindNCM || m.NCM == nil {
		return out, nil
	}

	m.lyricMu.Lock()
	e := m.lyrics[now.Ref]
	if e == nil {
		if m.lyrics == nil || len(m.lyrics) >= lyricCache {
			m.lyrics = map[string]*lyricEntry{}
		}
		e = &lyricEntry{}
		m.lyrics[now.Ref] = e
	}
	m.lyricMu.Unlock()
	e.once.Do(func() {
		// 第一个人中途离开不能连累其他等结果的人
		lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		e.val, e.err = m.NCM.Lyric(lctx, now.Ref)
	})
	if e.err != nil {
		m.lyricMu.Lock()
		if m.lyrics[now.Ref] == e {
			delete(m.lyrics, now.Ref)
		}
		m.lyricMu.Unlock()
		return out, e.err
	}
	out.Lyric = e.val
	return out, nil
}
