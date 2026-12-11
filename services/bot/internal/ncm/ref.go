package ncm

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// Ref 是从链接里认出的网易云资源。
type Ref struct {
	Kind  string // song | playlist | short（163cn.tv 短链，需要跟一跳）
	ID    string
	Short string
}

var (
	ErrNotNCM      = errors.New("不是网易云链接")
	ErrUnsupported = errors.New("暂时只支持网易云的单曲和歌单链接")
	linkRe         = regexp.MustCompile(`https?://[^\s<>"'()（）\[\]，。]+`)
	idQueryRe      = regexp.MustCompile(`[?&]id=(\d{1,20})`)
	songPathRe     = regexp.MustCompile(`/song/(\d{1,20})`)
	playlistPathRe = regexp.MustCompile(`/playlist/(\d{1,20})`)
	shortPathRe    = regexp.MustCompile(`^/[0-9A-Za-z]{1,32}/?$`)
)

func isNCMHost(h string) bool {
	h = strings.ToLower(h)
	return h == "music.163.com" || strings.HasSuffix(h, ".music.163.com")
}

func isShortHost(h string) bool {
	h = strings.ToLower(h)
	return h == "163cn.tv" || h == "163cn.link"
}

// FindLink 从一段文字（可能是 App 的分享文案）里取出第一个链接。
func FindLink(text string) string {
	return linkRe.FindString(text)
}

// IsLink 判断这段文字里是否有网易云链接或短链。
func IsLink(text string) bool {
	u, err := url.Parse(FindLink(text))
	return err == nil && (isNCMHost(u.Hostname()) || isShortHost(u.Hostname()))
}

// ParseRef 认出歌曲或歌单链接。支持 music.163.com/song?id=、/#/song?id=、/song/123、
// y.music.163.com/m/song?id=、/#/my/m/music/playlist?id= 以及分享文案里的这些链接。
func ParseRef(text string) (Ref, error) {
	link := FindLink(text)
	u, err := url.Parse(link)
	if link == "" || err != nil {
		return Ref{}, ErrNotNCM
	}
	host := u.Hostname()
	if isShortHost(host) {
		if (u.Scheme != "https" && u.Scheme != "http") || !shortPathRe.MatchString(u.Path) {
			return Ref{}, ErrNotNCM
		}
		return Ref{Kind: "short", Short: "https://" + strings.ToLower(host) + strings.TrimSuffix(u.Path, "/")}, nil
	}
	if !isNCMHost(host) {
		return Ref{}, ErrNotNCM
	}
	// 网页版把路由放在 # 后面：/#/song?id=1
	s := u.EscapedPath() + "?" + u.RawQuery + "#" + u.Fragment
	route := u.Path + u.Fragment
	if i := strings.IndexByte(route, '?'); i >= 0 {
		route = route[:i]
	}
	var kind string
	switch {
	case strings.Contains(route, "playlist"):
		kind = "playlist"
	case strings.Contains(route, "song"):
		kind = "song"
	default: // 专辑、歌手、电台、MV 等
		return Ref{}, ErrUnsupported
	}
	id := ""
	if m := idQueryRe.FindStringSubmatch(strings.ReplaceAll(s, "#", "&")); m != nil {
		id = m[1]
	} else if m := songPathRe.FindStringSubmatch(route); kind == "song" && m != nil {
		id = m[1]
	} else if m := playlistPathRe.FindStringSubmatch(route); kind == "playlist" && m != nil {
		id = m[1]
	}
	if id == "" {
		return Ref{}, ErrUnsupported
	}
	return Ref{Kind: kind, ID: id}, nil
}

// setCookieAttrs 是只属于 Set-Cookie 行、不属于 Cookie 头的属性名。
var setCookieAttrs = map[string]bool{
	"max-age": true, "expires": true, "path": true, "domain": true, "secure": true, "httponly": true,
	"samesite": true, "priority": true, "partitioned": true, "version": true, "comment": true,
	"size": true, "sameparty": true,
}

var (
	tokenRe      = regexp.MustCompile("^[!#$%&'*+\\-.^_`|~0-9A-Za-z]+$")
	cookieHeadRe = regexp.MustCompile(`(?im)^[ \t]*(?:set-)?cookie[ \t]*:[ \t]*`)
)

// ParseCookie 把粘贴来的 Cookie 或整段 Set-Cookie 头整理成键值对：
// 去掉 Max-Age/Expires/Path 等属性、空值、换行，同名保留最后一个。
func ParseCookie(raw string) map[string]string {
	out := map[string]string{}
	text := cookieHeadRe.ReplaceAllString(strings.TrimSpace(raw), ";")
	for _, frag := range strings.Split(text, ";") {
		eq := strings.IndexByte(frag, '=')
		if eq <= 0 {
			continue
		}
		name := strings.TrimSpace(frag[:eq])
		value := strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "").Replace(frag[eq+1:]))
		if name == "" || value == "" || !tokenRe.MatchString(name) || setCookieAttrs[strings.ToLower(name)] {
			continue
		}
		out[name] = value
	}
	return out
}
