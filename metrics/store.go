package metrics

import (
	"encoding/json"
	"sync"
	"time"
)

type LogEvent struct {
	ID         string    `json:"id"`
	Timestamp  time.Time `json:"timestamp"`
	ClientIP   string    `json:"client_ip"`
	Method     string    `json:"method"`
	Path       string    `json:"path"`
	RouteID    string    `json:"route_id"`
	Service    string    `json:"service"`
	TargetURL  string    `json:"target_url"`
	StatusCode int       `json:"status_code"`
	LatencyMs  float64   `json:"latency_ms"`
	AuthUser   string    `json:"auth_user"`
	CacheHit   bool      `json:"cache_hit"`
	RateLimited bool     `json:"rate_limited"`
	Error      string    `json:"error,omitempty"`
}

type ServiceInstanceStatus struct {
	URL        string    `json:"url"`
	Service    string    `json:"service"`
	Healthy    bool      `json:"healthy"`
	ActiveReqs int64     `json:"active_reqs"`
	TotalReqs  int64     `json:"total_reqs"`
	AvgLatency float64   `json:"avg_latency_ms"`
	LastCheck  time.Time `json:"last_check"`
}

type SystemSummary struct {
	TotalRequests    int64   `json:"total_requests"`
	SuccessCount     int64   `json:"success_count"`
	ClientErrCount   int64   `json:"client_err_count"`
	ServerErrCount   int64   `json:"server_err_count"`
	RateLimitDrops   int64   `json:"rate_limit_drops"`
	CacheHits        int64   `json:"cache_hits"`
	CacheMisses      int64   `json:"cache_misses"`
	AvgLatencyMs     float64 `json:"avg_latency_ms"`
	CurrentRPS       float64 `json:"current_rps"`
	ActiveInstances  int     `json:"active_instances"`
	TotalInstances   int     `json:"total_instances"`
}

type Store struct {
	mu              sync.RWMutex
	summary         SystemSummary
	recentLogs      []LogEvent
	instances       map[string]*ServiceInstanceStatus
	logClients      map[chan LogEvent]bool
	metricsClients  map[chan SystemSummary]bool
	recentReqTimes  []time.Time
	totalLatencySum float64
}

var globalStore *Store
var once sync.Once

func GetStore() *Store {
	once.Do(func() {
		globalStore = &Store{
			instances:      make(map[string]*ServiceInstanceStatus),
			logClients:     make(map[chan LogEvent]bool),
			metricsClients: make(map[chan SystemSummary]bool),
			recentLogs:     make([]LogEvent, 0, 100),
		}
	})
	return globalStore
}

func (s *Store) RecordLog(event LogEvent) {
	s.mu.Lock()

	s.summary.TotalRequests++
	if event.StatusCode >= 200 && event.StatusCode < 400 {
		s.summary.SuccessCount++
	} else if event.StatusCode == 429 {
		s.summary.RateLimitDrops++
		s.summary.ClientErrCount++
	} else if event.StatusCode >= 400 && event.StatusCode < 500 {
		s.summary.ClientErrCount++
	} else if event.StatusCode >= 500 {
		s.summary.ServerErrCount++
	}

	if event.CacheHit {
		s.summary.CacheHits++
	} else if event.Method == "GET" && !event.RateLimited && event.StatusCode < 400 {
		s.summary.CacheMisses++
	}

	s.totalLatencySum += event.LatencyMs
	if s.summary.TotalRequests > 0 {
		s.summary.AvgLatencyMs = s.totalLatencySum / float64(s.summary.TotalRequests)
	}

	s.recentReqTimes = append(s.recentReqTimes, time.Now())
	// Keep recent reqs within 5 seconds to calculate RPS
	now := time.Now()
	cutoff := now.Add(-5 * time.Second)
	idx := 0
	for i, t := range s.recentReqTimes {
		if t.After(cutoff) {
			idx = i
			break
		}
	}
	s.recentReqTimes = s.recentReqTimes[idx:]
	s.summary.CurrentRPS = float64(len(s.recentReqTimes)) / 5.0

	// Store log in ring buffer (max 100)
	if len(s.recentLogs) >= 100 {
		s.recentLogs = s.recentLogs[1:]
	}
	s.recentLogs = append(s.recentLogs, event)

	// Broadcast log event to SSE subscribers
	for ch := range s.logClients {
		select {
		case ch <- event:
		default:
		}
	}

	s.mu.Unlock()
}

func (s *Store) UpdateInstanceHealth(url, service string, healthy bool, activeReqs, totalReqs int64, latencyMs float64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	inst, exists := s.instances[url]
	if !exists {
		inst = &ServiceInstanceStatus{
			URL:     url,
			Service: service,
		}
		s.instances[url] = inst
	}

	inst.Healthy = healthy
	inst.ActiveReqs = activeReqs
	inst.TotalReqs = totalReqs
	inst.AvgLatency = latencyMs
	inst.LastCheck = time.Now()

	active := 0
	for _, i := range s.instances {
		if i.Healthy {
			active++
		}
	}
	s.summary.TotalInstances = len(s.instances)
	s.summary.ActiveInstances = active
}

func (s *Store) GetSummary() SystemSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.summary
}

func (s *Store) GetRecentLogs() []LogEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	logsCopy := make([]LogEvent, len(s.recentLogs))
	copy(logsCopy, s.recentLogs)
	return logsCopy
}

func (s *Store) GetInstances() []ServiceInstanceStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]ServiceInstanceStatus, 0, len(s.instances))
	for _, inst := range s.instances {
		list = append(list, *inst)
	}
	return list
}

func (s *Store) SubscribeLogs() (chan LogEvent, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := make(chan LogEvent, 50)
	s.logClients[ch] = true
	unsubscribe := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.logClients, ch)
		close(ch)
	}
	return ch, unsubscribe
}

func (e LogEvent) ToJSON() string {
	b, _ := json.Marshal(e)
	return string(b)
}
