package loadbalancer

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"api-gateway/metrics"
)

type ServicePool struct {
	ServiceName string
	Instances   []*Instance
	rrIndex     uint64
	mu          sync.RWMutex
}

type LoadBalancer struct {
	pools map[string]*ServicePool
	mu    sync.RWMutex
}

func NewLoadBalancer() *LoadBalancer {
	return &LoadBalancer{
		pools: make(map[string]*ServicePool),
	}
}

func (lb *LoadBalancer) AddServicePool(serviceName string, urls []string) {
	lb.mu.Lock()
	defer lb.mu.Unlock()

	instances := make([]*Instance, 0, len(urls))
	for _, u := range urls {
		instances = append(instances, NewInstance(u, serviceName))
	}

	lb.pools[serviceName] = &ServicePool{
		ServiceName: serviceName,
		Instances:   instances,
	}
}

func (lb *LoadBalancer) NextInstance(serviceName string) (*Instance, error) {
	lb.mu.RLock()
	pool, exists := lb.pools[serviceName]
	lb.mu.RUnlock()

	if !exists || len(pool.Instances) == 0 {
		return nil, fmt.Errorf("no instances registered for service: %s", serviceName)
	}

	pool.mu.RLock()
	defer pool.mu.RUnlock()

	total := len(pool.Instances)
	// Try Round Robin finding healthy instance
	for i := 0; i < total; i++ {
		idx := atomic.AddUint64(&pool.rrIndex, 1) % uint64(total)
		inst := pool.Instances[idx]
		if inst.IsHealthy() {
			return inst, nil
		}
	}

	// If no healthy instance found, pick the one with lowest active requests as fallback
	var best *Instance
	minActive := int64(1<<63 - 1)
	for _, inst := range pool.Instances {
		active := atomic.LoadInt64(&inst.ActiveRequests)
		if active < minActive {
			minActive = active
			best = inst
		}
	}

	if best != nil {
		return best, nil
	}

	return nil, fmt.Errorf("all instances down for service: %s", serviceName)
}

func (lb *LoadBalancer) StartHealthChecker(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		for {
			select {
			case <-ctx.Done():
				ticker.Stop()
				return
			case <-ticker.C:
				lb.checkAllInstances()
			}
		}
	}()
	// Run an immediate check on startup
	go lb.checkAllInstances()
}

func (lb *LoadBalancer) checkAllInstances() {
	lb.mu.RLock()
	poolsCopy := make([]*ServicePool, 0, len(lb.pools))
	for _, pool := range lb.pools {
		poolsCopy = append(poolsCopy, pool)
	}
	lb.mu.RUnlock()

	client := &http.Client{
		Timeout: 2 * time.Second,
	}

	store := metrics.GetStore()

	for _, pool := range poolsCopy {
		pool.mu.RLock()
		instances := pool.Instances
		pool.mu.RUnlock()

		for _, inst := range instances {
			go func(instance *Instance) {
				healthURL := instance.URL + "/health"
				start := time.Now()
				resp, err := client.Get(healthURL)
				latency := time.Since(start).Seconds() * 1000.0

				healthy := false
				if err == nil && resp != nil {
					if resp.StatusCode >= 200 && resp.StatusCode < 400 {
						healthy = true
					}
					resp.Body.Close()
				}

				instance.SetHealth(healthy)
				isH, active, total, avgLat := instance.GetStats()
				store.UpdateInstanceHealth(instance.URL, instance.Service, isH, active, total, avgLat)
				_ = latency
			}(inst)
		}
	}
}

func (lb *LoadBalancer) GetAllPools() map[string][]*Instance {
	lb.mu.RLock()
	defer lb.mu.RUnlock()

	res := make(map[string][]*Instance)
	for name, pool := range lb.pools {
		pool.mu.RLock()
		insts := make([]*Instance, len(pool.Instances))
		copy(insts, pool.Instances)
		pool.mu.RUnlock()
		res[name] = insts
	}
	return res
}
