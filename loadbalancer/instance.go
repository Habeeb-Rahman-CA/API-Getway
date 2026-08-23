package loadbalancer

import (
	"sync"
	"sync/atomic"
	"time"
)

type Instance struct {
	URL                string
	Service            string
	Healthy            bool
	ActiveRequests     int64
	TotalRequests      int64
	TotalLatencyMs     float64
	ConsecutiveFailures int32
	LastChecked        time.Time
	mu                 sync.RWMutex
}

func NewInstance(url, service string) *Instance {
	return &Instance{
		URL:         url,
		Service:     service,
		Healthy:     true,
		LastChecked: time.Now(),
	}
}

func (i *Instance) IncrementActive() {
	atomic.AddInt64(&i.ActiveRequests, 1)
	atomic.AddInt64(&i.TotalRequests, 1)
}

func (i *Instance) DecrementActive(latencyMs float64) {
	atomic.AddInt64(&i.ActiveRequests, -1)
	i.mu.Lock()
	i.TotalLatencyMs += latencyMs
	i.mu.Unlock()
}

func (i *Instance) SetHealth(healthy bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.Healthy = healthy
	i.LastChecked = time.Now()
	if healthy {
		i.ConsecutiveFailures = 0
	} else {
		i.ConsecutiveFailures++
	}
}

func (i *Instance) IsHealthy() bool {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.Healthy
}

func (i *Instance) GetStats() (healthy bool, active, total int64, avgLatency float64) {
	i.mu.RLock()
	defer i.mu.RUnlock()
	healthy = i.Healthy
	active = atomic.LoadInt64(&i.ActiveRequests)
	total = atomic.LoadInt64(&i.TotalRequests)
	if total > 0 {
		avgLatency = i.TotalLatencyMs / float64(total)
	}
	return
}
