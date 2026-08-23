package dashboard

import (
	"embed"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"api-gateway/dashboard/components"
	"api-gateway/loadbalancer"
	"api-gateway/metrics"
	"api-gateway/middleware"
)

// Handler serves Templ dashboard components and real-time SSE streams & metrics APIs.
type Handler struct {
	gatewaySecret string
	lb            *loadbalancer.LoadBalancer
}

func NewHandler(secret string, lb *loadbalancer.LoadBalancer) *Handler {
	return &Handler{
		gatewaySecret: secret,
		lb:            lb,
	}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux, staticDir string) {
	// Serve CSS and JS static files
	fs := http.FileServer(http.Dir(staticDir))
	mux.Handle("/dashboard/style.css", http.StripPrefix("/dashboard/", fs))
	mux.Handle("/dashboard/app.js", http.StripPrefix("/dashboard/", fs))

	// Serve Templ Component Page on /dashboard/
	mux.HandleFunc("/dashboard/", h.handleDashboardPage)

	mux.HandleFunc("/api/dashboard/stats", h.handleStats)
	mux.HandleFunc("/api/dashboard/token", h.handleToken)
	mux.HandleFunc("/api/dashboard/events", h.handleEvents)
	mux.HandleFunc("/api/dashboard/instances", h.handleInstances)

	// Redirect root to dashboard
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/dashboard/", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	})
}

func (h *Handler) handleDashboardPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/dashboard/" && r.URL.Path != "/dashboard" {
		http.NotFound(w, r)
		return
	}

	summary := metrics.GetStore().GetSummary()
	instances := metrics.GetStore().GetInstances()

	props := components.DashboardProps{
		Title:     "OmniGateway - Templ Component Control Center",
		Summary:   summary,
		Instances: instances,
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := components.Page(props).Render(r.Context(), w); err != nil {
		http.Error(w, fmt.Sprintf("Failed to render templ component: %v", err), http.StatusInternalServerError)
	}
}

func (h *Handler) handleStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	summary := metrics.GetStore().GetSummary()
	json.NewEncoder(w).Encode(summary)
}

func (h *Handler) handleInstances(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	instances := metrics.GetStore().GetInstances()
	json.NewEncoder(w).Encode(instances)
}

func (h *Handler) handleToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	username := r.URL.Query().Get("username")
	if username == "" {
		username = "demo-admin"
	}
	role := r.URL.Query().Get("role")
	if role == "" {
		role = "admin"
	}

	token, expires, err := middleware.GenerateToken(username, role, h.gatewaySecret)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"token":      token,
		"expires_at": expires.Format(time.RFC3339),
		"type":       "Bearer",
		"username":   username,
	})
}

func (h *Handler) handleEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusBadRequest)
		return
	}

	store := metrics.GetStore()
	logChan, unsubscribe := store.SubscribeLogs()
	defer unsubscribe()

	// Send initial snapshot
	initialLogs := store.GetRecentLogs()
	initialSummary := store.GetSummary()
	initialInstances := store.GetInstances()

	snapshotData, _ := json.Marshal(map[string]interface{}{
		"type":      "snapshot",
		"logs":      initialLogs,
		"summary":   initialSummary,
		"instances": initialInstances,
	})
	fmt.Fprintf(w, "data: %s\n\n", snapshotData)
	flusher.Flush()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case logEv, ok := <-logChan:
			if !ok {
				return
			}
			eventData, _ := json.Marshal(map[string]interface{}{
				"type":      "log_event",
				"log":       logEv,
				"summary":   store.GetSummary(),
				"instances": store.GetInstances(),
			})
			fmt.Fprintf(w, "data: %s\n\n", eventData)
			flusher.Flush()
		case <-ticker.C:
			pulseData, _ := json.Marshal(map[string]interface{}{
				"type":      "heartbeat",
				"summary":   store.GetSummary(),
				"instances": store.GetInstances(),
			})
			fmt.Fprintf(w, "data: %s\n\n", pulseData)
			flusher.Flush()
		}
	}
}

var _ = embed.FS{}
