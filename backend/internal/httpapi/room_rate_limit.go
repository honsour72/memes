package httpapi

import (
	"fmt"
	"math"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type failureLimiter struct {
	mu       sync.Mutex
	limit    int
	window   time.Duration
	blockFor time.Duration
	now      func() time.Time
	buckets  map[string]*failureBucket
	ops      uint64
}

type failureBucket struct {
	count        int
	windowStart  time.Time
	blockedUntil time.Time
}

func newFailureLimiter(limit int, window, blockFor time.Duration, now func() time.Time) *failureLimiter {
	if now == nil {
		now = time.Now
	}
	return &failureLimiter{
		limit:    limit,
		window:   window,
		blockFor: blockFor,
		now:      now,
		buckets:  make(map[string]*failureBucket),
	}
}

func (l *failureLimiter) blocked(key string) (bool, time.Duration) {
	if l == nil || l.limit <= 0 {
		return false, 0
	}
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cleanupLocked(now)

	bucket := l.buckets[key]
	if bucket == nil {
		return false, 0
	}
	if bucket.blockedUntil.After(now) {
		return true, bucket.blockedUntil.Sub(now)
	}
	if !bucket.blockedUntil.IsZero() || !now.Before(bucket.windowStart.Add(l.window)) {
		delete(l.buckets, key)
	}
	return false, 0
}

func (l *failureLimiter) recordFailure(key string) {
	if l == nil || l.limit <= 0 {
		return
	}
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cleanupLocked(now)

	bucket := l.buckets[key]
	if bucket == nil || !now.Before(bucket.windowStart.Add(l.window)) {
		bucket = &failureBucket{windowStart: now}
		l.buckets[key] = bucket
	}
	if bucket.blockedUntil.After(now) {
		return
	}
	bucket.count++
	if bucket.count >= l.limit {
		bucket.blockedUntil = now.Add(l.blockFor)
	}
}

func (l *failureLimiter) cleanupLocked(now time.Time) {
	l.ops++
	if l.ops%100 != 0 {
		return
	}
	for key, bucket := range l.buckets {
		if (!bucket.blockedUntil.IsZero() && !bucket.blockedUntil.After(now)) ||
			(bucket.blockedUntil.IsZero() && !now.Before(bucket.windowStart.Add(l.window))) {
			delete(l.buckets, key)
		}
	}
}

type attemptLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	now     func() time.Time
	buckets map[string]*attemptBucket
	ops     uint64
}

type attemptBucket struct {
	count   int
	resetAt time.Time
}

func newAttemptLimiter(limit int, window time.Duration, now func() time.Time) *attemptLimiter {
	if now == nil {
		now = time.Now
	}
	return &attemptLimiter{
		limit:   limit,
		window:  window,
		now:     now,
		buckets: make(map[string]*attemptBucket),
	}
}

func (l *attemptLimiter) allow(key string) (bool, time.Duration) {
	if l == nil || l.limit <= 0 {
		return true, 0
	}
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cleanupLocked(now)

	bucket := l.buckets[key]
	if bucket == nil || !now.Before(bucket.resetAt) {
		bucket = &attemptBucket{resetAt: now.Add(l.window)}
		l.buckets[key] = bucket
	}
	if bucket.count >= l.limit {
		return false, bucket.resetAt.Sub(now)
	}
	bucket.count++
	return true, 0
}

func (l *attemptLimiter) cleanupLocked(now time.Time) {
	l.ops++
	if l.ops%100 != 0 {
		return
	}
	for key, bucket := range l.buckets {
		if !now.Before(bucket.resetAt) {
			delete(l.buckets, key)
		}
	}
}

func requestClientIP(r *http.Request, trustProxyHeaders bool) string {
	if trustProxyHeaders {
		if parsed := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); parsed != nil {
			return parsed.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func writeRateLimited(w http.ResponseWriter, retryAfter time.Duration, message string) {
	seconds := int(math.Ceil(retryAfter.Seconds()))
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", fmt.Sprintf("%d", seconds))
	writeErrorWithCode(w, http.StatusTooManyRequests, message, "rate_limited")
}

func (a *App) roomRateLimitKey(r *http.Request) string {
	if a == nil {
		return ""
	}
	return hashSuggestionIP(requestClientIP(r, a.TrustProxyHeaders))
}

func (a *App) rejectBlockedRoomProbe(w http.ResponseWriter, key string) bool {
	if a == nil || a.RoomProbeLimiter == nil {
		return false
	}
	blocked, retryAfter := a.RoomProbeLimiter.blocked(key)
	if !blocked {
		return false
	}
	writeRateLimited(w, retryAfter, "Слишком много попыток найти комнату")
	return true
}

func (a *App) recordUnknownRoom(key string) {
	if a != nil && a.RoomProbeLimiter != nil {
		a.RoomProbeLimiter.recordFailure(key)
	}
}
