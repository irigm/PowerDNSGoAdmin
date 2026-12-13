package auth

import (
	"sync"
	"time"
)

// Limiter — простой счётчик попыток в окне времени (in-memory).
// Используется для защиты входа от перебора; состояние не персистентное.
type Limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	limit   int
	window  time.Duration
}

type bucket struct {
	count   int
	resetAt time.Time
}

// NewLimiter создаёт лимитер: не более limit попыток за window.
func NewLimiter(limit int, window time.Duration) *Limiter {
	if limit <= 0 {
		limit = 10
	}
	if window <= 0 {
		window = 5 * time.Minute
	}
	return &Limiter{buckets: make(map[string]*bucket), limit: limit, window: window}
}

// Allow регистрирует попытку. Если лимит исчерпан, возвращает false и время
// до сброса окна.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	l.cleanupLocked(now)

	b, ok := l.buckets[key]
	if !ok || now.After(b.resetAt) {
		l.buckets[key] = &bucket{count: 1, resetAt: now.Add(l.window)}
		return true, 0
	}
	b.count++
	if b.count > l.limit {
		return false, time.Until(b.resetAt)
	}
	return true, 0
}

// Reset сбрасывает счётчик (например, после успешного входа).
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	delete(l.buckets, key)
	l.mu.Unlock()
}

// cleanupLocked удаляет истёкшие записи, чтобы карта не росла.
func (l *Limiter) cleanupLocked(now time.Time) {
	if len(l.buckets) < 1000 {
		return
	}
	for key, b := range l.buckets {
		if now.After(b.resetAt) {
			delete(l.buckets, key)
		}
	}
}
