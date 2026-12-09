package httpx

import (
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSplitServesHTTPSAndRedirectsHTTP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	tlsL, plainL := Split(ln, time.Second)
	defer tlsL.Close()

	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
	ts := httptest.NewUnstartedServer(h) // 借用它生成测试证书
	ts.StartTLS()
	cert := ts.TLS.Certificates[0]
	ts.Close()

	go (&http.Server{Handler: h}).Serve(tls.NewListener(tlsL, &tls.Config{Certificates: []tls.Certificate{cert}}))
	go (&http.Server{Handler: HTTPSOnly(h)}).Serve(plainL)

	addr := ln.Addr().String()
	c := &http.Client{
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	resp, err := c.Get("https://" + addr + "/x")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(b) != "ok" {
		t.Fatalf("https: %d %q", resp.StatusCode, b)
	}

	resp, err = c.Get("http://" + addr + "/r/K7Q2MX?a=1")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusPermanentRedirect || resp.Header.Get("Location") != "https://"+addr+"/r/K7Q2MX?a=1" {
		t.Fatalf("http redirect: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}

	for _, tc := range []struct {
		path, xfp string
	}{{"/api/hooks/livekit", ""}, {"/api/healthz", ""}, {"/", "https"}} {
		req, _ := http.NewRequest("GET", "http://"+addr+tc.path, nil)
		if tc.xfp != "" {
			req.Header.Set("X-Forwarded-Proto", tc.xfp)
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("%s xfp=%q: got %d, want 200", tc.path, tc.xfp, resp.StatusCode)
		}
	}
}

func TestSplitDropsSilentConn(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	tlsL, _ := Split(ln, 100*time.Millisecond)
	defer tlsL.Close()
	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil || strings.Contains(err.Error(), "timeout") {
		t.Fatalf("expected server to close silent conn, got %v", err)
	}
}

func TestClientIP(t *testing.T) {
	trusted, err := ParsePrefixes("10.0.0.0/8, 192.0.2.7")
	if err != nil {
		t.Fatal(err)
	}
	c := ClientIP{Trusted: trusted, Header: "CF-Connecting-IP"}
	for _, tc := range []struct{ remote, hdr, want string }{
		{"10.1.2.3:5000", "203.0.113.9", "203.0.113.9"},
		{"192.0.2.7:5000", "203.0.113.9, 10.0.0.1", "203.0.113.9"},
		{"198.51.100.1:5000", "203.0.113.9", "198.51.100.1"}, // 不可信来源：忽略伪造头
		{"10.1.2.3:5000", "garbage", "10.1.2.3"},
		{"[::ffff:10.1.2.3]:5000", "203.0.113.9", "203.0.113.9"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.remote
		r.Header.Set("CF-Connecting-IP", tc.hdr)
		if got := c.Get(r); got != tc.want {
			t.Errorf("%s %q: got %s want %s", tc.remote, tc.hdr, got, tc.want)
		}
	}
	if got := (ClientIP{}).Get(&http.Request{RemoteAddr: "1.2.3.4:1", Header: http.Header{"X": {"9.9.9.9"}}}); got != "1.2.3.4" {
		t.Errorf("no header config: %s", got)
	}
}
