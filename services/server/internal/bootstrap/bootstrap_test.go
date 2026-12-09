package bootstrap

import (
	"crypto/tls"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunIsIdempotentAndPrivate(t *testing.T) {
	dir := t.TempDir()
	if err := Run(dir, []string{"203.0.113.5", "voice.example.com"}); err != nil {
		t.Fatal(err)
	}
	keys, _ := os.ReadFile(filepath.Join(dir, FileLiveKitKeys))
	if !strings.HasPrefix(string(keys), LiveKitKeyName+": ") || len(strings.TrimSpace(string(keys))) < len(LiveKitKeyName)+2+32 {
		t.Fatalf("livekit keys: %q", keys)
	}
	for _, f := range []string{FileLiveKitKeys, FileSecret, FileTLSCert, FileTLSKey} {
		st, err := os.Stat(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s perm %v", f, st.Mode().Perm())
		}
	}
	if _, err := tls.LoadX509KeyPair(filepath.Join(dir, FileTLSCert), filepath.Join(dir, FileTLSKey)); err != nil {
		t.Fatal(err)
	}
	if err := Run(dir, nil); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(filepath.Join(dir, FileLiveKitKeys))
	if string(again) != string(keys) {
		t.Fatal("init overwrote existing keys")
	}
}
