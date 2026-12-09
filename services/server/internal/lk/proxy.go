// Package lk 封装与 LiveKit 的交互。M0 只有信令转发。
package lk

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"

	"lumospeak/server/internal/httpx"
)

// RTCProxy 把 /rtc 前缀（含 /rtc/v1、/rtc/validate 等）原样转发给 LiveKit，WebSocket 升级由 ReverseProxy 处理。
func RTCProxy(internalURL string) (http.Handler, error) {
	if internalURL == "" {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			httpx.Error(w, http.StatusServiceUnavailable, "rtc_unavailable", "语音服务没有配置，联系站长")
		}), nil
	}
	target, err := url.Parse(internalURL)
	if err != nil {
		return nil, err
	}
	p := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.SetXForwarded()
		},
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			slog.Warn("rtc proxy", "err", err)
			httpx.Error(w, http.StatusBadGateway, "rtc_unavailable", "语音服务暂时连不上，稍后重试")
		},
	}
	return httpx.NoStore(p), nil
}
