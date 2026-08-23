package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"
)

type Response struct {
	Service     string      `json:"service"`
	Instance    string      `json:"instance"`
	Port        int         `json:"port"`
	Timestamp   time.Time   `json:"timestamp"`
	Message     string      `json:"message"`
	RequestPath string      `json:"request_path"`
	AuthUser    string      `json:"auth_user,omitempty"`
	Data        interface{} `json:"data,omitempty"`
}

func main() {
	serviceType := flag.String("service", "A", "Service type: A (Users), B (Orders), C (Analytics)")
	port := flag.Int("port", 8081, "Port to listen on")
	flag.Parse()

	if envPort := os.Getenv("PORT"); envPort != "" {
		fmt.Sscanf(envPort, "%d", port)
	}
	if envService := os.Getenv("SERVICE_TYPE"); envService != "" {
		*serviceType = envService
	}

	instanceID := fmt.Sprintf("Service-%s-Port-%d", *serviceType, *port)
	mux := http.NewServeMux()

	// Health Check Endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":   "UP",
			"service":  *serviceType,
			"instance": instanceID,
			"port":     *port,
			"time":     time.Now(),
		})
	})

	// Service Endpoints
	switch *serviceType {
	case "A", "users", "User Service":
		registerUserService(mux, instanceID, *port)
	case "B", "orders", "Order Service":
		registerOrderService(mux, instanceID, *port)
	case "C", "analytics", "Analytics Service":
		registerAnalyticsService(mux, instanceID, *port)
	default:
		registerUserService(mux, instanceID, *port)
	}

	log.Printf("🚀 Microservice [%s] listening on http://0.0.0.0:%d (Instance ID: %s)\n", *serviceType, *port, instanceID)
	if err := http.ListenAndServe(fmt.Sprintf(":%d", *port), mux); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, r *http.Request, instance string, port int, serviceName string, msg string, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Backend-Instance", instance)
	w.Header().Set("X-Backend-Port", fmt.Sprintf("%d", port))

	resp := Response{
		Service:     serviceName,
		Instance:    instance,
		Port:        port,
		Timestamp:   time.Now(),
		Message:     msg,
		RequestPath: r.URL.Path,
		AuthUser:    r.Header.Get("X-Auth-User"),
		Data:        data,
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(resp)
}

func registerUserService(mux *http.ServeMux, instance string, port int) {
	mux.HandleFunc("/api/v1/users/profile", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, instance, port, "Service A (User Service)", "User profile retrieved successfully", map[string]interface{}{
			"id":        "usr_99218",
			"name":      "Alex Mercer",
			"email":     "alex.mercer@api-gateway.io",
			"role":      "Senior Architect",
			"status":    "ACTIVE",
			"joined_at": "2024-01-15T08:30:00Z",
		})
	})

	mux.HandleFunc("/api/v1/users/list", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, instance, port, "Service A (User Service)", "Users list retrieved", []map[string]interface{}{
			{"id": "usr_001", "name": "Sarah Connor", "role": "Admin"},
			{"id": "usr_002", "name": "John Doe", "role": "Developer"},
			{"id": "usr_003", "name": "Elena Rostova", "role": "DevOps Engineer"},
		})
	})
}

func registerOrderService(mux *http.ServeMux, instance string, port int) {
	mux.HandleFunc("/api/v1/orders/history", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, instance, port, "Service B (Order Service)", "Order history loaded", map[string]interface{}{
			"total_orders": 3,
			"orders": []map[string]interface{}{
				{"order_id": "ord_7710", "total": 149.99, "status": "DELIVERED", "date": "2026-08-20"},
				{"order_id": "ord_7711", "total": 89.50, "status": "SHIPPED", "date": "2026-08-22"},
				{"order_id": "ord_7712", "total": 299.00, "status": "PROCESSING", "date": "2026-08-23"},
			},
		})
	})

	mux.HandleFunc("/api/v1/orders/create", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, instance, port, "Service B (Order Service)", "Order created successfully", map[string]interface{}{
			"order_id": fmt.Sprintf("ord_%d", time.Now().Unix()),
			"status":   "CREATED",
			"message":  "Order pushed to queue",
		})
	})
}

func registerAnalyticsService(mux *http.ServeMux, instance string, port int) {
	mux.HandleFunc("/api/v1/analytics/overview", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, instance, port, "Service C (Analytics Service)", "System analytics snapshot", map[string]interface{}{
			"system_health":   "100%",
			"active_nodes":    6,
			"data_ingested_gb": 42.8,
			"queries_per_sec": 1250,
			"uptime_days":     45,
		})
	})

	mux.HandleFunc("/api/v1/analytics/realtime", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, instance, port, "Service C (Analytics Service)", "Real-time stream metrics", map[string]interface{}{
			"cpu_usage_pct":    24.5,
			"memory_usage_pct": 38.2,
			"net_in_mbps":      14.2,
			"net_out_mbps":     88.6,
		})
	})
}
