package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"api-gateway/config"
	"api-gateway/dashboard"
	"api-gateway/gateway"
	"api-gateway/loadbalancer"
	"api-gateway/middleware"

	"github.com/redis/go-redis/v9"
)

func main() {
	cfg, err := config.LoadConfig("")
	if err != nil {
		log.Fatalf("Failed to load gateway config: %v", err)
	}

	log.Println("==========================================================")
	log.Printf("🚀 Starting OmniGateway API Gateway (Port: %d)\n", cfg.Port)
	log.Println("==========================================================")

	// Initialize Redis Client
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       0,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Printf("⚠️ Redis ping failed (%v). Falling back to in-memory mode.\n", err)
		rdb = nil
	} else {
		log.Printf("✅ Connected to Redis at %s\n", cfg.RedisAddr)
	}

	// Initialize Load Balancer & Start Active Health Checker (check every 5s)
	lb := loadbalancer.NewLoadBalancer()
	lbCtx, cancelLB := context.WithCancel(context.Background())
	defer cancelLB()
	lb.StartHealthChecker(lbCtx, 5*time.Second)

	// Create Gateway Instance
	gw := gateway.NewGateway(cfg, lb, rdb)
	handlerWithCORS := middleware.CORS(gw)

	// Create Dashboard Handler
	dashHandler := dashboard.NewHandler(cfg.JWTSecret, lb)
	dashMux := http.NewServeMux()
	dashHandler.RegisterRoutes(dashMux, "dashboard/static")
	dashHandlerWithCORS := middleware.CORS(dashMux)

	// Start Dashboard Server
	dashServer := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.MetricsPort),
		Handler:      dashHandlerWithCORS,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 0, // 0 for SSE long polling
	}

	go func() {
		log.Printf("📊 Dashboard Control Center active at http://localhost:%d/dashboard/\n", cfg.MetricsPort)
		if err := dashServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("Dashboard server error: %v\n", err)
		}
	}()

	// Start API Gateway Core Server
	gwServer := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Port),
		Handler:      handlerWithCORS,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}

	go func() {
		log.Printf("🌐 Gateway Proxy listening at http://localhost:%d/\n", cfg.Port)
		if err := gwServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("Gateway server error: %v\n", err)
		}
	}()

	// Graceful Shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down Gateway gracefully...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	gwServer.Shutdown(shutdownCtx)
	dashServer.Shutdown(shutdownCtx)
	log.Println("Gateway stopped cleanly.")
}
