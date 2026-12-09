package sound

import (
	"encoding/binary"
	"errors"
)

// 浏览器上传前统一转成这个格式（docs/02 §7）：服务端只校验，不转码。
const (
	SampleRate = 24000
	MaxMillis  = 5000
	maxData    = SampleRate * 2 * MaxMillis / 1000 // 16 位单声道
	MaxBytes   = 300 << 10
)

var errFormat = errors.New("音效需要是 24 kHz 单声道 16 位 WAV，最长 5 秒")

// checkWAV 校验 RIFF/WAVE 头，返回时长（毫秒）。只接受 PCM、单声道、24 kHz、16 位。
func checkWAV(b []byte) (int, error) {
	if len(b) < 12 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return 0, errFormat
	}
	var fmtOK bool
	for off := 12; off+8 <= len(b); {
		id := string(b[off : off+4])
		size := int(binary.LittleEndian.Uint32(b[off+4 : off+8]))
		body := off + 8
		if size < 0 || body+size > len(b) {
			return 0, errFormat
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return 0, errFormat
			}
			f := b[body:]
			format := binary.LittleEndian.Uint16(f[0:2])
			channels := binary.LittleEndian.Uint16(f[2:4])
			rate := binary.LittleEndian.Uint32(f[4:8])
			bits := binary.LittleEndian.Uint16(f[14:16])
			if format != 1 || channels != 1 || rate != SampleRate || bits != 16 {
				return 0, errFormat
			}
			fmtOK = true
		case "data":
			if !fmtOK || size == 0 || size > maxData || size%2 != 0 {
				return 0, errFormat
			}
			return size * 1000 / (SampleRate * 2), nil
		}
		off = body + size + size%2 // 块按偶数字节对齐
	}
	return 0, errFormat
}
