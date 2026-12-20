package space

import (
	"net/http"
	"time"

	"lumospeak/server/internal/auth"
	"lumospeak/server/internal/httpx"
	"lumospeak/server/internal/lk"
	"lumospeak/server/internal/presence"
)

// 回声测试（docs/07 §6）：浏览器同时以“发”“收”两个身份进一个只属于自己的房间，
// 发端发短促的提示音，收端听到的时间减去发出的时间，就是经过服务器一来一回的延迟。
func (s *Service) echoToken(w http.ResponseWriter, r *http.Request) {
	u := auth.CurrentUser(r.Context())
	room := presence.EchoPrefix + u.ID
	sign := func(identity string, send bool) (string, error) {
		g := &lk.VideoGrant{RoomJoin: true, Room: room, CanPublish: lk.Bool(send), CanSubscribe: lk.Bool(!send),
			CanPublishData: lk.Bool(false), Hidden: !send}
		if send {
			g.CanPublishSources = []string{"microphone"}
		}
		return s.Keys.Sign(lk.Claims{Subject: identity, Name: "echo", Metadata: `{"kind":"bot"}`, Video: g}, 2*time.Minute, time.Now())
	}
	send, err := sign("echo:send", true)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	recv, err := sign("echo:recv", false)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"send": send, "recv": recv})
}
