package lk

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// RoomService 通过 Twirp（JSON）调用 LiveKit 的 RoomService，只实现用到的方法。
type RoomService struct {
	URL  string // 内部地址，如 http://livekit:7880
	Keys Keys
	HTTP *http.Client
}

func (s *RoomService) call(ctx context.Context, method string, grant VideoGrant, in, out any) error {
	tok, err := s.Keys.Sign(Claims{Video: &grant}, time.Minute, time.Now())
	if err != nil {
		return err
	}
	body, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(s.URL, "/")+"/twirp/livekit.RoomService/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	c := s.HTTP
	if c == nil {
		c = &http.Client{Timeout: 5 * time.Second}
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("livekit %s: %w", method, ErrNotFound)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("livekit %s: %s", method, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// ErrNotFound：房间或参与者在 LiveKit 里已经不存在。
var ErrNotFound = errors.New("not found")

func (s *RoomService) ListRooms(ctx context.Context) ([]Room, error) {
	var out struct {
		Rooms []Room `json:"rooms"`
	}
	err := s.call(ctx, "ListRooms", VideoGrant{RoomList: true}, struct{}{}, &out)
	return out.Rooms, err
}

func (s *RoomService) ListParticipants(ctx context.Context, room string) ([]Participant, error) {
	var out struct {
		Participants []Participant `json:"participants"`
	}
	err := s.call(ctx, "ListParticipants", VideoGrant{RoomAdmin: true, Room: room}, map[string]string{"room": room}, &out)
	return out.Participants, err
}

func (s *RoomService) RemoveParticipant(ctx context.Context, room, identity string) error {
	var out struct{}
	return s.call(ctx, "RemoveParticipant", VideoGrant{RoomAdmin: true, Room: room},
		map[string]string{"room": room, "identity": identity}, &out)
}

// DeleteRoom 关闭房间并断开所有人。
func (s *RoomService) DeleteRoom(ctx context.Context, room string) error {
	var out struct{}
	return s.call(ctx, "DeleteRoom", VideoGrant{RoomCreate: true}, map[string]string{"room": room}, &out)
}

// UpdateParticipant 修改参与者的显示名和元数据（身份不能改）。
func (s *RoomService) UpdateParticipant(ctx context.Context, room, identity, name, metadata string) error {
	var out struct{}
	return s.call(ctx, "UpdateParticipant", VideoGrant{RoomAdmin: true, Room: room},
		map[string]string{"room": room, "identity": identity, "name": name, "metadata": metadata}, &out)
}

// SetAttributes 只更新参与者的 attributes；值为空字符串表示删除该项，不影响名字和 metadata。
func (s *RoomService) SetAttributes(ctx context.Context, room, identity string, attrs map[string]string) error {
	var out struct{}
	return s.call(ctx, "UpdateParticipant", VideoGrant{RoomAdmin: true, Room: room},
		map[string]any{"room": room, "identity": identity, "attributes": attrs}, &out)
}

// SendData 以服务器身份向房间里的所有人发送一条可靠的 data 消息。
func (s *RoomService) SendData(ctx context.Context, room, topic string, data []byte) error {
	var out struct{}
	return s.call(ctx, "SendData", VideoGrant{RoomAdmin: true, Room: room}, map[string]any{
		"room": room, "data": base64.StdEncoding.EncodeToString(data), "kind": "RELIABLE", "topic": topic,
	}, &out)
}
