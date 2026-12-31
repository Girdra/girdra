package account

import (
	"sync"
	"time"
)

// Limiter counts attempts per key in fixed windows, in memory: a restart
// forgets them, and a key always becomes usable again after its window.
type Limiter struct {
	mu      sync.Mutex
	now     func() time.Time
	limit   int
	window  time.Duration
	maxKeys int
	entries map[string]attempts
}

type attempts struct {
	started time.Time
	count   int
}

// NewLimiter allows limit attempts per key in each window.
func NewLimiter(limit int, window time.Duration, now func() time.Time) *Limiter {
	return &Limiter{
		now: now, limit: limit, window: window, maxKeys: 8192, entries: map[string]attempts{},
	}
}

// Take counts one attempt. When the key is exhausted it returns false and the
// time left before the next window.
func (l *Limiter) Take(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()

	entry, exists := l.entries[key]
	if !exists && len(l.entries) >= l.maxKeys {
		l.evict(now)
	}

	if !exists || now.Sub(entry.started) >= l.window {
		entry = attempts{started: now}
	}

	if entry.count >= l.limit {
		return false, entry.started.Add(l.window).Sub(now)
	}

	entry.count++
	l.entries[key] = entry

	return true, 0
}

// Reset forgets the attempts of a key after a success.
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	delete(l.entries, key)
}

// Refund gives back one attempt that turned out to be legitimate.
func (l *Limiter) Refund(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if entry, ok := l.entries[key]; ok && entry.count > 0 {
		entry.count--
		l.entries[key] = entry
	}
}

// evict drops the finished windows, or else the oldest one: a flood of keys
// must neither grow the memory nor refuse everyone.
func (l *Limiter) evict(now time.Time) {
	var (
		oldestKey string
		oldest    time.Time
	)

	for key, entry := range l.entries {
		if now.Sub(entry.started) >= l.window {
			delete(l.entries, key)

			continue
		}

		if oldestKey == "" || entry.started.Before(oldest) {
			oldestKey, oldest = key, entry.started
		}
	}

	if len(l.entries) >= l.maxKeys {
		delete(l.entries, oldestKey)
	}
}
