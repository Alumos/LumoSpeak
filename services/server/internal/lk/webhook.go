package lk

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// Participant 是 webhook / RoomService 中参与者的子集（protojson 字段名）。
type Participant struct {
	Identity string `json:"identity"`
	Name     string `json:"name"`
	Metadata string `json:"metadata"`
}

type Room struct {
	Name string `json:"name"`
}

type WebhookEvent struct {
	Event       string       `json:"event"`
	Room        *Room        `json:"room"`
	Participant *Participant `json:"participant"`
	CreatedAt   json.Number  `json:"createdAt"`
}

// ReceiveWebhook 校验 LiveKit webhook：Authorization 头是用 API secret 签名的 JWT，
// 其中 sha256 声明必须等于请求体的 SHA-256（标准 base64）。
func (k Keys) ReceiveWebhook(r *http.Request, now time.Time) (*WebhookEvent, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	tok := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if tok == "" {
		return nil, errors.New("missing authorization")
	}
	c, err := k.Verify(tok, now)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	if c.Sha256 != base64.StdEncoding.EncodeToString(sum[:]) {
		return nil, errors.New("body hash mismatch")
	}
	var ev WebhookEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		return nil, err
	}
	return &ev, nil
}
