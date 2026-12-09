package ratelimit

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Unix(0, 0)
	l := New(2, time.Minute)
	l.now = func() time.Time { return now }
	for i, want := range []bool{true, true, false} {
		if ok, _ := l.Allow("a"); ok != want {
			t.Fatalf("call %d: got %v", i, ok)
		}
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("keys must be independent")
	}
	now = now.Add(time.Minute)
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("window should reset")
	}
	if len(l.buckets) != 1 {
		t.Fatalf("expired buckets not swept: %d", len(l.buckets))
	}
}

func TestBackoff(t *testing.T) {
	now := time.Unix(0, 0)
	b := NewBackoff(2, 10*time.Second, time.Minute)
	b.now = func() time.Time { return now }
	for i := 0; i < 2; i++ {
		b.Fail("ip")
		if ok, _ := b.Check("ip"); !ok {
			t.Fatalf("free failure %d locked", i)
		}
	}
	b.Fail("ip")
	if ok, wait := b.Check("ip"); ok || wait != 10*time.Second {
		t.Fatalf("3rd failure: ok=%v wait=%v", ok, wait)
	}
	now = now.Add(10 * time.Second)
	b.Fail("ip")
	if _, wait := b.Check("ip"); wait != 20*time.Second {
		t.Fatalf("4th failure wait=%v", wait)
	}
	for i := 0; i < 10; i++ {
		b.Fail("ip")
	}
	if _, wait := b.Check("ip"); wait != time.Minute {
		t.Fatalf("capped wait=%v", wait)
	}
	b.Reset("ip")
	if ok, _ := b.Check("ip"); !ok {
		t.Fatal("reset did not unlock")
	}
}
