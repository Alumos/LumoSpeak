package httpx

import (
	"net/http"
	"strings"
)

// HTTPSOnly 用于明文 HTTP 连接：浏览器直连时 308 跳转到 https，
// 但放行 LiveKit webhook（容器内调用，靠签名校验）、健康检查，以及 CDN 以 HTTP 回源且声明了 X-Forwarded-Proto: https 的请求。
func HTTPSOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/hooks/") ||
			r.URL.Path == "/api/healthz" ||
			strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			next.ServeHTTP(w, r)
			return
		}
		http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusPermanentRedirect)
	})
}
