// Package bootstrap 实现 `lumo init`：在数据目录中补齐缺失的密钥、证书和站长初始化令牌。
// 每一项都是"不存在才生成"，重复执行不会覆盖已有内容。
package bootstrap

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

// LiveKitKeyName 是 livekit-keys.yaml 中的 API key 名，livekit.yaml 的 webhook.api_key 必须与之一致。
const LiveKitKeyName = "lumo"

const (
	FileLiveKitKeys = "livekit-keys.yaml"
	FileSecret      = "secret.key"
	FileSetupToken  = "setup-token"
	DirTLS          = "tls"
	FileTLSCert     = "tls/cert.pem"
	FileTLSKey      = "tls/key.pem"
)

func Run(dataDir string, hosts []string) error {
	if err := os.MkdirAll(filepath.Join(dataDir, DirTLS), 0o700); err != nil {
		return err
	}
	steps := []struct {
		file string
		gen  func(path string) error
	}{
		{FileLiveKitKeys, func(p string) error {
			// LiveKit 要求 secret 至少 32 个字符；文件的 others 权限位必须为 0。
			return writeFile(p, fmt.Sprintf("%s: %s\n", LiveKitKeyName, RandomToken(32)))
		}},
		{FileSecret, func(p string) error { return writeFile(p, RandomToken(32)+"\n") }},
		{FileTLSCert, func(p string) error { return selfSigned(p, filepath.Join(dataDir, FileTLSKey), hosts) }},
	}
	for _, s := range steps {
		p := filepath.Join(dataDir, s.file)
		if exists(p) {
			continue
		}
		if err := s.gen(p); err != nil {
			return fmt.Errorf("generate %s: %w", s.file, err)
		}
		slog.Info("init: generated", "file", s.file)
	}
	return nil
}

// EnsureSetupToken 返回站长初始化令牌，不存在时生成。只在站点还没有站长时调用。
func EnsureSetupToken(dataDir string) (string, error) {
	p := filepath.Join(dataDir, FileSetupToken)
	b, err := os.ReadFile(p)
	if err == nil && len(b) > 0 {
		return string(trimNL(b)), nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	tok := RandomToken(18)
	return tok, writeFile(p, tok+"\n")
}

func RemoveSetupToken(dataDir string) error {
	err := os.Remove(filepath.Join(dataDir, FileSetupToken))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// RandomToken 返回 n 字节随机数的 base64url 编码（无填充）。
func RandomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func selfSigned(certPath, keyPath string, hosts []string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	tpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "LumoSpeak"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			tpl.IPAddresses = append(tpl.IPAddresses, ip)
		} else {
			tpl.DNSNames = append(tpl.DNSNames, h)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	kb, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	if err := writeFile(keyPath, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kb}))); err != nil {
		return err
	}
	return writeFile(certPath, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
}

func writeFile(p, s string) error {
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(s), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func trimNL(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return b
}
