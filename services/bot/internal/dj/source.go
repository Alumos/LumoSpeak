package dj

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// publicOnly 拒绝连接内网、回环、链路本地等地址：点歌直链不能用来探测 compose 内部服务。
func publicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || cgnat.Contains(ip) {
		return errors.New("blocked address " + ip.String())
	}
	return nil
}

// httpClient 用来边下边播直链：不设整体超时（可能是电台流），只限制握手和响应头。
var httpClient = &http.Client{
	Transport: &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, Control: publicOnly}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || (req.URL.Scheme != "http" && req.URL.Scheme != "https") {
			return errors.New("bad redirect")
		}
		return nil
	},
}

// CheckURL 检查直链格式，返回一个默认标题。
func CheckURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || len(raw) > 2000 {
		return "", errors.New("只支持 http/https 直链")
	}
	title, _ := url.PathUnescape(path.Base(u.Path))
	if title == "" || title == "/" || title == "." {
		title = u.Host
	}
	return strings.TrimSuffix(title, path.Ext(title)), nil
}

// Stream 是一路正在转码的音源：输出 48 kHz 立体声、128 kbps、20 ms 一帧的 Ogg/Opus。
type Stream struct {
	io.Reader
	cmd  *exec.Cmd
	body io.Closer
}

func (s *Stream) Close() error {
	if s.body != nil {
		s.body.Close()
	}
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	return s.cmd.Wait()
}

func encodeArgs(startMs int64, input string) []string {
	args := []string{"-hide_banner", "-loglevel", "error"}
	if startMs > 0 {
		args = append(args, "-ss", strconv.FormatFloat(float64(startMs)/1000, 'f', 3, 64))
	}
	return append(args, "-i", input,
		"-map", "0:a:0", "-vn", "-ac", "2", "-ar", "48000",
		"-c:a", "libopus", "-b:a", "128k", "-application", "audio", "-frame_duration", "20",
		"-f", "ogg", "-page_duration", "20000", "pipe:1")
}

// Input 是一路音源：本地文件或远程地址，二选一。
type Input struct {
	File string
	URL  string
}

// PublicClient 返回一个只连公网地址的 HTTP 客户端（网易云接口用），timeout 是整次请求的上限。
func PublicClient(timeout time.Duration) *http.Client {
	c := *httpClient
	c.Timeout = timeout
	return &c
}

// Open 启动 ffmpeg。本地文件直接读；远程地址由我们自己下载后经 stdin 交给 ffmpeg，
// 这样连接受 publicOnly 限制，ffmpeg 也不会去打开别的协议。
func Open(ctx context.Context, ffmpeg string, in Input, startMs int64) (*Stream, error) {
	s := &Stream{}
	input := in.File
	var body io.ReadCloser
	if in.URL != "" {
		req, err := http.NewRequestWithContext(ctx, "GET", in.URL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "LumoSpeak-DJ")
		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		body, input = resp.Body, "pipe:0"
		s.body = body
	}
	cmd := exec.CommandContext(ctx, ffmpeg, encodeArgs(startMs, input)...)
	if body != nil {
		cmd.Stdin = body
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		if body != nil {
			body.Close()
		}
		return nil, err
	}
	s.Reader, s.cmd = out, cmd
	return s, nil
}

// Probe 用 ffprobe 读本地文件时长（毫秒），失败返回 0（界面显示为未知）。
func Probe(ctx context.Context, ffprobe, file string) int64 {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, ffprobe, "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", file).Output()
	if err != nil {
		return 0
	}
	sec, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return 0
	}
	return int64(sec * 1000)
}

// opusDuration 按 RFC 6716 §3.1 的 TOC 字节计算一个 Opus 包的时长。
func opusDuration(pkt []byte) time.Duration {
	if len(pkt) == 0 {
		return 0
	}
	cfg := pkt[0] >> 3
	var frame time.Duration
	switch {
	case cfg < 12:
		frame = []time.Duration{10, 20, 40, 60}[cfg%4] * time.Millisecond
	case cfg < 16:
		frame = []time.Duration{10, 20}[cfg%2] * time.Millisecond
	default:
		frame = []time.Duration{2500, 5000, 10000, 20000}[cfg%4] * time.Microsecond
	}
	n := 1
	switch pkt[0] & 3 {
	case 1, 2:
		n = 2
	case 3:
		if len(pkt) < 2 {
			return 0
		}
		n = int(pkt[1] & 0x3f)
	}
	return frame * time.Duration(n)
}
