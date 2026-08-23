package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"time"

	"api-gateway/config"
	"api-gateway/loadbalancer"
	"api-gateway/metrics"
	"api-gateway/middleware"

	"github.com/redis/go-redis/v9"
)

type Gateway struct {
	cfg          *config.GatewayConfig
	router       *Router
	loadBalancer *loadbalancer.LoadBalancer
	authMW       *middleware.AuthMiddleware
	rateLimiter  *middleware.RateLimiter
	cacheMW      *middleware.CacheMiddleware
}

func NewGateway(cfg *config.GatewayConfig, lb *loadbalancer.LoadBalancer, rdb *redis.Client) *Gateway {
	for _, route := range cfg.Routes {
		lb.AddServicePool(route.Service, route.UpstreamURLs)
	}

	return &Gateway{
		cfg:          cfg,
		router:       NewRouter(cfg.Routes),
		loadBalancer: lb,
		authMW:       middleware.NewAuthMiddleware(cfg.JWTSecret, cfg.APIKeys),
		rateLimiter:  middleware.NewRateLimiter(rdb),
		cacheMW:      middleware.NewCacheMiddleware(rdb),
	}
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	// 1. Correlation & Client Info
	requestID := r.Header.Get("X-Request-ID")
	if requestID == "" {
		requestID = middleware.GenerateRequestID()
	}
	w.Header().Set("X-Request-ID", requestID)

	clientIP := middleware.GetClientIP(r)

	// 2. Match Route
	route, matched := g.router.Match(r)
	if !matched {
		g.writeError(w, r, http.StatusNotFound, "ROUTE_NOT_FOUND", "No matching API route found for request path", start, "", "none", "", false, false)
		return
	}

	// 3. Authentication Check
	authUser := "anonymous"
	if route.RequiresAuth {
		user, valid, errMsg := g.authMW.ValidateRequest(r)
		if !valid {
			g.writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", errMsg, start, "", route.ID, route.Service, false, false)
			return
		}
		authUser = user
	}

	// 4. Rate Limiting Check
	limiterID := clientIP + ":" + authUser + ":" + route.ID
	rlResult := g.rateLimiter.CheckRateLimit(r.Context(), limiterID, route.RateLimit, route.GetRateLimitWindowDuration())

	w.Header().Set("X-RateLimit-Limit", strconv.Itoa(rlResult.Limit))
	w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(rlResult.Remaining))
	w.Header().Set("X-RateLimit-Reset", strconv.Itoa(rlResult.ResetSecs))

	if !rlResult.Allowed {
		w.Header().Set("Retry-After", strconv.Itoa(rlResult.ResetSecs))
		g.writeError(w, r, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Rate limit exceeded for client. Please slow down.", start, authUser, route.ID, route.Service, false, true)
		return
	}

	// 5. Cache Check for GET requests
	cacheKey := g.cacheMW.BuildCacheKey(r)
	bypassCache := strings.EqualFold(r.Header.Get("X-Bypass-Cache"), "true")

	if r.Method == "GET" && route.EnableCache && !bypassCache {
		if cached, ok := g.cacheMW.Get(r.Context(), cacheKey); ok {
			for k, values := range cached.Headers {
				for _, v := range values {
					w.Header().Add(k, v)
				}
			}
			w.Header().Set("X-Cache", "HIT")
			w.Header().Set("X-Request-ID", requestID)
			w.WriteHeader(cached.StatusCode)
			w.Write(cached.Body)

			latency := time.Since(start).Seconds() * 1000.0
			metrics.GetStore().RecordLog(metrics.LogEvent{
				ID:          requestID,
				Timestamp:   time.Now(),
				ClientIP:    clientIP,
				Method:      r.Method,
				Path:        r.URL.Path,
				RouteID:     route.ID,
				Service:     route.Service,
				TargetURL:   "CACHE",
				StatusCode:  cached.StatusCode,
				LatencyMs:   latency,
				AuthUser:    authUser,
				CacheHit:    true,
				RateLimited: false,
			})
			return
		}
	}
	w.Header().Set("X-Cache", "MISS")

	// 6. Load Balancer Instance Selection
	instance, err := g.loadBalancer.NextInstance(route.Service)
	if err != nil {
		g.writeError(w, r, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", fmt.Sprintf("Upstream service unavailable: %v", err), start, authUser, route.ID, route.Service, false, false)
		return
	}

	// 7. Proxy Request to Upstream Instance
	targetURL, parseErr := url.Parse(instance.URL)
	if parseErr != nil {
		g.writeError(w, r, http.StatusInternalServerError, "GATEWAY_ERROR", "Invalid target URL configuration", start, authUser, route.ID, route.Service, false, false)
		return
	}

	instance.IncrementActive()
	proxyStart := time.Now()

	proxy := httputil.NewSingleHostReverseProxy(targetURL)
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.Header.Set("X-Forwarded-Host", r.Host)
		req.Header.Set("X-Forwarded-For", clientIP)
		req.Header.Set("X-Request-ID", requestID)
		req.Header.Set("X-Gateway-Route", route.ID)
		req.Header.Set("X-Auth-User", authUser)

		if route.StripPrefix {
			req.URL.Path = strings.TrimPrefix(req.URL.Path, route.PathPrefix)
			if !strings.HasPrefix(req.URL.Path, "/") {
				req.URL.Path = "/" + req.URL.Path
			}
		}
	}

	// Buffer response for logging and caching
	rec := &middleware.ResponseRecorder{
		ResponseWriter: w,
		StatusCode:     http.StatusOK,
	}

	proxy.ErrorHandler = func(rw http.ResponseWriter, req *http.Request, e error) {
		instance.SetHealth(false)
		g.writeError(rw, req, http.StatusBadGateway, "BAD_GATEWAY", fmt.Sprintf("Failed to connect to backend instance %s: %v", instance.URL, e), start, authUser, route.ID, route.Service, false, false)
	}

	proxy.ServeHTTP(rec, r)

	latency := time.Since(proxyStart).Seconds() * 1000.0
	instance.DecrementActive(latency)

	// Save to cache if GET and success
	if r.Method == "GET" && route.EnableCache && rec.StatusCode == http.StatusOK {
		headersCopy := make(map[string][]string)
		for k, v := range rec.Header() {
			headersCopy[k] = v
		}
		g.cacheMW.Set(context.Background(), cacheKey, middleware.CachedResponse{
			StatusCode: rec.StatusCode,
			Headers:    headersCopy,
			Body:       rec.Body.Bytes(),
		}, route.GetCacheTTLDuration())
	}

	// Record structured log
	metrics.GetStore().RecordLog(metrics.LogEvent{
		ID:          requestID,
		Timestamp:   time.Now(),
		ClientIP:    clientIP,
		Method:      r.Method,
		Path:        r.URL.Path,
		RouteID:     route.ID,
		Service:     route.Service,
		TargetURL:   instance.URL,
		StatusCode:  rec.StatusCode,
		LatencyMs:   latency,
		AuthUser:    authUser,
		CacheHit:    false,
		RateLimited: false,
	})
}

func (g *Gateway) writeError(w http.ResponseWriter, r *http.Request, code int, errCode, message string, start time.Time, authUser, routeID, service string, cacheHit, rateLimited bool) {
	latency := time.Since(start).Seconds() * 1000.0
	clientIP := middleware.GetClientIP(r)
	requestID := w.Header().Get("X-Request-ID")

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)

	errResp := map[string]interface{}{
		"error": map[string]interface{}{
			"code":       errCode,
			"message":    message,
			"status":     code,
			"request_id": requestID,
			"timestamp":  time.Now().Format(time.RFC3339),
		},
	}
	json.NewEncoder(w).Encode(errResp)

	metrics.GetStore().RecordLog(metrics.LogEvent{
		ID:          requestID,
		Timestamp:   time.Now(),
		ClientIP:    clientIP,
		Method:      r.Method,
		Path:        r.URL.Path,
		RouteID:     routeID,
		Service:     service,
		TargetURL:   "NONE",
		StatusCode:  code,
		LatencyMs:   latency,
		AuthUser:    authUser,
		CacheHit:    cacheHit,
		RateLimited: rateLimited,
		Error:       message,
	})
}

// GenerateAuthToken generates a JWT token for testing/demo
func (g *Gateway) GenerateAuthToken(username, role string) (string, time.Time, error) {
	return middleware.GenerateToken(username, role, g.cfg.JWTSecret)
}

func ReadRequestBody(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return nil, nil
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	r.Body = io.NopCloser(bytes.NewBuffer(body))
	return body, nil
}
