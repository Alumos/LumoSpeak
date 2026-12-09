// Package ratelimit 提供进程内的固定窗口限流（单机部署，不需要 Redis）。
package ratelimit

import (
	"sync"
	"time"
)

type Limiter struct {
	limit  int
	window time.Duration
	now    func() time.Time

	mu      sync.Mutex
	buckets map[string]*bucket
	sweep   time.Time
}

type bucket struct {
	start time.Time
	n     int
}

func New(limit int, window time.Duration) *Limiter {
	return &Limiter{limit: limit, window: window, now: time.Now, buckets: map[string]*bucket{}}
}

// Allow 记一次访问并返回是否放行；被拒绝时同时返回还需等待多久。
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.sweep) >= l.window { // 顺手清掉过期桶，内存不随时间增长
		for k, b := range l.buckets {
			if now.Sub(b.start) >= l.window {
				delete(l.buckets, k)
			}
		}
		l.sweep = now
	}
	b := l.buckets[key]
	if b == nil || now.Sub(b.start) >= l.window {
		b = &bucket{start: now}
		l.buckets[key] = b
	}
	if b.n >= l.limit {
		return false, b.start.Add(l.window).Sub(now)
	}
	b.n++
	return true, 0
}

// Backoff 记录连续失败：前 free 次失败不限制，之后每多一次失败，锁定时间翻倍（base·2^k，最长 max）。
// 成功一次即清零。用于口令这类可以被爆破的输入。
type Backoff struct {
	free      int
	base, max time.Duration
	now       func() time.Time

	mu    sync.Mutex
	m     map[string]*fails
	sweep time.Time
}

type fails struct {
	n     int
	until time.Time
	last  time.Time
}

func NewBackoff(free int, base, max time.Duration) *Backoff {
	return &Backoff{free: free, base: base, max: max, now: time.Now, m: map[string]*fails{}}
}

// Check 返回当前是否允许尝试；不允许时同时返回还要等多久。
func (b *Backoff) Check(key string) (bool, time.Duration) {
	now := b.now()
	b.mu.Lock()
	defer b.mu.Unlock()
	if f := b.m[key]; f != nil && now.Before(f.until) {
		return false, f.until.Sub(now)
	}
	return true, 0
}

// Fail 记一次失败。
func (b *Backoff) Fail(key string) {
	now := b.now()
	b.mu.Lock()
	defer b.mu.Unlock()
	if now.Sub(b.sweep) >= b.max {
		for k, f := range b.m {
			if now.Sub(f.last) >= 2*b.max {
				delete(b.m, k)
			}
		}
		b.sweep = now
	}
	f := b.m[key]
	if f == nil || now.Sub(f.last) >= 2*b.max { // 很久没失败过，重新计数
		f = &fails{}
		b.m[key] = f
	}
	f.n++
	f.last = now
	if k := f.n - b.free; k > 0 {
		d := b.base << min(k-1, 20)
		if d > b.max || d <= 0 {
			d = b.max
		}
		f.until = now.Add(d)
	}
}

// Reset 在成功后清零。
func (b *Backoff) Reset(key string) {
	b.mu.Lock()
	delete(b.m, key)
	b.mu.Unlock()
}
