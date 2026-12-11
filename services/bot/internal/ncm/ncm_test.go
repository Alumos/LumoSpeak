package ncm

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestEapiRoundTrip(t *testing.T) {
	text := `{"ids":"[186016]","level":"exhigh"}`
	p := eapi("/api/song/enhance/player/url/v1", []byte(text))
	if p != strings.ToUpper(p) || len(p)%32 != 0 {
		t.Fatalf("params not upper hex blocks: %q", p)
	}
	path, got, ok := DecryptEAPI(p)
	if !ok || path != "/api/song/enhance/player/url/v1" || got != text {
		t.Fatalf("%v %q %q", ok, path, got)
	}
}

func cbcDecrypt(t *testing.T, b64, key string) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := aes.NewCipher([]byte(key))
	out := make([]byte, len(raw))
	cipher.NewCBCDecrypter(block, []byte(weapiIV)).CryptBlocks(out, raw)
	return string(unpkcs7(out))
}

func TestWeapi(t *testing.T) {
	secret := "abcdefghijklmnop"
	params, enc := weapi([]byte(`{"s":"晴天"}`), secret)
	if got := cbcDecrypt(t, cbcDecrypt(t, params, secret), weapiPreset); got != `{"s":"晴天"}` {
		t.Fatalf("weapi params decode %q", got)
	}
	if len(enc) != 256 {
		t.Fatalf("encSecKey length %d", len(enc))
	}
	// 教科书 RSA：密文就是倒序密钥的 e 次方模 n
	want := new(big.Int).Exp(new(big.Int).SetBytes([]byte("ponmlkjihgfedcba")), big.NewInt(65537), weapiPub.N)
	if got, _ := new(big.Int).SetString(enc, 16); got.Cmp(want) != 0 {
		t.Fatal("encSecKey mismatch")
	}
	if k := randomKey(); len(k) != 16 || strings.Trim(k, base62) != "" {
		t.Fatalf("random key %q", k)
	}
}

func TestParseRef(t *testing.T) {
	ok := map[string]Ref{
		"https://music.163.com/song?id=186016&userid=1":                 {Kind: "song", ID: "186016"},
		"https://music.163.com/#/song?id=186016":                        {Kind: "song", ID: "186016"},
		"http://music.163.com/song/186016/?userid=9":                    {Kind: "song", ID: "186016"},
		"https://y.music.163.com/m/song?id=186016&uct2=x":               {Kind: "song", ID: "186016"},
		"分享周杰伦的单曲《晴天》: https://music.163.com/song?id=186016 (来自@网易云音乐)": {Kind: "song", ID: "186016"},
		"https://music.163.com/playlist?id=3778678":                     {Kind: "playlist", ID: "3778678"},
		"https://music.163.com/#/my/m/music/playlist?id=3778678":        {Kind: "playlist", ID: "3778678"},
		"https://music.163.com/playlist/3778678/1/?userid=2":            {Kind: "playlist", ID: "3778678"},
		"快来听 https://163cn.tv/zZ9xQ3k （来自网易云音乐）":                        {Kind: "short", Short: "https://163cn.tv/zZ9xQ3k"},
	}
	for in, want := range ok {
		got, err := ParseRef(in)
		if err != nil || got != want {
			t.Errorf("%q → %+v %v, want %+v", in, got, err, want)
		}
	}
	bad := map[string]error{
		"https://music.163.com/#/album?id=1":       ErrUnsupported,
		"https://music.163.com/#/artist?id=6452":   ErrUnsupported,
		"https://music.163.com/#/song":             ErrUnsupported,
		"https://evil.com/music.163.com/song?id=1": ErrNotNCM,
		"https://music.163.com.evil.com/song?id=1": ErrNotNCM,
		"https://163cn.tv/../x":                    ErrNotNCM,
		"周杰伦 晴天":                                   ErrNotNCM,
		"https://example.com/a.mp3":                ErrNotNCM,
		"ftp://music.163.com/song?id=1":            ErrNotNCM,
	}
	for in, want := range bad {
		if _, err := ParseRef(in); err != want {
			t.Errorf("%q → %v, want %v", in, err, want)
		}
	}
	if !IsLink("看这个 https://163cn.tv/abc") || IsLink("https://example.com/x") {
		t.Error("IsLink")
	}
}

func TestParseCookie(t *testing.T) {
	raw := "Set-Cookie: MUSIC_U=abc==; Max-Age=2147483647; Expires=Thu, 25 Nov 2094; Path=/api/clientlog;\n" +
		";MUSIC_U=abc==; Path=/eapi/feedback; HTTPOnly;\r\n__csrf=tok; ;bad name=1; empty=;"
	got := ParseCookie(raw)
	if len(got) != 2 || got["MUSIC_U"] != "abc==" || got["__csrf"] != "tok" {
		t.Fatalf("%v", got)
	}
	if s := cookieString(got); s != "MUSIC_U=abc==; __csrf=tok" {
		t.Fatalf("%q", s)
	}
	// 整理是幂等的
	if again := ParseCookie(cookieString(got)); cookieString(again) != cookieString(got) {
		t.Fatal("not idempotent")
	}
}

func TestDiagnose(t *testing.T) {
	cases := []struct {
		it    *urlItem
		code  string
		final bool
	}{
		{nil, "no_copyright", false},
		{&urlItem{Code: 404}, "no_copyright", true},
		{&urlItem{Code: 200, Fee: 1}, "vip_required", true},
		{&urlItem{Code: 200, Fee: 4}, "vip_required", true},
		{&urlItem{Code: 200, Fee: 1, Payed: 1}, "quality_denied", false},
		{&urlItem{Code: 200, Fee: 8}, "quality_denied", false},
		{&urlItem{Code: 200, Fee: 1, URL: "http://m.music.126.net/x", FreeTrialInfo: json.RawMessage(`{"start":0,"end":30}`)}, "vip_required", true},
	}
	for i, c := range cases {
		e, final := diagnose(c.it)
		if e.Code != c.code || final != c.final {
			t.Errorf("%d: %s %v", i, e.Code, final)
		}
	}
}

// fake 是假的网易云：解开 eapi/weapi 请求，按接口路径返回样例响应。
type fake struct {
	mu    sync.Mutex
	calls []string
	reply func(path string, data map[string]any, w http.ResponseWriter)
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	var path, text string
	switch {
	case strings.HasPrefix(r.URL.Path, "/eapi/"):
		var ok bool
		path, text, ok = DecryptEAPI(r.PostForm.Get("params"))
		if !ok {
			http.Error(w, "bad params", 400)
			return
		}
		if !strings.Contains(r.Header.Get("Cookie"), "deviceId=") {
			http.Error(w, "no device", 400)
			return
		}
	case strings.HasPrefix(r.URL.Path, "/weapi/"):
		path, text = "/api/"+strings.TrimPrefix(r.URL.Path, "/weapi/"), "{}"
	case r.URL.Path == "/zZ9xQ3k":
		http.Redirect(w, r, "https://music.163.com/song?id=186016&userid=1", http.StatusFound)
		return
	default:
		http.NotFound(w, r)
		return
	}
	var data map[string]any
	_ = json.Unmarshal([]byte(text), &data)
	f.mu.Lock()
	f.calls = append(f.calls, path)
	f.mu.Unlock()
	f.reply(path, data, w)
}

func newFake(t *testing.T, reply func(path string, data map[string]any, w http.ResponseWriter)) (*Client, *fake) {
	f := &fake{reply: reply}
	ts := httptest.NewServer(f)
	t.Cleanup(ts.Close)
	return &Client{HTTP: ts.Client(), Web: ts.URL, EAPI: ts.URL, Quality: "exhigh"}, f
}

func TestSearchAndDetail(t *testing.T) {
	c, _ := newFake(t, func(path string, data map[string]any, w http.ResponseWriter) {
		switch path {
		case "/api/cloudsearch/pc":
			if data["s"] != "晴天" {
				w.Write([]byte(`{"code":400}`))
				return
			}
			w.Write([]byte(`{"code":200,"result":{"songs":[
				{"id":186016,"name":"晴天","ar":[{"name":"周杰伦"}],"al":{"name":"叶惠美","picUrl":"http://p1.music.126.net/a.jpg"},"dt":269000,"fee":1,"privilege":{"id":186016,"st":0,"pl":0}},
				{"id":2,"name":"晴天（翻唱）","ar":[{"name":"A"},{"name":"B"}],"al":{"name":""},"dt":1000,"fee":8,"privilege":{"id":2,"st":0,"pl":128000}}]}}`))
		case "/api/v3/song/detail":
			if data["c"] != `[{"id":2},{"id":186016},{"id":999}]` {
				t.Errorf("detail c=%v", data["c"])
			}
			w.Write([]byte(`{"code":200,"songs":[{"id":186016,"name":"晴天","ar":[{"name":"周杰伦"}],"dt":269000,"fee":1},{"id":2,"name":"x","dt":1,"fee":0}],
				"privileges":[{"id":186016,"st":-200,"pl":0},{"id":2,"st":0,"pl":320000}]}`))
		}
	})
	got, err := c.Search(context.Background(), "晴天", 30)
	if err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	if got[0].Artist != "周杰伦" || got[0].Cover != "https://p1.music.126.net/a.jpg" || got[0].DurMs != 269000 || got[0].Tag != "VIP" {
		t.Errorf("%+v", got[0])
	}
	if got[1].Artist != "A / B" || got[1].Tag != "" {
		t.Errorf("%+v", got[1])
	}
	songs, err := c.Songs(context.Background(), []string{"2", "186016", "999"})
	if err != nil || len(songs) != 2 || songs[0].ID != "2" || songs[1].Tag != "无版权" {
		t.Fatalf("%+v %v", songs, err)
	}
}

func TestURLsSweep(t *testing.T) {
	var levels []string
	c, _ := newFake(t, func(path string, data map[string]any, w http.ResponseWriter) {
		if path != "/api/song/enhance/player/url/v1" {
			w.Write([]byte(`{"code":200}`))
			return
		}
		level := data["level"].(string)
		levels = append(levels, level+" "+data["ids"].(string))
		switch level {
		case "exhigh": // 1 首 320k 没权限，2 要会员，3 下架，4 只给试听
			w.Write([]byte(`{"code":200,"data":[{"id":1,"url":null,"code":200,"fee":8},{"id":2,"url":null,"code":200,"fee":1,"payed":0},
				{"id":3,"url":null,"code":404},{"id":4,"url":"http://m.music.126.net/t.mp3","code":200,"fee":1,"freeTrialInfo":{"start":0,"end":30}},
				{"id":5,"url":"http://m701.music.126.net/ok.mp3","code":200,"fee":0}]}`))
		case "higher":
			w.Write([]byte(`{"code":200,"data":[{"id":1,"url":"http://m701.music.126.net/192.mp3","code":200,"fee":8}]}`))
		default:
			t.Errorf("unexpected level %s", level)
		}
	})
	urls, fails, err := c.URLs(context.Background(), []string{"1", "2", "3", "4", "5"})
	if err != nil {
		t.Fatal(err)
	}
	if urls["1"] != "https://m701.music.126.net/192.mp3" || urls["5"] != "https://m701.music.126.net/ok.mp3" || len(urls) != 2 {
		t.Errorf("urls %v", urls)
	}
	if fails["2"].Code != "vip_required" || fails["3"].Code != "no_copyright" || fails["4"].Code != "vip_required" || len(fails) != 3 {
		t.Errorf("fails %v", fails)
	}
	if strings.Join(levels, "|") != "exhigh [1,2,3,4,5]|higher [1]" {
		t.Errorf("levels %v", levels)
	}
}

func TestRiskControlAndPlaylist(t *testing.T) {
	c, _ := newFake(t, func(path string, data map[string]any, w http.ResponseWriter) {
		switch path {
		case "/api/song/enhance/player/url/v1":
			w.WriteHeader(400)
			w.Write([]byte(`{"code":-460,"message":"Cheating"}`))
		case "/api/v6/playlist/detail":
			switch data["id"] {
			case "1":
				w.Write([]byte(`{"code":200,"playlist":{"name":"跑步","trackIds":[{"id":11},{"id":12}]}}`))
			case "2":
				w.Write([]byte(`{"code":401,"message":"无权限"}`))
			default:
				w.Write([]byte(`{"code":404}`))
			}
		default:
			w.Write([]byte(`{"code":200}`))
		}
	})
	ctx := context.Background()
	if _, err := c.URL(ctx, "1"); err != errRisk {
		t.Fatalf("risk: %v", err)
	}
	name, ids, err := c.Playlist(ctx, "1")
	if err != nil || name != "跑步" || strings.Join(ids, ",") != "11,12" {
		t.Fatal(name, ids, err)
	}
	if _, _, err := c.Playlist(ctx, "2"); err == nil || err.(*Error).Code != "private" {
		t.Fatal(err)
	}
	if _, _, err := c.Playlist(ctx, "3"); err == nil || err.(*Error).Code != "not_found" {
		t.Fatal(err)
	}
}

func TestQRLogin(t *testing.T) {
	polls := 0
	c, _ := newFake(t, func(path string, data map[string]any, w http.ResponseWriter) {
		switch path {
		case "/api/login/qrcode/unikey":
			w.Write([]byte(`{"code":200,"unikey":"k-1"}`))
		case "/api/login/qrcode/client/login":
			polls++
			switch polls {
			case 1:
				w.Write([]byte(`{"code":801,"message":"等待扫码"}`))
			case 2:
				w.Write([]byte(`{"code":802,"message":"授权中"}`))
			default:
				http.SetCookie(w, &http.Cookie{Name: "MUSIC_U", Value: "u-secret", Path: "/"})
				http.SetCookie(w, &http.Cookie{Name: "__csrf", Value: "csrf"})
				w.Write([]byte(`{"code":803,"message":"授权登陆成功"}`))
			}
		case "/api/w/nuser/account/get":
			w.Write([]byte(`{"code":200,"account":{"vipType":11},"profile":{"nickname":"阿乐","avatarUrl":"http://p1.music.126.net/av.jpg"}}`))
		default:
			w.Write([]byte(`{"code":200}`))
		}
	})
	ctx := context.Background()
	key, qr, err := c.QRKey(ctx)
	if err != nil || key != "k-1" || !strings.HasSuffix(qr, "/login?codekey=k-1") {
		t.Fatal(key, qr, err)
	}
	for _, want := range []string{"waiting", "scanned"} {
		if st, ck, err := c.QRCheck(ctx, key); st != want || ck != "" || err != nil {
			t.Fatal(st, ck, err)
		}
	}
	st, ck, err := c.QRCheck(ctx, key)
	if st != "confirmed" || !strings.Contains(ck, "MUSIC_U=u-secret") || !strings.Contains(ck, "deviceId=") || err != nil {
		t.Fatal(st, ck, err)
	}
	if !c.LoggedIn() {
		t.Fatal("not logged in after confirm")
	}
	a, err := c.Account(ctx)
	if err != nil || !a.LoggedIn || !a.VIP || a.Nickname != "阿乐" {
		t.Fatal(a, err)
	}
	// 保存下来的 Cookie 重新载入后设备 ID 不变
	d := ParseCookie(ck)["deviceId"]
	var c2 Client
	c2.SetCookie(ck)
	if c2.snapshot()["deviceId"] != d || !c2.LoggedIn() {
		t.Fatal("device not kept")
	}
	c2.SetCookie("")
	if c2.LoggedIn() {
		t.Fatal("logout")
	}
}

func TestResolveShort(t *testing.T) {
	c, _ := newFake(t, func(string, map[string]any, http.ResponseWriter) {})
	ref, err := c.ResolveShort(context.Background(), c.Web+"/zZ9xQ3k")
	if err != nil || ref != (Ref{Kind: "song", ID: "186016"}) {
		t.Fatal(ref, err)
	}
	if _, err := c.ResolveShort(context.Background(), c.Web+"/nope"); err == nil {
		t.Fatal("expected error")
	}
}
