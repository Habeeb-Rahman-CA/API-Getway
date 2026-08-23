package middleware

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

type RateLimiter struct {
	redisClient *redis.Client
	memCache    map[string][]time.Time
	mu          sync.Mutex
}

type RateLimitResult struct {
	Allowed   bool
	Limit     int
	Remaining int
	ResetSecs int
}

func NewRateLimiter(rdb *redis.Client) *RateLimiter {
	return &RateLimiter{
		redisClient: rdb,
		memCache:    make(map[string][]time.Time),
	}
}

func (rl *RateLimiter) CheckRateLimit(ctx context.Context, identifier string, limit int, window time.Duration) RateLimitResult {
	if limit <= 0 {
		return RateLimitResult{Allowed: true, Limit: limit, Remaining: limit, ResetSecs: 0}
	}

	key := fmt.Sprintf("ratelimit:%s", identifier)
	now := time.Now()
	nowMs := now.UnixMilli()
	windowMs := window.Milliseconds()
	clearBeforeMs := nowMs - windowMs

	if rl.redisClient != nil {
		pipe := rl.redisClient.TxPipeline()
		// 1. Remove old logs outside sliding window
		pipe.ZRemRangeByScore(ctx, key, "0", strconv.FormatInt(clearBeforeMs, 10))
		// 2. Get count of logs in current window
		countCmd := pipe.ZCard(ctx, key)
		// 3. Add current timestamp log
		pipe.ZAdd(ctx, key, redis.Z{Score: float64(nowMs), Member: strconv.FormatInt(nowMs, 10) + ":" + strconv.FormatInt(time.Now().UnixNano(), 10)})
		// 4. Set expiration on key
		pipe.Expire(ctx, key, window+time.Second)

		_, err := pipe.Exec(ctx)
		if err == nil {
			count := int(countCmd.Val())
			if count >= limit {
				remaining := 0
				resetSecs := int(window.Seconds())
				return RateLimitResult{
					Allowed:   false,
					Limit:     limit,
					Remaining: remaining,
					ResetSecs: resetSecs,
				}
			}
			remaining := limit - count - 1
			if remaining < 0 {
				remaining = 0
			}
			return RateLimitResult{
				Allowed:   true,
				Limit:     limit,
				Remaining: remaining,
				ResetSecs: int(window.Seconds()),
			}
		}
	}

	// Fallback to in-memory sliding window if Redis is offline
	rl.mu.Lock()
	defer rl.mu.Unlock()

	cutoff := now.Add(-window)
	timestamps := rl.memCache[identifier]
	validIndex := 0
	for i, t := range timestamps {
		if t.After(cutoff) {
			validIndex = i
			break
		}
	}
	if len(timestamps) > 0 && timestamps[len(timestamps)-1].Before(cutoff) {
		timestamps = []time.Time{}
	} else {
		timestamps = timestamps[validIndex:]
	}

	if len(timestamps) >= limit {
		rl.memCache[identifier] = timestamps
		return RateLimitResult{
			Allowed:   false,
			Limit:     limit,
			Remaining: 0,
			ResetSecs: int(window.Seconds()),
		}
	}

	timestamps = append(timestamps, now)
	rl.memCache[identifier] = timestamps
	remaining := limit - len(timestamps)
	return RateLimitResult{
		Allowed:   true,
		Limit:     limit,
		Remaining: remaining,
		ResetSecs: int(window.Seconds()),
	}
}
