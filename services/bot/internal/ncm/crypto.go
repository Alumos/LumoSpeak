// Package ncm 是网易云音乐客户端：搜索、取播放地址、歌曲与歌单详情、扫码登录。
//
// 请求加密（weapi / eapi）和请求头、设备 Cookie 的组织方式移植自 NeteaseCloudMusicApi
// （util/crypto.js、util/request.js、module/*.js，MIT，Copyright (c) 2013-2022 Binaryify）；
// 歌曲字段映射、取不到地址的原因判断、链接解析和 Cookie 整理移植自 teamspeak-music-bot
// （src/music/netease.ts、src/bot/song-ref.ts、src/music/cookie-normalize.ts，
// MIT，Copyright (c) 2026 TSMusicBot Contributors）。许可证全文见 THIRD_PARTY_NOTICES.md。
package ncm

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"strings"
)

const (
	weapiIV     = "0102030405060708"
	weapiPreset = "0CoJUm6Qyw8W8jud"
	eapiKey     = "e82ckenh8dichen8"
	base62      = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	weapiPubPEM = `-----BEGIN PUBLIC KEY-----
MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQDgtQn2JZ34ZC28NWYpAUd98iZ37BUrX/aKzmFbt7clFSs6sXqHauqKWqdtLkF2KexO40H1YTX8z2lSgBBOAxLsvaklV8k4cBFK9snQXE9/DDaFt6Rr7iVZMldczhC0JNgTz+SHXT6CBHuX3e9SdB1Ua44oncaTWz7OBGLbCiK45wIDAQAB
-----END PUBLIC KEY-----`
)

var weapiPub = func() *rsa.PublicKey {
	b, _ := pem.Decode([]byte(weapiPubPEM))
	k, err := x509.ParsePKIXPublicKey(b.Bytes)
	if err != nil {
		panic(err)
	}
	return k.(*rsa.PublicKey)
}()

func pkcs7(b []byte) []byte {
	n := aes.BlockSize - len(b)%aes.BlockSize
	return append(b, bytes.Repeat([]byte{byte(n)}, n)...)
}

func unpkcs7(b []byte) []byte {
	if len(b) == 0 {
		return b
	}
	n := int(b[len(b)-1])
	if n == 0 || n > aes.BlockSize || n > len(b) {
		return b
	}
	return b[:len(b)-n]
}

func aesCBC(text []byte, key, iv string) []byte {
	block, _ := aes.NewCipher([]byte(key))
	src := pkcs7(text)
	out := make([]byte, len(src))
	cipher.NewCBCEncrypter(block, []byte(iv)).CryptBlocks(out, src)
	return out
}

func aesECB(text []byte, key string, decrypt bool) []byte {
	block, _ := aes.NewCipher([]byte(key))
	src := text
	if !decrypt {
		src = pkcs7(text)
	}
	out := make([]byte, len(src)-len(src)%aes.BlockSize)
	for i := 0; i < len(out); i += aes.BlockSize {
		if decrypt {
			block.Decrypt(out[i:], src[i:i+aes.BlockSize])
		} else {
			block.Encrypt(out[i:], src[i:i+aes.BlockSize])
		}
	}
	if decrypt {
		return unpkcs7(out)
	}
	return out
}

// rsaNoPad 是不加填充的教科书 RSA（与 node-forge 的 'NONE' 一致），输出 256 位十六进制。
func rsaNoPad(s string) string {
	m := new(big.Int).SetBytes([]byte(s))
	c := new(big.Int).Exp(m, big.NewInt(int64(weapiPub.E)), weapiPub.N)
	out := make([]byte, weapiPub.Size())
	return hex.EncodeToString(c.FillBytes(out))
}

func randomKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = base62[int(b[i])%len(base62)]
	}
	return string(b)
}

// weapi 返回网页端接口的表单：两次 AES-CBC，随机密钥倒序后用 RSA 加密。
func weapi(text []byte, secret string) (params, encSecKey string) {
	first := base64.StdEncoding.EncodeToString(aesCBC(text, weapiPreset, weapiIV))
	params = base64.StdEncoding.EncodeToString(aesCBC([]byte(first), secret, weapiIV))
	r := []rune(secret)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return params, rsaNoPad(string(r))
}

// eapi 返回客户端接口的 params：path 是 /api/... 形式的接口路径。
func eapi(path string, text []byte) string {
	digest := md5.Sum([]byte("nobody" + path + "use" + string(text) + "md5forencrypt"))
	data := path + "-36cd479b6b5-" + string(text) + "-36cd479b6b5-" + hex.EncodeToString(digest[:])
	return strings.ToUpper(hex.EncodeToString(aesECB([]byte(data), eapiKey, false)))
}

// DecryptEAPI 解出 eapi 请求里的路径和 JSON，给测试里的假网易云服务端用。
func DecryptEAPI(params string) (path, text string, ok bool) {
	raw, err := hex.DecodeString(params)
	if err != nil || len(raw)%aes.BlockSize != 0 {
		return "", "", false
	}
	parts := strings.SplitN(string(aesECB(raw, eapiKey, true)), "-36cd479b6b5-", 3)
	if len(parts) != 3 {
		return "", "", false
	}
	return parts[0], parts[1], true
}
