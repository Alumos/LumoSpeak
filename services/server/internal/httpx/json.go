package httpx

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Error 输出统一错误格式；message 面向用户，要告诉对方下一步怎么做。
func Error(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, map[string]apiError{"error": {Code: code, Message: message}})
}

// Internal 记录内部错误，只告诉用户稍后再试。
func Internal(w http.ResponseWriter, err error) {
	slog.Error("internal error", "err", err)
	Error(w, http.StatusInternalServerError, "internal", "服务器出了点问题，稍后再试")
}

// Decode 读取 JSON 请求体（上限 64 KB）。
func Decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		Error(w, http.StatusBadRequest, "bad_request", "请求格式不对，刷新页面后再试")
		return false
	}
	return true
}

// NoStore 让 CDN 和浏览器都不缓存动态接口。
func NoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
