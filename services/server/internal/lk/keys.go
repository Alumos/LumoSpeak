package lk

import (
	"bufio"
	"errors"
	"os"
	"strings"
)

// Keys 是 LiveKit 的 API key/secret。lumo init 写出的文件只有一行 "lumo: <secret>"。
type Keys struct {
	Key    string
	Secret string
}

// LoadKeyFile 读取 livekit-keys.yaml（YAML 的 key: secret 子集），取第一对。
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
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`)
		if k != "" && v != "" {
			return Keys{Key: k, Secret: v}, nil
		}
	}
	if err := sc.Err(); err != nil {
		return Keys{}, err
	}
	return Keys{}, errors.New("no key in " + path)
}
