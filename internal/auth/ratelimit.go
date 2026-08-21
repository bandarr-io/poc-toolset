package auth

import (
	"sync"
	"time"
)

// Limiter is a small fixed-window counter guarding login attempts. It is
// in-memory and therefore per-instance, which is adequate while the app runs as
// a single container. Moving to more than one instance means moving this state
// to Postgres or Redis.
type Limiter struct {
	mu       sync.Mutex
	attempts map[string]*window
	max      int
	window   time.Duration
}

type window struct {
	count int
	reset time.Time
}

func NewLimiter(max int, per time.Duration) *Limiter {
	return &Limiter{attempts: make(map[string]*window), max: max, window: per}
}

// Allow records an attempt and reports whether it may proceed.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	w, ok := l.attempts[key]
	if !ok || now.After(w.reset) {
		l.attempts[key] = &window{count: 1, reset: now.Add(l.window)}
		return true
	}
	w.count++
	return w.count <= l.max
}

// Reset clears the counter for a key, called after a successful login so a user
// who mistyped a few times is not still penalised.
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, key)
}

// Sweep drops expired windows so the map does not grow without bound.
func (l *Limiter) Sweep() {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for k, w := range l.attempts {
		if now.After(w.reset) {
			delete(l.attempts, k)
		}
	}
}
