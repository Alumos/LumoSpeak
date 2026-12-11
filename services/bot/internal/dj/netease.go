package dj

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"lumospeak/bot/internal/ncm"
)

const playlistScan = 100 // 歌单最多检查前多少首能不能播

var errNCMOff = &UserError{503, "ncm_disabled", "这台服务器没有开启网易云点歌"}

func isDigits(s string) bool {
	if s == "" || len(s) > 20 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ncmError 把网易云的失败原因换成带状态码的用户错误；prefix 是歌名之类的前缀。
func ncmError(err error, prefix string) error {
	e, ok := ncm.IsUserError(err)
	if !ok {
		return err
	}
	status := http.StatusUnprocessableEntity
	switch e.Code {
	case "risk_control", "upstream":
		status, prefix = http.StatusServiceUnavailable, ""
	case "not_found":
		status = http.StatusNotFound
	case "private":
		status = http.StatusForbidden
	}
	return &UserError{status, "ncm_" + e.Code, prefix + e.Message}
}

func ncmTrack(s ncm.Song, by string) Track {
	return Track{ID: newID(), Kind: KindNCM, Ref: s.ID, Title: s.Name, Artist: s.Artist, Cover: s.Cover, By: by, DurMs: s.DurMs}
}

// resolveNCM 处理网易云点歌：ref 是歌曲 ID、歌曲/歌单链接、163cn.tv 短链或 App 分享文案。
// 点歌时就先确认能不能播，播不了直接告诉点歌人原因。
func (m *Manager) resolveNCM(ctx context.Context, c Command, room int) ([]Track, string, error) {
	if m.NCM == nil {
		return nil, "", errNCMOff
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	raw := strings.TrimSpace(c.Ref)
	ref := ncm.Ref{Kind: "song", ID: raw}
	if !isDigits(raw) {
		var err error
		if ref, err = ncm.ParseRef(raw); err != nil {
			return nil, "", &UserError{400, "bad_url", err.Error()}
		}
		if ref.Kind == "short" {
			if ref, err = m.NCM.ResolveShort(ctx, ref.Short); err != nil {
				if e, ok := ncm.IsUserError(err); ok {
					return nil, "", ncmError(e, "")
				}
				return nil, "", &UserError{400, "bad_url", err.Error()}
			}
		}
	}

	if ref.Kind == "song" {
		songs, err := m.NCM.Songs(ctx, []string{ref.ID})
		if err != nil {
			return nil, "", ncmError(err, "")
		}
		if len(songs) == 0 {
			return nil, "", &UserError{404, "ncm_not_found", "网易云上找不到这首歌"}
		}
		if _, err := m.NCM.URL(ctx, ref.ID); err != nil {
			return nil, "", ncmError(err, "《"+songs[0].Name+"》")
		}
		return []Track{ncmTrack(songs[0], c.By)}, "", nil
	}

	name, ids, err := m.NCM.Playlist(ctx, ref.ID)
	if err != nil {
		return nil, "", ncmError(err, "")
	}
	if len(ids) == 0 {
		return nil, "", &UserError{422, "ncm_empty", "歌单《" + name + "》是空的"}
	}
	scan := ids[:min(len(ids), playlistScan)]
	urls, _, err := m.NCM.URLs(ctx, scan)
	if err != nil {
		return nil, "", ncmError(err, "")
	}
	var keep []string
	skipped, full := 0, false
	for _, id := range scan {
		switch {
		case urls[id] == "":
			skipped++
		case len(keep) < room:
			keep = append(keep, id)
		default:
			full = true
		}
	}
	if len(keep) == 0 {
		return nil, "", &UserError{422, "ncm_unplayable", "歌单《" + name + "》前面的歌都播不了（需要会员、已下架或地区限制）"}
	}
	songs, err := m.NCM.Songs(ctx, keep)
	if err != nil {
		return nil, "", ncmError(err, "")
	}
	ts := make([]Track, 0, len(songs))
	for _, s := range songs {
		ts = append(ts, ncmTrack(s, c.By))
	}
	note := fmt.Sprintf("已加入歌单《%s》的 %d 首", name, len(ts))
	if skipped > 0 {
		note += fmt.Sprintf("，跳过 %d 首播不了的", skipped)
	}
	if full {
		note += "（队列最多 50 首）"
	} else if len(ids) > len(scan) {
		note += fmt.Sprintf("（只取了前 %d 首）", len(scan))
	}
	return ts, note, nil
}
