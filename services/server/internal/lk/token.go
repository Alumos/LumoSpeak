package lk

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// VideoGrant 对应 LiveKit 访问令牌中的 video 声明（字段名与 livekit/protocol 一致）。
type VideoGrant struct {
	RoomCreate        bool     `json:"roomCreate,omitempty"`
	RoomList          bool     `json:"roomList,omitempty"`
	RoomAdmin         bool     `json:"roomAdmin,omitempty"`
	RoomJoin          bool     `json:"roomJoin,omitempty"`
	Room              string   `json:"room,omitempty"`
	CanPublish        *bool    `json:"canPublish,omitempty"`
	CanSubscribe      *bool    `json:"canSubscribe,omitempty"`
	CanPublishData    *bool    `json:"canPublishData,omitempty"`
	CanPublishSources []string `json:"canPublishSources,omitempty"`
	Hidden            bool     `json:"hidden,omitempty"`
}

type Claims struct {
	Issuer    string      `json:"iss"`
	Subject   string      `json:"sub,omitempty"`
	NotBefore int64       `json:"nbf"`
	Expires   int64       `json:"exp"`
	Name      string      `json:"name,omitempty"`
	Metadata  string      `json:"metadata,omitempty"`
	Video     *VideoGrant `json:"video,omitempty"`
	Sha256    string      `json:"sha256,omitempty"`
}

func Bool(b bool) *bool { return &b }

var jwtHeader = base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))

// Sign 生成 HS256 JWT。
func (k Keys) Sign(c Claims, ttl time.Duration, now time.Time) (string, error) {
	c.Issuer = k.Key
	c.NotBefore = now.Add(-10 * time.Second).Unix()
	c.Expires = now.Add(ttl).Unix()
	body, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	signing := jwtHeader + "." + base64.RawURLEncoding.EncodeToString(body)
	return signing + "." + k.mac(signing), nil
}

// Verify 校验 HS256 JWT 的签名、签发者和有效期，返回声明。
func (k Keys) Verify(token string, now time.Time) (Claims, error) {
	var c Claims
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return c, errors.New("malformed token")
	}
	hdr, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return c, err
	}
	var h struct{ Alg string }
	if json.Unmarshal(hdr, &h) != nil || h.Alg != "HS256" {
		return c, errors.New("unsupported alg")
	}
	if !hmac.Equal([]byte(parts[2]), []byte(k.mac(parts[0]+"."+parts[1]))) {
		return c, errors.New("bad signature")
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(body, &c); err != nil {
		return c, err
	}
	const leeway = 60
	t := now.Unix()
	if c.Issuer != k.Key || (c.Expires != 0 && t > c.Expires+leeway) || (c.NotBefore != 0 && t+leeway < c.NotBefore) {
		return c, errors.New("token not valid")
	}
	return c, nil
}

func (k Keys) mac(s string) string {
	m := hmac.New(sha256.New, []byte(k.Secret))
	m.Write([]byte(s))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}
