package dj

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/pion/webrtc/v4"
)

// TestLive 连真的 LiveKit：LUMO_BOT_LIVE=ws://127.0.0.1:7880 LUMO_BOT_KEYS=<keyfile> go test -run TestLive
func TestLive(t *testing.T) {
	url, keyFile := os.Getenv("LUMO_BOT_LIVE"), os.Getenv("LUMO_BOT_KEYS")
	if url == "" {
		t.Skip("LUMO_BOT_LIVE not set")
	}
	keys, err := LoadKeyFile(keyFile)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "sine=f=440:d=4", "-ac", "2", filepath.Join(dir, "tone.mp3")).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	m := &Manager{LiveKitURL: url, Keys: keys, FFmpeg: "ffmpeg", FFprobe: "ffprobe", Library: &Library{Dir: dir}}
	defer m.Close()
	const room = "lumo-test-dj"
	ctx := context.Background()

	var packets atomic.Int64
	cb := lksdk.NewRoomCallback()
	cb.OnTrackSubscribed = func(track *webrtc.TrackRemote, _ *lksdk.RemoteTrackPublication, _ *lksdk.RemoteParticipant) {
		go func() {
			for {
				if _, _, err := track.ReadRTP(); err != nil {
					return
				}
				packets.Add(1)
			}
		}()
	}
	listener, err := lksdk.ConnectToRoom(url, lksdk.ConnectInfo{APIKey: keys.Key, APISecret: keys.Secret, RoomName: room, ParticipantIdentity: "u:listener"}, cb)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Disconnect()

	attr := func() State {
		var s State
		for _, rp := range listener.GetRemoteParticipants() {
			if rp.Identity() == Identity {
				_ = json.Unmarshal([]byte(rp.Attributes()[AttrState]), &s)
			}
		}
		return s
	}
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		// 上限 15 s：CI 上 LiveKit 推送参与者变化偶尔会慢几秒
		for i := 0; i < 300; i++ {
			if ok() {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("timeout waiting for %s", what)
	}

	s, err := m.Do(ctx, room, Command{Action: "play", Kind: KindLib, Ref: "tone.mp3", By: "Kiwi"})
	if err != nil || s.Now == nil || s.Now.Title != "tone" || s.Now.DurMs < 3900 || s.Now.By != "Kiwi" {
		t.Fatalf("play %+v %v", s, err)
	}
	m.Do(ctx, room, Command{Action: "play", Kind: KindLib, Ref: "tone.mp3", By: "Kiwi"})
	waitFor("attributes", func() bool { a := attr(); return a.Present && a.Now != nil && len(a.Queue) == 1 })
	waitFor("audio", func() bool { return packets.Load() > 25 })
	time.Sleep(time.Second)
	rate := packets.Load()
	t.Logf("packets after ~1.5 s: %d", rate)
	if rate > 120 {
		t.Fatalf("sending faster than real time: %d", rate)
	}

	m.Do(ctx, room, Command{Action: "pause"})
	time.Sleep(200 * time.Millisecond)
	before := packets.Load()
	time.Sleep(time.Second)
	if d := packets.Load() - before; d > 3 {
		t.Fatalf("still sending while paused: %d", d)
	}
	waitFor("paused attr", func() bool { return attr().Paused })
	m.Do(ctx, room, Command{Action: "play"})
	waitFor("resumed", func() bool { return packets.Load()-before > 20 })
	// 恢复后不追赶：1 秒内 ≈ 50 包
	before = packets.Load()
	time.Sleep(time.Second)
	if d := packets.Load() - before; d < 35 || d > 70 {
		t.Fatalf("packets per second after resume: %d", d)
	}

	s, _ = m.Do(ctx, room, Command{Action: "seek", Ms: 3500})
	if s.Now == nil || s.Now.PosMs < 3500 {
		t.Fatalf("seek %+v", s.Now)
	}
	// 跳到末尾后自动播下一首（队列里的第二首）
	waitFor("auto advance", func() bool { a := attr(); return a.Now != nil && len(a.Queue) == 0 })
	s, _ = m.Do(ctx, room, Command{Action: "skip"})
	if s.Now != nil {
		t.Fatalf("skip on empty queue: %+v", s.Now)
	}
	m.Do(ctx, room, Command{Action: "leave"})
	waitFor("bot gone", func() bool { return len(listener.GetRemoteParticipants()) == 0 })
	if _, err := m.Do(ctx, room, Command{Action: "pause"}); err != errAbsent {
		t.Fatalf("command after leave: %v", err)
	}
}
