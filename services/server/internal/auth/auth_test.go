package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lumospeak/server/internal/bootstrap"
	"lumospeak/server/internal/store"
)

func TestPasswordRoundTrip(t *testing.T) {
	h := HashPassword("correct horse")
	if ok, err := VerifyPassword("correct horse", h); !ok || err != nil {
		t.Fatalf("verify: %v %v", ok, err)
	}
	if ok, _ := VerifyPassword("wrong", h); ok {
		t.Fatal("wrong password accepted")
	}
}

type client struct {
	t       *testing.T
	h       http.Handler
	cookies map[string]*http.Cookie
	csrf    string
}

func (c *client) do(method, path, body string, withCSRF bool) (int, map[string]any) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for _, ck := range c.cookies {
		r.AddCookie(ck)
	}
	if withCSRF {
		r.Header.Set(HeaderCSRF, c.csrf)
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	for _, ck := range w.Result().Cookies() {
		c.cookies[ck.Name] = ck
	}
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestSetupFlow(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(dir, "lumo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	tok, err := bootstrap.EnsureSetupToken(dir)
	if err != nil {
		t.Fatal(err)
	}

	svc := &Service{St: st, DataDir: dir}
	mux := http.NewServeMux()
	svc.Routes(mux)
	c := &client{t: t, h: svc.Middleware(mux), cookies: map[string]*http.Cookie{}}

	code, s := c.do("GET", "/api/session", "", false)
	if code != 200 || s["kind"] != "anon" || s["setup_required"] != true {
		t.Fatalf("session: %d %v", code, s)
	}
	c.csrf = s["csrf"].(string)

	body := `{"token":"%s","username":"lumo_站长","display_name":"","password":"hunter2hunter2"}`
	if code, _ := c.do("POST", "/api/setup", strings.Replace(body, "%s", tok, 1), false); code != 403 {
		t.Fatalf("no csrf: %d", code)
	}
	if code, e := c.do("POST", "/api/setup", strings.Replace(body, "%s", "nope", 1), true); code != 403 || errCode(e) != "bad_token" {
		t.Fatalf("bad token: %d %v", code, e)
	}
	if code, e := c.do("POST", "/api/setup", `{"token":"`+tok+`","username":"ab","password":"hunter2hunter2"}`, true); code != 400 || errCode(e) != "bad_username" {
		t.Fatalf("bad username: %d %v", code, e)
	}
	if code, e := c.do("POST", "/api/setup", strings.Replace(body, "%s", tok, 1), true); code != 200 {
		t.Fatalf("setup: %d %v", code, e)
	}
	if _, err := os.Stat(filepath.Join(dir, bootstrap.FileSetupToken)); !os.IsNotExist(err) {
		t.Fatal("setup token should be removed")
	}

	code, s = c.do("GET", "/api/session", "", false)
	user, _ := s["user"].(map[string]any)
	if code != 200 || s["kind"] != "user" || s["setup_required"] != false || user["site_role"] != "owner" || user["display_name"] != "lumo_站长" {
		t.Fatalf("session after setup: %d %v", code, s)
	}

	if code, e := c.do("POST", "/api/setup", strings.Replace(body, "%s", tok, 1), true); code != 409 {
		t.Fatalf("second setup: %d %v", code, e)
	}

	if code, _ := c.do("POST", "/api/auth/logout", "", true); code != 204 {
		t.Fatalf("logout: %d", code)
	}
	if _, s = c.do("GET", "/api/session", "", false); s["kind"] != "anon" {
		t.Fatalf("after logout: %v", s)
	}

	// 用户名不区分大小写；错误密码与不存在的用户返回同一提示。
	if code, e := c.do("POST", "/api/auth/login", `{"username":"nobody","password":"hunter2hunter2"}`, true); code != 401 || errCode(e) != "bad_credentials" {
		t.Fatalf("unknown user: %d %v", code, e)
	}
	if code, e := c.do("POST", "/api/auth/login", `{"username":"LUMO_站长","password":"wrong-password"}`, true); code != 401 || errCode(e) != "bad_credentials" {
		t.Fatalf("wrong password: %d %v", code, e)
	}
	if code, e := c.do("POST", "/api/auth/login", `{"username":"LUMO_站长","password":"hunter2hunter2"}`, true); code != 204 {
		t.Fatalf("login: %d %v", code, e)
	}
	if _, s = c.do("GET", "/api/session", "", false); s["kind"] != "user" {
		t.Fatalf("after login: %v", s)
	}
	// 同一用户名每分钟最多 5 次（前面已用 2 次）。
	for i := 0; i < 3; i++ {
		c.do("POST", "/api/auth/login", `{"username":"lumo_站长","password":"x"}`, true)
	}
	if code, e := c.do("POST", "/api/auth/login", `{"username":"lumo_站长","password":"hunter2hunter2"}`, true); code != 429 {
		t.Fatalf("rate limit: %d %v", code, e)
	}
}

func errCode(m map[string]any) string {
	e, _ := m["error"].(map[string]any)
	s, _ := e["code"].(string)
	return s
}
