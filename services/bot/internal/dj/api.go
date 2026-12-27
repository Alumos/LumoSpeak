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

func writeUserErr(w http.ResponseWriter, e *UserError) { writeErr(w, e.Status, e.Code, e.Message) }

// ncmOn 包住网易云接口：没开启时统一回 errNCMOff。
func (a *API) ncmOn(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.M.NCM == nil {
			writeUserErr(w, errNCMOff)
			return
		}
		h(w, r)
	}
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
	mux.HandleFunc("GET /netease/search", a.ncmOn(func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if q == "" {
			writeJSON(w, http.StatusOK, []any{})
			return
		}
		songs, err := a.M.NCM.Search(r.Context(), q, 30)
		a.writeNCM(w, songs, err)
	}))
	// 当前曲目的歌词；不放进 lumo.dj，免得每次状态变化都给全房间重发
	mux.HandleFunc("GET /lyrics", func(w http.ResponseWriter, r *http.Request) {
		l, err := a.M.Lyrics(r.Context(), r.URL.Query().Get("room"))
		a.writeNCM(w, l, err)
	})
	mux.HandleFunc("GET /netease/account", a.ncmOn(func(w http.ResponseWriter, r *http.Request) {
		acc, err := a.M.NCM.Account(r.Context())
		a.writeNCM(w, acc, err)
	}))
	mux.HandleFunc("POST /netease/qr", a.ncmOn(func(w http.ResponseWriter, r *http.Request) {
		key, qr, err := a.M.NCM.QRKey(r.Context())
		a.writeNCM(w, map[string]string{"key": key, "url": qr}, err)
	}))
	// 扫码确认后返回完整 Cookie，由 lumo-server 写进数据目录（Bot 的数据目录是只读的）
	mux.HandleFunc("GET /netease/qr", a.ncmOn(func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Query().Get("key")
		if key == "" || len(key) > 128 {
			writeErr(w, http.StatusBadRequest, "bad_request", "二维码无效，重新生成")
			return
		}
		st, cookie, err := a.M.NCM.QRCheck(r.Context(), key)
		out := map[string]string{"status": st}
		if cookie != "" {
			out["cookie"] = cookie
			slog.Info("netease login confirmed")
		}
		a.writeNCM(w, out, err)
	}))
	mux.HandleFunc("DELETE /netease/login", func(w http.ResponseWriter, _ *http.Request) {
		if a.M.NCM != nil {
			a.M.NCM.SetCookie("")
		}
		w.WriteHeader(http.StatusNoContent)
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
			writeUserErr(w, ue)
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

// writeNCM 写网易云接口的结果：用户能看懂的失败原因原样给出，其余记日志。
func (a *API) writeNCM(w http.ResponseWriter, v any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, v)
		return
	}
	var ue *UserError
	if errors.As(ncmError(err, ""), &ue) {
		writeUserErr(w, ue)
		return
	}
	slog.Warn("netease request", "err", err)
	writeErr(w, http.StatusBadGateway, "ncm_failed", "网易云暂时连不上，稍后再试")
}
