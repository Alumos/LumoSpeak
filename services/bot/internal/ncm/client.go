package ncm

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	webBase  = "https://music.163.com"
	eapiBase = "https://interfacepc.music.163.com"

	uaDesktop = "Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 (KHTML, like Gecko) Safari/537.36 Chrome/91.0.4472.164 NeteaseMusicDesktop/3.1.29.205117"
	uaWeb     = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36 Edg/124.0.0.0"

	riskCode = -460
)

// Levels 是网易云的音质档位，从低到高。
var Levels = []string{"standard", "higher", "exhigh", "lossless", "hires", "jymaster"}

// Error 是可以直接展示给用户的失败原因。
type Error struct {
	Code    string // risk_control | vip_required | no_copyright | quality_denied | not_found | private | need_verify | upstream
	Message string
}

func (e *Error) Error() string { return e.Message }

var (
	errRisk     = &Error{"risk_control", "网易云暂时拒绝了请求（风控），过一会儿再试"}
	errUpstream = &Error{"upstream", "网易云暂时连不上，稍后再试"}
)

// Song 是一首网易云歌曲。
type Song struct {
	ID     string `json:"id"`
	Name   string `json:"title"`
	Artist string `json:"artist"`
	Album  string `json:"album,omitempty"`
	Cover  string `json:"cover,omitempty"`
	DurMs  int64  `json:"dur_ms"`
	Tag    string `json:"tag,omitempty"` // VIP | 付费 | 无版权：多半播不了，点歌时以真实结果为准
}

// Account 是扫码登录的账号。
type Account struct {
	LoggedIn bool   `json:"logged_in"`
	Nickname string `json:"nickname,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
	VIP      bool   `json:"vip"`
}

// Client 是网易云客户端，可并发使用。
type Client struct {
	HTTP    *http.Client // 必填：生产环境用拦截内网地址的客户端
	Quality string       // 首选音质，默认 exhigh
	Web     string       // 测试时替换
	EAPI    string

	mu     sync.Mutex
	cookie map[string]string // 设备字段 + 登录 Cookie
	nmtid  string            // 服务端在第一次 eapi 响应里下发
}

func (c *Client) web() string {
	if c.Web != "" {
		return c.Web
	}
	return webBase
}

func (c *Client) eapiHost() string {
	if c.EAPI != "" {
		return c.EAPI
	}
	return eapiBase
}

func randHex(n int, upper bool) string {
	b := make([]byte, (n+1)/2)
	_, _ = rand.Read(b)
	s := hex.EncodeToString(b)[:n]
	if upper {
		return strings.ToUpper(s)
	}
	return s
}

func randLower(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = 'a' + b[i]%26
	}
	return string(b)
}

// deviceLocked 补齐设备字段（PC 客户端身份）。登录后这些字段随 Cookie 一起保存，重启后设备不变。
func (c *Client) deviceLocked() {
	if c.cookie == nil {
		c.cookie = map[string]string{}
	}
	now := strconv.FormatInt(time.Now().UnixMilli(), 10)
	nuid := randHex(32, false)
	def := map[string]string{
		"deviceId":   randHex(52, true),
		"os":         "pc",
		"appver":     "3.1.17.204416",
		"osver":      "Microsoft-Windows-10-Professional-build-19045-64bit",
		"channel":    "netease",
		"_ntes_nuid": nuid,
		"_ntes_nnid": nuid + "," + now,
		"WNMCID":     randLower(6) + "." + now + ".01.0",
		"WEVNSM":     "1.0.0",
	}
	for k, v := range def {
		if c.cookie[k] == "" {
			c.cookie[k] = v
		}
	}
}

// SetCookie 换成新的登录 Cookie（可以是整段 Set-Cookie 头），空串表示退出登录。
func (c *Client) SetCookie(raw string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cookie = ParseCookie(raw)
	c.deviceLocked()
}

// LoggedIn 表示配置了账号 Cookie。
func (c *Client) LoggedIn() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cookie["MUSIC_U"] != ""
}

func cookieString(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + "=" + m[k]
	}
	return strings.Join(parts, "; ")
}

func encodeCookie(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, url.QueryEscape(k)+"="+url.QueryEscape(m[k]))
	}
	return strings.Join(parts, "; ")
}

func (c *Client) snapshot() map[string]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cookie == nil {
		c.deviceLocked()
	}
	m := make(map[string]string, len(c.cookie)+3)
	for k, v := range c.cookie {
		m[k] = v
	}
	m["__remember_me"] = "true"
	m["ntes_kaola_ad"] = "1"
	if m["NMTID"] == "" {
		if c.nmtid != "" {
			m["NMTID"] = c.nmtid
		} else {
			m["NMTID"] = "00O" + randHex(38, false)
		}
	}
	return m
}

type reply struct {
	body    []byte
	cookies []*http.Cookie
	code    int
}

// call 发一个请求。crypto 是 eapi 或 weapi，path 是 /api/... 形式。
func (c *Client) call(ctx context.Context, crypto, path string, data map[string]any) (reply, error) {
	ck := c.snapshot()
	headers := http.Header{}
	var endpoint string
	form := url.Values{}
	switch crypto {
	case "weapi":
		data["csrf_token"] = ck["__csrf"]
		text, _ := json.Marshal(data)
		params, key := weapi(text, randomKey())
		form.Set("params", params)
		form.Set("encSecKey", key)
		endpoint = c.web() + "/weapi/" + strings.TrimPrefix(path, "/api/")
		headers.Set("Referer", c.web())
		headers.Set("User-Agent", uaWeb)
		headers.Set("Cookie", encodeCookie(ck))
	default:
		h := map[string]string{
			"osver": ck["osver"], "deviceId": ck["deviceId"], "os": ck["os"], "appver": ck["appver"],
			"versioncode": "140", "mobilename": "", "buildver": strconv.FormatInt(time.Now().Unix(), 10),
			"resolution": "1920x1080", "__csrf": ck["__csrf"], "channel": ck["channel"],
			"requestId": fmt.Sprintf("%d_%04d", time.Now().UnixMilli(), time.Now().Nanosecond()%1000),
			"NMTID":     ck["NMTID"],
		}
		if ck["MUSIC_U"] != "" {
			h["MUSIC_U"] = ck["MUSIC_U"]
		}
		data["header"] = h
		data["e_r"] = false
		text, _ := json.Marshal(data)
		form.Set("params", eapi(path, text))
		endpoint = c.eapiHost() + "/eapi/" + strings.TrimPrefix(path, "/api/")
		headers.Set("User-Agent", uaDesktop)
		headers.Set("Cookie", encodeCookie(h))
	}
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return reply{}, err
	}
	req.Header = headers
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return reply{}, errUpstream
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return reply{}, errUpstream
	}
	r := reply{body: body, cookies: resp.Cookies(), code: resp.StatusCode}
	var env struct {
		Code json.RawMessage `json:"code"`
	}
	coded := false
	if json.Unmarshal(body, &env) == nil && len(env.Code) > 0 {
		if n, err := strconv.Atoi(strings.Trim(string(env.Code), `"`)); err == nil {
			r.code, coded = n, true
		}
	}
	if crypto == "eapi" {
		c.mu.Lock()
		if c.nmtid == "" {
			for _, k := range r.cookies {
				if k.Name == "NMTID" && k.Value != "" {
					c.nmtid = k.Value
				}
			}
		}
		c.mu.Unlock()
	}
	switch {
	case r.code == riskCode: // 风控：HTTP 400 + code -460
		return r, errRisk
	case !coded && resp.StatusCode != http.StatusOK:
		return r, errUpstream
	}
	return r, nil
}

func (c *Client) do(ctx context.Context, crypto, path string, data map[string]any, out any) (int, error) {
	r, err := c.call(ctx, crypto, path, data)
	if err != nil {
		return r.code, err
	}
	if out != nil && json.Unmarshal(r.body, out) != nil {
		return r.code, errUpstream
	}
	return r.code, nil
}

// ---- 歌曲字段映射（来自 teamspeak-music-bot netease.ts 的 mapNeteaseSongs） ----

type rawSong struct {
	ID   json.Number `json:"id"`
	Name string      `json:"name"`
	Ar   []struct {
		Name string `json:"name"`
	} `json:"ar"`
	Al struct {
		Name   string `json:"name"`
		PicURL string `json:"picUrl"`
	} `json:"al"`
	Dt        int64      `json:"dt"`
	Fee       int        `json:"fee"`
	Privilege *privilege `json:"privilege"`
}

type privilege struct {
	ID  json.Number `json:"id"`
	St  int         `json:"st"`
	Pl  int         `json:"pl"`
	Fee int         `json:"fee"`
}

func https(u string) string {
	if rest, ok := strings.CutPrefix(u, "http://"); ok {
		return "https://" + rest
	}
	return u
}

func mapSong(s rawSong, p *privilege) Song {
	names := make([]string, 0, len(s.Ar))
	for _, a := range s.Ar {
		if a.Name != "" {
			names = append(names, a.Name)
		}
	}
	out := Song{ID: s.ID.String(), Name: s.Name, Artist: strings.Join(names, " / "), Album: s.Al.Name, Cover: https(s.Al.PicURL), DurMs: s.Dt}
	if p == nil {
		p = s.Privilege
	}
	if p != nil && p.Pl <= 0 {
		// fee：0 免费、1 VIP、4 购买专辑、8 免费低音质
		switch {
		case p.St < 0:
			out.Tag = "无版权"
		case s.Fee == 1:
			out.Tag = "VIP"
		case s.Fee == 4:
			out.Tag = "付费"
		default:
			out.Tag = "无版权"
		}
	}
	return out
}

// Search 按关键词搜单曲。
func (c *Client) Search(ctx context.Context, q string, limit int) ([]Song, error) {
	var res struct {
		Result struct {
			Songs []rawSong `json:"songs"`
		} `json:"result"`
	}
	code, err := c.do(ctx, "eapi", "/api/cloudsearch/pc", map[string]any{"s": q, "type": 1, "limit": limit, "offset": 0, "total": true}, &res)
	if err != nil {
		return nil, err
	}
	if code != 200 {
		return nil, errUpstream
	}
	out := make([]Song, 0, len(res.Result.Songs))
	for _, s := range res.Result.Songs {
		out = append(out, mapSong(s, nil))
	}
	return out, nil
}

// Songs 查歌曲详情，按 ids 的顺序返回查到的歌。
func (c *Client) Songs(ctx context.Context, ids []string) ([]Song, error) {
	byID := map[string]Song{}
	for start := 0; start < len(ids); start += 500 {
		chunk := ids[start:min(start+500, len(ids))]
		items := make([]string, len(chunk))
		for i, id := range chunk {
			items[i] = `{"id":` + id + `}`
		}
		var res struct {
			Songs      []rawSong   `json:"songs"`
			Privileges []privilege `json:"privileges"`
		}
		code, err := c.do(ctx, "eapi", "/api/v3/song/detail", map[string]any{"c": "[" + strings.Join(items, ",") + "]"}, &res)
		if err != nil {
			return nil, err
		}
		if code != 200 {
			return nil, errUpstream
		}
		privs := map[string]*privilege{}
		for i := range res.Privileges {
			privs[res.Privileges[i].ID.String()] = &res.Privileges[i]
		}
		for _, s := range res.Songs {
			byID[s.ID.String()] = mapSong(s, privs[s.ID.String()])
		}
	}
	out := make([]Song, 0, len(ids))
	for _, id := range ids {
		if s, ok := byID[id]; ok {
			out = append(out, s)
		}
	}
	return out, nil
}

// Playlist 返回歌单名和全部歌曲 ID。
func (c *Client) Playlist(ctx context.Context, id string) (string, []string, error) {
	var res struct {
		Playlist *struct {
			Name     string `json:"name"`
			TrackIDs []struct {
				ID json.Number `json:"id"`
			} `json:"trackIds"`
		} `json:"playlist"`
	}
	code, err := c.do(ctx, "eapi", "/api/v6/playlist/detail", map[string]any{"id": id, "n": 100000, "s": 8}, &res)
	if err != nil {
		return "", nil, err
	}
	switch {
	case code == 401 || code == 20001:
		return "", nil, &Error{"private", "这个歌单没有公开，读不到"}
	case code != 200 || res.Playlist == nil:
		return "", nil, &Error{"not_found", "找不到这个歌单"}
	}
	ids := make([]string, 0, len(res.Playlist.TrackIDs))
	for _, t := range res.Playlist.TrackIDs {
		ids = append(ids, t.ID.String())
	}
	return res.Playlist.Name, ids, nil
}

// ---- 取播放地址 ----

type urlItem struct {
	ID            json.Number     `json:"id"`
	URL           string          `json:"url"`
	Code          int             `json:"code"`
	Fee           int             `json:"fee"`
	Payed         int             `json:"payed"`
	FreeTrialInfo json.RawMessage `json:"freeTrialInfo"`
}

func hasTrial(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s != "" && s != "null"
}

// diagnose 判断有歌但没有完整地址的原因（来自 teamspeak-music-bot 的 diagnoseNeteaseMiss）。
// final=true 表示换音质也没用。
func diagnose(it *urlItem) (e *Error, final bool) {
	switch {
	case it == nil:
		return &Error{"no_copyright", "网易云没有返回这首歌，可能已下架"}, false
	case it.Code == 404:
		return &Error{"no_copyright", "无版权、已下架或地区限制，播不了"}, true
	case it.URL != "" && hasTrial(it.FreeTrialInfo):
		return &Error{"vip_required", "需要网易云会员（没登录只能试听），播不了"}, true
	case (it.Fee == 1 || it.Fee == 4) && it.Payed == 0:
		if it.Fee == 4 {
			return &Error{"vip_required", "需要购买专辑，播不了"}, true
		}
		return &Error{"vip_required", "需要网易云会员，播不了"}, true
	}
	return &Error{"quality_denied", "这个账号拿不到这首歌的播放地址"}, false
}

func (c *Client) sweep() []string {
	q := c.Quality
	i := -1
	for k, l := range Levels {
		if l == q {
			i = k
		}
	}
	if i < 0 {
		i = 2 // exhigh
	}
	out := make([]string, 0, i+1)
	for k := i; k >= 0; k-- {
		out = append(out, Levels[k])
	}
	return out
}

// URLs 取一批歌曲的播放地址：首选音质拿不到时逐级往下试（网易云不同档位的权限并不连续）。
// 拿不到的歌在 fails 里给出原因；整个请求失败（风控、网络）时返回 err。
func (c *Client) URLs(ctx context.Context, ids []string) (urls map[string]string, fails map[string]*Error, err error) {
	urls, fails = map[string]string{}, map[string]*Error{}
	pending := append([]string{}, ids...)
	for _, level := range c.sweep() {
		if len(pending) == 0 {
			break
		}
		var res struct {
			Data []urlItem `json:"data"`
		}
		code, err := c.do(ctx, "eapi", "/api/song/enhance/player/url/v1", map[string]any{
			"ids": "[" + strings.Join(pending, ",") + "]", "level": level, "encodeType": "flac",
		}, &res)
		if err != nil {
			return nil, nil, err
		}
		if code != 200 {
			return nil, nil, errUpstream
		}
		items := map[string]*urlItem{}
		for i := range res.Data {
			items[res.Data[i].ID.String()] = &res.Data[i]
		}
		var next []string
		for _, id := range pending {
			it := items[id]
			if it != nil && it.URL != "" && !hasTrial(it.FreeTrialInfo) {
				urls[id] = https(it.URL)
				delete(fails, id)
				continue
			}
			e, final := diagnose(it)
			if prev := fails[id]; prev == nil || prev.Code == "quality_denied" {
				fails[id] = e
			}
			if !final {
				next = append(next, id)
			}
		}
		pending = next
	}
	return urls, fails, nil
}

// URL 取一首歌的播放地址。
func (c *Client) URL(ctx context.Context, id string) (string, error) {
	urls, fails, err := c.URLs(ctx, []string{id})
	if err != nil {
		return "", err
	}
	if u := urls[id]; u != "" {
		return u, nil
	}
	if e := fails[id]; e != nil {
		return "", e
	}
	return "", &Error{"no_copyright", "网易云没有返回这首歌，可能已下架"}
}

// ResolveShort 跟一跳 163cn.tv 短链，返回指向的资源。
func (c *Client) ResolveShort(ctx context.Context, short string) (Ref, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", short, nil)
	if err != nil {
		return Ref{}, ErrNotNCM
	}
	req.Header.Set("User-Agent", uaWeb)
	hc := *c.HTTP
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := hc.Do(req)
	if err != nil {
		return Ref{}, errUpstream
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	if resp.StatusCode < 300 || resp.StatusCode >= 400 || loc == "" {
		return Ref{}, &Error{"not_found", "短链接已经失效"}
	}
	target, err := req.URL.Parse(loc)
	if err != nil {
		return Ref{}, ErrNotNCM
	}
	ref, err := ParseRef(target.String())
	if err != nil || ref.Kind == "short" {
		return Ref{}, ErrUnsupported
	}
	return ref, nil
}

// ---- 扫码登录 ----

// QRKey 申请一个扫码登录的 key，返回 key 和二维码内容。
func (c *Client) QRKey(ctx context.Context) (key, qrurl string, err error) {
	var res struct {
		Unikey string `json:"unikey"`
	}
	code, err := c.do(ctx, "eapi", "/api/login/qrcode/unikey", map[string]any{"type": 3}, &res)
	if err != nil {
		return "", "", err
	}
	if code != 200 || res.Unikey == "" {
		return "", "", errUpstream
	}
	return res.Unikey, c.web() + "/login?codekey=" + url.QueryEscape(res.Unikey), nil
}

// QRCheck 查询扫码状态：waiting | scanned | confirmed | expired。
// confirmed 时客户端换成新账号，并返回要保存的完整 Cookie。
func (c *Client) QRCheck(ctx context.Context, key string) (status, cookie string, err error) {
	r, err := c.call(ctx, "eapi", "/api/login/qrcode/client/login", map[string]any{"key": key, "type": 3})
	if err != nil {
		return "", "", err
	}
	switch r.code {
	case 801:
		return "waiting", "", nil
	case 802:
		return "scanned", "", nil
	case 800:
		return "expired", "", nil
	case 8821:
		return "", "", &Error{"need_verify", "网易云要求额外验证，稍后重新扫码"}
	case 803:
	default:
		return "", "", errUpstream
	}
	c.mu.Lock()
	next := map[string]string{}
	for k, v := range c.cookie {
		next[k] = v
	}
	for _, k := range r.cookies {
		if k.Value != "" && tokenRe.MatchString(k.Name) {
			next[k.Name] = k.Value
		}
	}
	if next["MUSIC_U"] == "" {
		c.mu.Unlock()
		return "", "", errUpstream
	}
	c.cookie = next
	cookie = cookieString(next)
	c.mu.Unlock()
	return "confirmed", cookie, nil
}

// Account 查当前账号。
func (c *Client) Account(ctx context.Context) (Account, error) {
	if !c.LoggedIn() {
		return Account{}, nil
	}
	var res struct {
		Account *struct {
			VIPType int `json:"vipType"`
		} `json:"account"`
		Profile *struct {
			Nickname  string `json:"nickname"`
			AvatarURL string `json:"avatarUrl"`
		} `json:"profile"`
	}
	if _, err := c.do(ctx, "weapi", "/api/w/nuser/account/get", map[string]any{}, &res); err != nil {
		return Account{}, err
	}
	if res.Profile == nil {
		return Account{}, nil // Cookie 失效
	}
	a := Account{LoggedIn: true, Nickname: res.Profile.Nickname, Avatar: https(res.Profile.AvatarURL)}
	if res.Account != nil {
		a.VIP = res.Account.VIPType > 0
	}
	return a, nil
}

// IsUserError 判断是不是可以直接给用户看的错误。
func IsUserError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}
