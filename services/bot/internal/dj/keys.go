package dj

import (
	"bufio"
	"errors"
	"os"
	"strings"
)

// Keys 是 LiveKit 的 API key/secret，和 lumo-server 共用 data/livekit-keys.yaml。
type Keys struct {
	Key    string
	Secret string
}

// LoadKeyFile 读取 "key: secret" 格式的密钥文件，取第一对。
func LoadKeyFile(path string) (Keys, error) {
	f, err := os.Open(path)
	if err != nil {
		return Keys{}, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`)
		if ok && k != "" && v != "" {
			return Keys{Key: k, Secret: v}, nil
		}
	}
	if err := sc.Err(); err != nil {
		return Keys{}, err
	}
	return Keys{}, errors.New("no key in " + path)
}
