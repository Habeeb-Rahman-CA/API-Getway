# 🌐 OmniGateway - Tiny API Gateway in Go + Redis + Docker + Nginx

**OmniGateway** is a production-ready, distributed API Gateway built in **Go**, powered by **Redis** for state management, containerized with **Docker/Podman**, and fronted by **Nginx Ingress**.

```
                          ┌── Service A (User Service)  [Instance 1: 8081, Instance 2: 8082]
Client ──► Nginx / Ingress ──► Go API Gateway (8080) ──┼── Service B (Order Service) [Instance 1: 8083, Instance 2: 8084]
            (Port 8000)       (Routing, Auth,       └── Service C (Analytics)     [Instance 1: 8085, Instance 2: 8086]
                               Cache, Limiter, LB)
                              └───────► Redis (6379) (Cache & Rate Limit state)
```

---

## ✨ Features Implemented

1. **🔀 Dynamic Routing Engine (`gateway/route.go`, `gateway/gateway.go`)**:
   - URL path prefix matching (`/api/v1/users`, `/api/v1/orders`, `/api/v1/analytics`).
   - Configurable strip prefix, HTTP method filters, and route metadata.

2. **🔐 Authentication & Security (`middleware/auth.go`)**:
   - **JWT Validation**: Standard `Authorization: Bearer <token>` token verification.
   - **API Key Authentication**: Header `X-API-Key` or query parameter validation.
   - Built-in Token Issuer endpoint (`/api/dashboard/token`) for easy sandbox testing.

3. **⚡ Redis Rate Limiting (`middleware/ratelimit.go`)**:
   - Redis-backed **Sliding Window** rate limiter.
   - Returns standard headers (`X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset`).
   - Rejects excess requests with `HTTP 429 Too Many Requests`.

4. **🚀 Redis GET Response Caching (`middleware/cache.go`)**:
   - High-performance response caching for `GET` requests in Redis with configurable TTLs.
   - Attaches `X-Cache: HIT` or `X-Cache: MISS` headers.
   - Header `X-Bypass-Cache: true` forces upstream proxying.

5. **⚖ Active Upstream Load Balancing (`loadbalancer/`)**:
   - Round-Robin distribution across active backend service instances.
   - **Active Health Checker**: Background ticker checking `/health` on all instances every 5 seconds. Automatically evicts unhealthy instances and restores recovered ones!

6. **📊 Structured Logging & Tracing (`middleware/logger.go`, `metrics/store.go`)**:
   - Unique correlation ID (`X-Request-ID`) attached to every request.
   - Real-time Server-Sent Events (SSE) log stream for live monitoring.

7. **💎 Glassmorphic Control Dashboard UI (`dashboard/static/`)**:
   - Real-time metrics visualization (RPS, Latency, Cache Hit %, Rate Limit drops).
   - Live Architecture Topology map showing active microservice pods.
   - **Interactive API Playground**: Send requests, test JWT, trigger rate limits, inspect response headers & JSON body.
   - Strictly adheres to Flaticon UIcons design standard (no emojis used).

8. **🐳 Docker & Nginx Ingress (`docker-compose.yml`, `nginx/nginx.conf`)**:
   - Multi-container architecture orchestrating Redis, Go Gateway, Nginx, and multi-instance microservices.

---

## 🚀 Quick Start (Local Run)

### 1. Start Microservice Instances & Gateway
In a terminal window, run:

```bash
# Start backend microservices (Services A, B, C)
export PATH=$PATH:/home/habrmnc/.local/go/bin

# Start Service A instances
go run services/main.go -service=A -port=8081 &
go run services/main.go -service=A -port=8082 &

# Start Service B instances
go run services/main.go -service=B -port=8083 &
go run services/main.go -service=B -port=8084 &

# Start Service C instances
go run services/main.go -service=C -port=8085 &
go run services/main.go -service=C -port=8086 &

# Start Go Gateway (Proxy on :8080, Dashboard on :8090)
go run main.go
```

### 2. Access Web Dashboard
Open your browser and navigate to:
👉 **[http://localhost:8090/dashboard/](http://localhost:8090/dashboard/)**

---

## 🐳 Docker / Podman Orchestration

To run the complete system with Nginx Ingress and Redis using Docker Compose:

```bash
docker-compose up --build
# or with podman
podman-compose up --build
```

- **Nginx Ingress**: `http://localhost:8000/`
- **Go Gateway Proxy**: `http://localhost:8080/`
- **Control Dashboard UI**: `http://localhost:8090/dashboard/`

---

## 🧪 Automated Integration Tests

Run the included test script to verify routing, JWT auth, API key auth, caching, rate limiting, and load balancing:

```bash
./scripts/test_gateway.sh
```

---

## 📡 API Endpoints Matrix

| Route | Method | Auth Required | Cache | Rate Limit | Target Upstream |
|-------|--------|---------------|-------|------------|-----------------|
| `/api/v1/users/profile` | `GET` | Yes (JWT/API Key) | 15s | 15 req/min | Service A (8081, 8082) |
| `/api/v1/users/list` | `GET` | Yes (JWT/API Key) | 15s | 15 req/min | Service A (8081, 8082) |
| `/api/v1/orders/history` | `GET` | Yes (API Key) | Disabled | 10 req/min | Service B (8083, 8084) |
| `/api/v1/orders/create` | `POST` | Yes (API Key) | Disabled | 10 req/min | Service B (8083, 8084) |
| `/api/v1/analytics/overview` | `GET` | No (Public) | 10s | 30 req/min | Service C (8085, 8086) |
