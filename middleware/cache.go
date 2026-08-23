package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

type CachedResponse struct {
	StatusCode int                 `json:"status_code"`
	Headers    map[string][]string `json:"headers"`
	Body       []byte              `json:"body"`
}

type CacheMiddleware struct {
	redisClient *redis.Client
	memCache    map[string]memItem
	mu          sync.RWMutex
}

type memItem struct {
	resp      CachedResponse
	expiresAt time.Time
}

func NewCacheMiddleware(rdb *redis.Client) *CacheMiddleware {
	return &CacheMiddleware{
		redisClient: rdb,
		memCache:    make(map[string]memItem),
	}
}

func (c *CacheMiddleware) BuildCacheKey(r *http.Request) string {
	return fmt.Sprintf("cache:%s:%s", r.Method, r.URL.RequestURI())
}

func (c *CacheMiddleware) Get(ctx context.Context, key string) (*CachedResponse, bool) {
	if c.redisClient != nil {
		val, err := c.redisClient.Get(ctx, key).Bytes()
		if err == nil {
			var resp CachedResponse
			if err := json.Unmarshal(val, &resp); err == nil {
				return &resp, true
			}
		}
	}

	c.mu.RLock()
	defer c.mu.RUnlock()
	item, ok := c.memCache[key]
	if ok && time.Now().Before(item.expiresAt) {
		return &item.resp, true
	}
	return nil, false
}

func (c *CacheMiddleware) Set(ctx context.Context, key string, resp CachedResponse, ttl time.Duration) {
	if ttl <= 0 {
		return
	}

	data, err := json.Marshal(resp)
	if err == nil && c.redisClient != nil {
		c.redisClient.Set(ctx, key, data, ttl)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.memCache[key] = memItem{
		resp:      resp,
		expiresAt: time.Now().Add(ttl),
	}
}

type ResponseRecorder struct {
	http.ResponseWriter
	StatusCode int
	Body       bytes.Buffer
}

func (r *ResponseRecorder) WriteHeader(statusCode int) {
	r.StatusCode = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}

func (r *ResponseRecorder) Write(b []byte) (int, error) {
	if r.StatusCode == 0 {
		r.StatusCode = http.StatusOK
	}
	r.Body.Write(b)
	return r.ResponseWriter.Write(b)
}
