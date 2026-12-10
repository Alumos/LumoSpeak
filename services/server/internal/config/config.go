// Package config 从环境变量读取运行配置。所有变量都有默认值，.env 可以为空。
package config

import (
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"lumospeak/server/internal/httpx"
)

type Config struct {
	DataDir        string // LUMO_DATA
	Addr           string // LUMO_ADDR
	LiveKitURL     string // LIVEKIT_INTERNAL_URL；为空时 /rtc 返回 503
	BotURL         string // BOT_INTERNAL_URL；为空表示没有部署音乐 Bot
	TLSCert        string // LUMO_TLS_CERT
	TLSKey         string // LUMO_TLS_KEY
	TrustedProxies []netip.Prefix
	ClientIPHeader string
	PublicHosts    []string // LUMO_PUBLIC_HOSTS：写入自签名证书 SAN（可选）
}

func Load() (Config, error) {
	c := Config{
		DataDir:        env("LUMO_DATA", "/data"),
		Addr:           env("LUMO_ADDR", ":7881"),
		LiveKitURL:     env("LIVEKIT_INTERNAL_URL", "http://livekit:7880"),
		BotURL:         strings.TrimRight(os.Getenv("BOT_INTERNAL_URL"), "/"),
		TLSCert:        os.Getenv("LUMO_TLS_CERT"),
		TLSKey:         os.Getenv("LUMO_TLS_KEY"),
		ClientIPHeader: strings.TrimSpace(os.Getenv("LUMO_CLIENT_IP_HEADER")),
	}
	for _, h := range strings.Split(os.Getenv("LUMO_PUBLIC_HOSTS"), ",") {
		if h = strings.TrimSpace(h); h != "" {
			c.PublicHosts = append(c.PublicHosts, h)
		}
	}
	var err error
	c.TrustedProxies, err = httpx.ParsePrefixes(os.Getenv("LUMO_TRUSTED_PROXIES"))
	return c, err
}

func (c Config) Path(parts ...string) string {
	return filepath.Join(append([]string{c.DataDir}, parts...)...)
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}
