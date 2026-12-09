package dj

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/livekit/protocol/auth"
)

// ServerIdentity 是 lumo-server 调用内部接口时令牌里的身份。
const ServerIdentity = "lumo-server"

var roomRe = regexp.MustCompile(`^[A-Za-z0-9:_-]{1,128}$`)

// API 是只在 compose 内部网络暴露的指令接口，由 lumo-server 鉴权后转发。
// 请求必须带用 LiveKit 密钥签发、身份为 lumo-server 的短期 JWT。
type API struct {
	M *Manager
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}

func (a *API) authorized(r *http.Request) bool {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return false
	}
	v, err := auth.ParseAPIToken(tok)
	if err != nil || v.APIKey() != a.M.Keys.Key {
		return false
	}
	_, grants, err := v.Verify(a.M.Keys.Secret)
	return err == nil && grants.Identity == ServerIdentity
}

func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("GET /library", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, a.M.Library.Search(r.URL.Query().Get("q"), 50))
	})
	mux.HandleFunc("GET /rooms/{room}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, a.M.State(r.PathValue("room")))
	})
	mux.HandleFunc("POST /rooms/{room}", func(w http.ResponseWriter, r *http.Request) {
		var c Command
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&c); err != nil {
			writeErr(w, http.StatusBadRequest, "bad_request", "请求格式不对")
			return
		}
		s, err := a.M.Do(r.Context(), r.PathValue("room"), c)
		var ue *UserError
		switch {
		case errors.As(err, &ue):
			writeErr(w, ue.Status, ue.Code, ue.Message)
		case err != nil:
			slog.Error("bot command", "room", r.PathValue("room"), "action", c.Action, "err", err)
			writeErr(w, http.StatusBadGateway, "bot_failed", "Bot 没能进入房间，稍后再试")
		default:
			writeJSON(w, http.StatusOK, s)
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" && !a.authorized(r) {
			writeErr(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
			return
		}
		if name, ok := strings.CutPrefix(r.URL.Path, "/rooms/"); ok && !roomRe.MatchString(name) {
			writeErr(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		mux.ServeHTTP(w, r)
	})
}
