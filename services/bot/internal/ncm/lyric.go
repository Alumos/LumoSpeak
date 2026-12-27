package ncm

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// LyricLine 是一行歌词；T 是毫秒，没有时间轴时为 0。
type LyricLine struct {
	T    int64  `json:"t"`
	Text string `json:"text"`
	Tr   string `json:"tr,omitempty"` // 翻译
}

// Lyric 是一首歌的歌词；Lines 为空表示没有歌词或纯音乐。
type Lyric struct {
	Synced bool        `json:"synced"` // 有时间轴
	Lines  []LyricLine `json:"lines"`
}

var (
	lrcTime   = regexp.MustCompile(`^\s*\[(\d{1,3}):(\d{1,2})(?:[.:](\d{1,3}))?\]`)
	lrcOffset = regexp.MustCompile(`(?mi)^\s*\[offset:\s*([+-]?\d{1,7})\s*\]`)
	lrcMeta   = regexp.MustCompile(`^\s*\[[A-Za-z]+:.*\]\s*$`) // [by:…]、[ti:…]
)

// parseLRC 解析 LRC：一行可以带多个时间戳；offset 为正表示歌词提前。
// 一个时间戳都没有时按原顺序返回纯文本，synced=false。
// 网易云把制作人员写成 {"t":0,"c":[…]} 这样的 JSON 行，不是歌词，跳过。
func parseLRC(raw string) (lines []LyricLine, synced bool) {
	var offset int64
	if m := lrcOffset.FindStringSubmatch(raw); m != nil {
		offset, _ = strconv.ParseInt(m[1], 10, 64)
	}
	var plain []LyricLine
	for _, l := range strings.Split(raw, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), `{"`) || lrcMeta.MatchString(l) {
			continue
		}
		var at []int64
		for m := lrcTime.FindStringSubmatch(l); m != nil; m = lrcTime.FindStringSubmatch(l) {
			minute, _ := strconv.ParseInt(m[1], 10, 64)
			sec, _ := strconv.ParseInt(m[2], 10, 64)
			frac, _ := strconv.ParseInt((m[3] + "000")[:3], 10, 64) // .5 → 500，.05 → 50
			at = append(at, max(0, (minute*60+sec)*1000+frac-offset))
			l = l[len(m[0]):]
		}
		synced = synced || len(at) > 0
		text := strings.TrimSpace(l)
		if text == "" {
			continue
		}
		if len(at) == 0 {
			plain = append(plain, LyricLine{Text: text})
		}
		for _, t := range at {
			lines = append(lines, LyricLine{T: t, Text: text})
		}
	}
	if !synced {
		return plain, false
	}
	slices.SortStableFunc(lines, func(a, b LyricLine) int { return cmp.Compare(a.T, b.T) })
	return lines, true
}

// buildLyric 合并原文和翻译：翻译按时间戳对应，对不上的行就没有翻译。
func buildLyric(lrc, tlyric string) Lyric {
	lines, synced := parseLRC(lrc)
	if len(lines) == 0 || (len(lines) == 1 && (strings.Contains(lines[0].Text, "纯音乐") || lines[0].Text == "暂无歌词")) {
		return Lyric{Lines: []LyricLine{}}
	}
	if tr, ok := parseLRC(tlyric); ok && synced {
		byTime := map[int64]string{}
		for _, l := range tr {
			byTime[l.T] = l.Text
		}
		for i := range lines {
			if s := byTime[lines[i].T]; s != lines[i].Text {
				lines[i].Tr = s
			}
		}
	}
	return Lyric{Synced: synced, Lines: lines}
}

// Lyric 取一首歌的歌词和翻译，不需要登录。
func (c *Client) Lyric(ctx context.Context, id string) (Lyric, error) {
	type text struct {
		Lyric string `json:"lyric"`
	}
	var res struct {
		PureMusic   bool `json:"pureMusic"`
		NoLyric     bool `json:"nolyric"`
		Uncollected bool `json:"uncollected"`
		LRC         text `json:"lrc"`
		TLyric      text `json:"tlyric"`
	}
	code, err := c.do(ctx, "eapi", "/api/song/lyric/v1", map[string]any{
		"id": id, "cp": false, "tv": 0, "lv": 0, "rv": 0, "kv": 0, "yt": 0, "ytv": 0, "yrv": 0,
	}, &res)
	if err != nil {
		return Lyric{}, err
	}
	if code != 200 {
		return Lyric{}, errUpstream
	}
	if res.PureMusic || res.NoLyric || res.Uncollected {
		return Lyric{Lines: []LyricLine{}}, nil
	}
	return buildLyric(res.LRC.Lyric, res.TLyric.Lyric), nil
}
