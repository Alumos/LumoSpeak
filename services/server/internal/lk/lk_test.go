package lk

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTokenRoundTripAndWebhook(t *testing.T) {
	k := Keys{Key: "lumo", Secret: strings.Repeat("s", 43)}
	now := time.Unix(1_800_000_000, 0)
	tok, err := k.Sign(Claims{Subject: "u:1", Name: "Lumo", Video: &VideoGrant{RoomJoin: true, Room: "ch_x", CanPublish: Bool(true)}}, 10*time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	c, err := k.Verify(tok, now)
	if err != nil || c.Subject != "u:1" || c.Video.Room != "ch_x" || !*c.Video.CanPublish {
		t.Fatalf("verify: %v %+v", err, c)
	}
	if _, err := k.Verify(tok, now.Add(time.Hour)); err == nil {
		t.Fatal("expired token accepted")
	}
	if _, err := (Keys{Key: "lumo", Secret: "other"}).Verify(tok, now); err == nil {
		t.Fatal("wrong secret accepted")
	}

	body := `{"event":"participant_joined","room":{"name":"ch_x"},"participant":{"identity":"u:1","name":"Lumo"}}`
	sum := sha256.Sum256([]byte(body))
	hook, _ := k.Sign(Claims{Sha256: base64.StdEncoding.EncodeToString(sum[:])}, 5*time.Minute, now)
	r := httptest.NewRequest("POST", "/api/hooks/livekit", strings.NewReader(body))
	r.Header.Set("Authorization", hook)
	ev, err := k.ReceiveWebhook(r, now)
	if err != nil || ev.Event != "participant_joined" || ev.Participant.Identity != "u:1" || ev.Room.Name != "ch_x" {
		t.Fatalf("webhook: %v %+v", err, ev)
	}
	r = httptest.NewRequest("POST", "/api/hooks/livekit", strings.NewReader(body+" "))
	r.Header.Set("Authorization", hook)
	if _, err := k.ReceiveWebhook(r, now); err == nil {
		t.Fatal("tampered body accepted")
	}
}

func TestLoadKeyFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "k.yaml")
	os.WriteFile(p, []byte("# c\nlumo: abc\n"), 0o600)
	k, err := LoadKeyFile(p)
	if err != nil || k.Key != "lumo" || k.Secret != "abc" {
		t.Fatalf("%v %+v", err, k)
	}
}
