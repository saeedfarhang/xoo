package auth

import (
	"sync"
	"time"
)

// SimpleLimiter is a coarse in-memory rate limiter (per key).
type SimpleLimiter struct {
	mu       sync.Mutex
	window   time.Duration
	maxHits  int
	attempts map[string][]time.Time
}

func NewSimpleLimiter(window time.Duration, maxHits int) *SimpleLimiter {
	return &SimpleLimiter{
		window:   window,
		maxHits:  maxHits,
		attempts: map[string][]time.Time{},
	}
}

func (l *SimpleLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cut := now.Add(-l.window)
	arr := l.attempts[key]
	kept := arr[:0]
	for _, t := range arr {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.maxHits {
		l.attempts[key] = kept
		return false
	}
	kept = append(kept, now)
	l.attempts[key] = kept
	if len(l.attempts) > 8000 {
		l.pruneLocked(cut)
	}
	return true
}

func (l *SimpleLimiter) pruneLocked(cut time.Time) {
	for k, arr := range l.attempts {
		alive := false
		for _, t := range arr {
			if t.After(cut) {
				alive = true
				break
			}
		}
		if !alive {
			delete(l.attempts, k)
		}
	}
}
