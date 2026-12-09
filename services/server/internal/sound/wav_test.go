package sound

import (
	"encoding/binary"
	"testing"
)

func wav(channels, rate, bits uint16, samples int) []byte {
	data := samples * int(bits/8) * int(channels)
	b := make([]byte, 44+data)
	copy(b[0:], "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+data))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], channels)
	binary.LittleEndian.PutUint32(b[24:], uint32(rate))
	binary.LittleEndian.PutUint32(b[28:], uint32(rate)*uint32(channels)*uint32(bits/8))
	binary.LittleEndian.PutUint16(b[32:], channels*bits/8)
	binary.LittleEndian.PutUint16(b[34:], bits)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(data))
	return b
}

func TestCheckWAV(t *testing.T) {
	if ms, err := checkWAV(wav(1, 24000, 16, 24000*2)); err != nil || ms != 2000 {
		t.Fatalf("valid 2s clip: %d %v", ms, err)
	}
	if ms, err := checkWAV(wav(1, 24000, 16, 24000*5)); err != nil || ms != 5000 {
		t.Fatalf("5s clip: %d %v", ms, err)
	}
	for name, b := range map[string][]byte{
		"too long":  wav(1, 24000, 16, 24000*5+2),
		"stereo":    wav(2, 24000, 16, 100),
		"44.1 kHz":  wav(1, 44100, 16, 100),
		"8 bit":     wav(1, 24000, 8, 100),
		"truncated": wav(1, 24000, 16, 100)[:60],
		"not wav":   []byte("OggS\x00\x02 not a wav file at all, really"),
		"empty":     wav(1, 24000, 16, 0),
	} {
		if _, err := checkWAV(b); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
