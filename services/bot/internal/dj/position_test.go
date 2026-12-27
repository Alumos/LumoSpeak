package dj

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/pion/webrtc/v4"
)

// streamProbe 是可控的假推流：每开一个流就把它的 began 送出来，由测试决定何时“出声”。
type streamProbe struct {
	ref   string
	began func()
}

func newProbePlayer(t *testing.T, refs ...string) (*Player, chan streamProbe, chan State) {
	streams, states := make(chan streamProbe, 16), make(chan State, 64)
	p := newTestPlayer(refs...)
	p.m.testStream = func(ctx context.Context, tr Track, began func()) error {
		streams <- streamProbe{tr.Ref, began}
		<-ctx.Done()
		return nil
	}
	p.m.testPublish = func(s State) { states <- s }
	t.Cleanup(p.close)
	return p, streams, states
}

func recv[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(2 * time.Second):
		t.Fatal("timeout")
		panic("unreachable")
	}
}

// locked 在锁内执行 f 并返回之后的状态。
func locked(p *Player, f func()) State {
	p.mu.Lock()
	defer p.mu.Unlock()
	if f != nil {
		f()
	}
	return p.stateLocked()
}

// rewind 假装 d 之前就开始计时，免得测试真的等。
func rewind(p *Player, d time.Duration) func() { return func() { p.at = p.at.Add(-d) } }

func near(got, want int64) bool { return got >= want && got < want+1000 }

func TestPositionStartsWithSound(t *testing.T) {
	p, streams, states := newProbePlayer(t, "a")
	locked(p, p.nextLocked)
	st := recv(t, streams)
	if s := locked(p, rewind(p, 8*time.Second)); !s.Loading || s.Now.PosMs != 0 {
		t.Fatalf("取歌期间进度应停在 0：%+v %+v", s, s.Now)
	}
	st.began()
	if s := recv(t, states); s.Loading || !near(s.Now.PosMs, 0) {
		t.Fatalf("出声时应重新起算并发布：%+v %+v", s, s.Now)
	}
	if s := locked(p, rewind(p, 5*time.Second)); !near(s.Now.PosMs, 5000) {
		t.Fatalf("出声后进度应往前走：%+v", s.Now)
	}
	st.began() // 重复调用不重置进度
	if s := locked(p, nil); !near(s.Now.PosMs, 5000) || len(states) != 0 {
		t.Fatalf("%+v", s.Now)
	}
}

func TestLateJoinerGetsFreshPosition(t *testing.T) {
	p, streams, states := newProbePlayer(t, "a")
	p.refresh() // 没在播：不用发布
	if len(states) != 0 {
		t.Fatal("空闲时不该发布")
	}
	locked(p, p.nextLocked)
	recv(t, streams).began()
	recv(t, states)
	locked(p, rewind(p, 2*time.Minute))
	p.refresh() // 有人进房
	if s := recv(t, states); !near(s.Now.PosMs, 120_000) {
		t.Fatalf("晚进来的人拿到旧位置：%+v", s.Now)
	}
}

func TestQuickSkipIgnoresOldStream(t *testing.T) {
	p, streams, states := newProbePlayer(t, "a", "b")
	locked(p, p.nextLocked)
	a := recv(t, streams)
	locked(p, func() { p.advanceLocked(false, false) })
	b := recv(t, streams)
	a.began() // 旧协程迟到
	if s := locked(p, nil); s.Now.Ref != "b" || !s.Loading || len(states) != 0 {
		t.Fatalf("旧的流覆盖了新歌：%+v %+v", s, s.Now)
	}
	b.began()
	if s := recv(t, states); s.Now.Ref != "b" || s.Loading {
		t.Fatalf("%+v", s)
	}
	p.close()
	b.began() // 离开后不再发布
	if len(states) != 0 {
		t.Fatal("离开后还在发布")
	}
}

func TestPauseAndSeekKeepPosition(t *testing.T) {
	p, streams, _ := newProbePlayer(t, "a")
	locked(p, p.nextLocked)
	recv(t, streams).began()
	locked(p, rewind(p, 10*time.Second))
	locked(p, func() { p.setPausedLocked(true) })
	if s := locked(p, rewind(p, time.Minute)); !s.Paused || !near(s.Now.PosMs, 10_000) {
		t.Fatalf("暂停后进度应冻结：%+v", s.Now)
	}
	locked(p, func() { p.setPausedLocked(false) })
	if s := locked(p, rewind(p, 3*time.Second)); !near(s.Now.PosMs, 13_000) {
		t.Fatalf("继续后应接着走：%+v", s.Now)
	}

	locked(p, func() { p.startLocked(p.now, 60_000) }) // 拖动
	st := recv(t, streams)
	if s := locked(p, rewind(p, 4*time.Second)); !s.Loading || s.Now.PosMs != 60_000 {
		t.Fatalf("重新取歌期间应停在目标位置：%+v", s.Now)
	}
	// 还没出声就暂停再继续，进度也不能先走
	locked(p, func() { p.setPausedLocked(true); p.setPausedLocked(false) })
	if s := locked(p, rewind(p, 4*time.Second)); s.Now.PosMs != 60_000 {
		t.Fatalf("%+v", s.Now)
	}
	st.began()
	if s := locked(p, rewind(p, time.Second)); !near(s.Now.PosMs, 61_000) {
		t.Fatalf("%+v", s.Now)
	}
}

// TestStreamReportsSoundAfterSlowStart 走真正的推流：ffmpeg 半秒后才有输出，进度要从那时起算。
func TestStreamReportsSoundAfterSlowStart(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	if out, err := exec.Command(ffmpeg, "-loglevel", "error", "-f", "lavfi", "-i", "sine=f=440:d=4", filepath.Join(dir, "tone.wav")).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	slow := filepath.Join(dir, "slow-ffmpeg")
	if err := os.WriteFile(slow, []byte("#!/bin/sh\nsleep 0.5\nexec '"+ffmpeg+"' \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	p, _, states := newProbePlayer(t, "tone.wav")
	p.m.testStream, p.m.FFmpeg, p.m.Library = nil, slow, &Library{Dir: dir}
	if p.track, err = lksdk.NewLocalSampleTrack(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if s := locked(p, p.nextLocked); !s.Loading || s.Now.PosMs != 0 {
		t.Fatalf("%+v", s)
	}
	s := recv(t, states)
	if wait := time.Since(start); wait < 500*time.Millisecond || s.Loading || s.Now.PosMs > 100 {
		t.Fatalf("%v 后出声：%+v %+v", wait, s, s.Now)
	}
}
