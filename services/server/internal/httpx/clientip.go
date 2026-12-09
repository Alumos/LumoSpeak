package httpx

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// ClientIP 解析真实客户端 IP：只有对端位于可信代理网段时才读取指定请求头，否则一律用 TCP 对端地址。
type ClientIP struct {
	Trusted []netip.Prefix
	Header  string
}

func ParsePrefixes(csv string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, s := range strings.Split(csv, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if !strings.Contains(s, "/") {
			a, err := netip.ParseAddr(s)
			if err != nil {
				return nil, err
			}
			out = append(out, netip.PrefixFrom(a, a.BitLen()))
			continue
		}
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return nil, err
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

func (c ClientIP) Get(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil || c.Header == "" {
		return host
	}
	peer = peer.Unmap()
	for _, p := range c.Trusted {
		if p.Contains(peer) {
			v := r.Header.Get(c.Header)
			// X-Forwarded-For 类头部取第一个（最左，最初的客户端）。
			if i := strings.IndexByte(v, ','); i >= 0 {
				v = v[:i]
			}
			if a, err := netip.ParseAddr(strings.TrimSpace(v)); err == nil {
				return a.Unmap().String()
			}
			return host
		}
	}
	return host
}
