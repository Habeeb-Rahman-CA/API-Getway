package config

import (
	"encoding/json"
	"os"
	"time"
)

type RouteConfig struct {
	ID             string        `json:"id"`
	PathPrefix     string        `json:"path_prefix"`
	StripPrefix    bool          `json:"strip_prefix"`
	Service        string        `json:"service"`
	UpstreamURLs   []string      `json:"upstream_urls"`
	RequiresAuth   bool          `json:"requires_auth"`
	RateLimit      int           `json:"rate_limit"`      // requests per window
	RateLimitWindow string       `json:"rate_limit_window"` // e.g. "1m"
	EnableCache    bool          `json:"enable_cache"`
	CacheTTL       string        `json:"cache_ttl"`       // e.g. "30s"
	AllowedMethods []string      `json:"allowed_methods"`
}

type GatewayConfig struct {
	Port         int           `json:"port"`
	MetricsPort  int           `json:"metrics_port"`
	RedisAddr    string        `json:"redis_addr"`
	RedisPassword string       `json:"redis_password"`
	JWTSecret    string        `json:"jwt_secret"`
	APIKeys      []string      `json:"api_keys"`
	Routes       []RouteConfig `json:"routes"`
}

func DefaultConfig() *GatewayConfig {
	return &GatewayConfig{
		Port:         8080,
		MetricsPort:  8090,
		RedisAddr:    getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword: getEnv("REDIS_PASSWORD", ""),
		JWTSecret:    getEnv("JWT_SECRET", "super-secret-jwt-key-apigateway-2026"),
		APIKeys:      []string{"gateway-demo-key-123", "premium-client-key-999"},
		Routes: []RouteConfig{
			{
				ID:              "user-service",
				PathPrefix:      "/api/v1/users",
				StripPrefix:     false,
				Service:         "Service A (User Service)",
				UpstreamURLs:    []string{"http://localhost:8081", "http://localhost:8082"},
				RequiresAuth:    true,
				RateLimit:       15,
				RateLimitWindow: "1m",
				EnableCache:     true,
				CacheTTL:        "15s",
				AllowedMethods:  []string{"GET", "POST", "PUT", "DELETE"},
			},
			{
				ID:              "order-service",
				PathPrefix:      "/api/v1/orders",
				StripPrefix:     false,
				Service:         "Service B (Order Service)",
				UpstreamURLs:    []string{"http://localhost:8083", "http://localhost:8084"},
				RequiresAuth:    true,
				RateLimit:       10,
				RateLimitWindow: "1m",
				EnableCache:     false,
				CacheTTL:        "0s",
				AllowedMethods:  []string{"GET", "POST", "DELETE"},
			},
			{
				ID:              "analytics-service",
				PathPrefix:      "/api/v1/analytics",
				StripPrefix:     false,
				Service:         "Service C (Analytics Service)",
				UpstreamURLs:    []string{"http://localhost:8085", "http://localhost:8086"},
				RequiresAuth:    false,
				RateLimit:       30,
				RateLimitWindow: "1m",
				EnableCache:     true,
				CacheTTL:        "10s",
				AllowedMethods:  []string{"GET"},
			},
		},
	}
}

func LoadConfig(path string) (*GatewayConfig, error) {
	if path == "" {
		return DefaultConfig(), nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg := &GatewayConfig{}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (r *RouteConfig) GetRateLimitWindowDuration() time.Duration {
	d, err := time.ParseDuration(r.RateLimitWindow)
	if err != nil {
		return time.Minute
	}
	return d
}

func (r *RouteConfig) GetCacheTTLDuration() time.Duration {
	d, err := time.ParseDuration(r.CacheTTL)
	if err != nil {
		return 15 * time.Second
	}
	return d
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}
