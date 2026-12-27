package dj

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/livekit/protocol/auth"
)

func TestOpusDuration(t *testing.T) {
	cases := map[byte]time.Duration{
		0xFC: 20 * time.Millisecond,   // CELT FB 20 ms, 1 帧
		0xF8: 20 * time.Millisecond,   // CELT FB 20 ms, code 0
		0xF9: 40 * time.Millisecond,   // code 1：两帧
		0x08: 20 * time.Millisecond,   // SILK NB 20 ms
		0x78: 20 * time.Millisecond,   // Hybrid FB 20 ms（config 15）
		0xE0: 2500 * time.Microsecond, // CELT 2.5 ms
	}
	for toc, want := range cases {
		if got := opusDuration([]byte{toc, 0}); got != want {
			t.Errorf("toc %#x: %v want %v", toc, got, want)
		}
	}
	if got := opusDuration([]byte{0xFB, 3}); got != 60*time.Millisecond {
		t.Errorf("code 3 with 3 frames: %v", got)
	}
}

func TestCheckURL(t *testing.T) {
	if title, err := CheckURL("https://example.com/music/%E6%99%B4%E5%A4%A9.mp3?x=1"); err != nil || title != "晴天" {
		t.Fatalf("%q %v", title, err)
	}
	for _, bad := range []string{"file:///etc/passwd", "ftp://x/y.mp3", "http://user:pw@x/a.mp3", "javascript:alert(1)", "//x/y"} {
		if _, err := CheckURL(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestPublicOnly(t *testing.T) {
	for _, a := range []string{"127.0.0.1:80", "10.0.0.2:7880", "172.18.0.3:7880", "192.168.1.1:80", "169.254.169.254:80", "[::1]:80", "[fd00::1]:80", "100.64.1.1:80", "0.0.0.0:80", "[::ffff:127.0.0.1]:80"} {
		if publicOnly("tcp", a, nil) == nil {
			t.Errorf("allowed %s", a)
		}
	}
	for _, a := range []string{"1.1.1.1:443", "[2606:4700::1111]:443"} {
		if err := publicOnly("tcp", a, nil); err != nil {
			t.Errorf("blocked %s: %v", a, err)
		}
	}
}

func TestLibrary(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"周杰伦/晴天.mp3", "a/b.FLAC", "notes.txt", ".hidden/x.mp3"} {
		p := filepath.Join(dir, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	os.Symlink("/etc/hosts", filepath.Join(dir, "link.mp3"))
	l := &Library{Dir: dir}
	got := l.Search("", 50)
	if len(got) != 2 || got[0].ID != "a/b.FLAC" || got[1].Title != "晴天" {
		t.Fatalf("%+v", got)
	}
	if r := l.Search("晴", 50); len(r) != 1 {
		t.Fatalf("search %+v", r)
	}
	for _, id := range []string{"../etc/passwd", "notes.txt", "link.mp3", ".hidden/x.mp3", "/etc/hosts"} {
		if _, ok := l.Resolve(id); ok {
			t.Errorf("resolved %q", id)
		}
	}
	os.WriteFile(filepath.Join(dir, "new.mp3"), []byte("x"), 0o644)
	if _, ok := l.Resolve("new.mp3"); !ok {
		t.Error("new file not picked up")
	}
}

func TestAPIAuth(t *testing.T) {
	keys := Keys{Key: "lumo", Secret: strings.Repeat("s", 32)}
	m := &Manager{Keys: keys, Library: &Library{}}
	ts := httptest.NewServer((&API{M: m}).Handler())
	defer ts.Close()
	tok := func(id, secret string) string {
		at := auth.NewAccessToken(keys.Key, secret)
		at.SetIdentity(id).SetValidFor(time.Minute)
		s, _ := at.ToJWT()
		return s
	}
	get := func(path, bearer string) int {
		req, _ := http.NewRequestWithContext(context.Background(), "GET", ts.URL+path, nil)
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := get("/healthz", ""); c != 200 {
		t.Fatalf("healthz %d", c)
	}
	if c := get("/rooms/ch:x", ""); c != 401 {
		t.Fatalf("no token %d", c)
	}
	if c := get("/rooms/ch:x", tok("u:someone", keys.Secret)); c != 401 {
		t.Fatalf("wrong identity %d", c)
	}
	if c := get("/rooms/ch:x", tok(ServerIdentity, strings.Repeat("x", 32))); c != 401 {
		t.Fatalf("wrong secret %d", c)
	}
	if c := get("/lyrics?room=ch:x", ""); c != 401 {
		t.Fatalf("lyrics without token %d", c)
	}
	if c := get("/lyrics?room=ch:x", tok(ServerIdentity, keys.Secret)); c != 200 {
		t.Fatalf("lyrics %d", c)
	}
	if c := get("/rooms/ch:x", tok(ServerIdentity, keys.Secret)); c != 200 {
		t.Fatalf("ok token %d", c)
	}
	if c := get("/rooms/a%2F..", tok(ServerIdentity, keys.Secret)); c != 404 {
		t.Fatalf("bad room %d", c)
	}
}
