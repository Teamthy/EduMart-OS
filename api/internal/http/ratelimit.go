package http

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisLimiter is a fixed-window counter in Redis, shared by every API instance.
type RedisLimiter struct {
	rdb *redis.Client
}

// NewRedisLimiter builds the limiter.
func NewRedisLimiter(rdb *redis.Client) *RedisLimiter { return &RedisLimiter{rdb: rdb} }

// The increment and the expiry happen in one script, so a key can never be left without a TTL.
var limitScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return {n, redis.call('PTTL', KEYS[1])}
`)

// Allow counts one request against key.
func (l *RedisLimiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	res, err := limitScript.Run(ctx, l.rdb, []string{"rl:" + key}, window.Milliseconds()).Int64Slice()
	if err != nil {
		return false, 0, fmt.Errorf("rate limit %q: %w", key, err)
	}
	if len(res) != 2 {
		return false, 0, fmt.Errorf("rate limit %q: unexpected reply", key)
	}
	if res[0] > int64(limit) {
		return false, time.Duration(res[1]) * time.Millisecond, nil
	}
	return true, 0, nil
}

// MemoryLimiter is the same fixed-window counter held in this process. It is correct for one
// instance only, so it is used where there is no Redis: a staging copy, never production.
type MemoryLimiter struct {
	mu      sync.Mutex
	windows map[string]memoryWindow
	sweepAt time.Time
	now     func() time.Time
}

type memoryWindow struct {
	count int
	ends  time.Time
}

// NewMemoryLimiter builds the limiter.
func NewMemoryLimiter() *MemoryLimiter {
	return &MemoryLimiter{windows: map[string]memoryWindow{}, now: time.Now}
}

// Allow counts one request against key.
func (l *MemoryLimiter) Allow(_ context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	// Finished windows are cleared now and then so the map cannot grow without bound.
	if now.After(l.sweepAt) {
		for k, w := range l.windows {
			if !now.Before(w.ends) {
				delete(l.windows, k)
			}
		}
		l.sweepAt = now.Add(time.Minute)
	}
	w, ok := l.windows[key]
	if !ok || !now.Before(w.ends) {
		w = memoryWindow{ends: now.Add(window)}
	}
	w.count++
	l.windows[key] = w
	if w.count > limit {
		return false, w.ends.Sub(now), nil
	}
	return true, 0, nil
}
