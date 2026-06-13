# API Rate Limit Gateway

[![Go Version](https://img.shields.io/badge/Go-1.21+-00ADD8?style=flat&logo=go)](https://go.dev)
[![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![GitHub Issues](https://img.shields.io/github/issues/ghalangwh-official/api-gateway)](https://github.com/ghalangwh-official/api-gateway/issues)

> Self-hosted API proxy with centralized rate limiting, quota management, caching, and observability.

---

## Problem

Third-party API costs spiral out of control. Rate limits hit unexpectedly in production. No unified view of API usage across services. Hard to test integrations without burning quota.

## Solution

API Gateway sits between your services and third-party APIs (OpenAI, Anthropic, Stripe, etc.), providing:

- ✅ **Centralized rate limiting** — Per-user, per-endpoint limits prevent abuse
- ✅ **Quota management** — Monthly caps with overage alerts
- ✅ **Request caching** — Reduce costs by caching GET requests
- ✅ **Full observability** — Prometheus metrics + structured logs
- ✅ **Circuit breakers** — Prevent cascade failures
- ✅ **Cost tracking** — See exactly how much each service costs

---

## Quick Start

### Prerequisites

- Docker & Docker Compose
- Go 1.21+ (for local development)

### Run with Docker

```bash
# Clone the repository
git clone https://github.com/ghalangwh-official/api-gateway.git
cd api-gateway

# Start all services (gateway, postgres, redis, prometheus, grafana)
docker compose up -d

# Create your first user
curl -X POST http://localhost:8080/admin/users \
  -H "Content-Type: application/json" \
  -d '{"email": "dev@example.com"}'

# Create API key
curl -X POST http://localhost:8080/admin/users/{USER_ID}/keys \
  -H "Content-Type: application/json" \
  -d '{"name": "my-app"}'
```

### Use the Gateway

```bash
# Instead of calling OpenAI directly:
# curl https://api.openai.com/v1/chat/completions ...

# Call through the gateway:
curl -X POST http://localhost:8080/v1/openai/chat/completions \
  -H "Authorization: Bearer gw_YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-4",
    "messages": [{"role": "user", "content": "Hello!"}]
  }'
```

Gateway handles rate limiting, quota checks, caching, and forwards to OpenAI.

---

## Architecture

```
Client Request
      ↓
[ API Key Auth ]
      ↓
[ Rate Limiter ] ← Redis (sliding window)
      ↓
[ Quota Checker ] ← PostgreSQL (usage tracking)
      ↓
[ Cache Lookup ] ← Redis (response cache)
      ↓
[ Circuit Breaker ] ← Prevent cascade failures
      ↓
[ Proxy to Upstream ] → OpenAI / Anthropic / etc.
      ↓
[ Log & Metrics ] → Prometheus + Logs
```

---

## Features

### V1 (Current)

- ✅ HTTP reverse proxy with middleware chain
- ✅ API key authentication (Bearer tokens)
- ✅ Distributed rate limiting (Redis sliding window)
- ✅ Monthly quota enforcement (PostgreSQL transactions)
- ✅ Response caching (Redis, configurable TTL)
- ✅ Circuit breaker (prevent upstream cascade failures)
- ✅ Prometheus metrics exporter
- ✅ Structured JSON logging
- ✅ Health checks (`/health`, `/ready`)
- ✅ Admin API (user/key/quota management)
- ✅ OpenAPI spec
- ✅ Docker Compose deployment

**Supported APIs:**
- OpenAI (GPT-4, GPT-3.5, embeddings)
- Anthropic (Claude)
- Generic HTTP (any REST API)

### V2 (Roadmap)

- ⚡ Go plugin system for custom middleware
- ⚡ Request replay queue for failed requests
- ⚡ Cost tracking (tokens → $ estimation)
- ⚡ Webhook alerts (quota threshold, rate limit hit)
- ⚡ Web UI dashboard (usage graphs, quota management)
- ⚡ Multi-tenancy (isolated environments per team)
- ⚡ SSO integration (Auth0, Okta)
- ⚡ Request transformation (header/body rewriting)
- ⚡ More API providers (Stripe, Twilio, SendGrid)
- ⚡ Horizontal scaling (multi-instance mode)

---

## Configuration

### config.yaml

```yaml
server:
  port: 8080
  read_timeout: 30s
  write_timeout: 30s
  max_request_size: 10485760 # 10MB

postgres:
  host: localhost
  port: 5432
  database: gateway
  user: gateway
  password: ${POSTGRES_PASSWORD}
  max_connections: 25

redis:
  host: localhost
  port: 6379
  db: 0
  password: ${REDIS_PASSWORD}
  max_connections: 50

apis:
  - name: openai
    upstream: https://api.openai.com
    timeout: 60s
    rate_limits:
      - scope: user
        requests: 100
        window: 1m
      - scope: user
        requests: 1000
        window: 1h
    quota:
      requests_per_month: 10000
    cache:
      enabled: true
      ttl: 3600
      methods: [GET]
    circuit_breaker:
      threshold: 5
      timeout: 30s

  - name: anthropic
    upstream: https://api.anthropic.com
    timeout: 60s
    rate_limits:
      - scope: user
        requests: 50
        window: 1m
```

### Environment Variables

```bash
POSTGRES_PASSWORD=***       # Required
REDIS_PASSWORD=***          # Optional
LOG_LEVEL=info                 # debug, info, warn, error
OPENAI_API_KEY=***         # For proxying to OpenAI
ANTHROPIC_API_KEY=***      # For proxying to Anthropic
```

---

## API Reference

### Admin API

#### Create User
```http
POST /admin/users
Content-Type: application/json

{
  "email": "user@example.com"
}

Response 201:
{
  "id": "usr_abc123",
  "email": "user@example.com",
  "created_at": "2026-06-13T10:00:00Z"
}
```

#### Create API Key
```http
POST /admin/users/{user_id}/keys
Content-Type: application/json

{
  "name": "production-app"
}

Response 201:
{
  "id": "key_xyz789",
  "key": "gw_a1b2c3d4e5f6...",  # Only shown once!
  "name": "production-app",
  "created_at": "2026-06-13T10:01:00Z"
}
```

#### Get Quota Status
```http
GET /admin/users/{user_id}/quota

Response 200:
{
  "user_id": "usr_abc123",
  "requests_per_month": 10000,
  "current_month_usage": 2345,
  "current_month_start": "2026-06-01",
  "usage_percentage": 23.45
}
```

#### Query Request Logs
```http
GET /admin/logs?user_id=usr_abc123&limit=100&offset=0

Response 200:
{
  "logs": [
    {
      "id": 12345,
      "user_id": "usr_abc123",
      "method": "POST",
      "path": "/v1/openai/chat/completions",
      "status_code": 200,
      "latency_ms": 1234,
      "cached": false,
      "timestamp": "2026-06-13T10:05:00Z"
    }
  ],
  "total": 2345
}
```

### Proxy API

```http
{METHOD} /v1/{api_name}/*
Authorization: Bearer gw_YOUR_API_KEY

# Examples:
POST /v1/openai/chat/completions
POST /v1/anthropic/messages
GET  /v1/openai/models
```

**Response Headers:**
```
X-RateLimit-Limit: 100
X-RateLimit-Remaining: 87
X-RateLimit-Reset: 1686654000
X-Quota-Limit: 10000
X-Quota-Remaining: 7655
X-Cache-Status: HIT | MISS
```

### Health Checks

```http
GET /health   # Always returns 200 if app is running
GET /ready    # Returns 200 only if Postgres + Redis are reachable
```

---

## Observability

### Prometheus Metrics

Available at `http://localhost:8080/metrics`:

```prometheus
# Request count by user, endpoint, status
gateway_requests_total{user="usr_123", endpoint="openai", status="200"} 1234

# Request latency histogram (seconds)
gateway_request_duration_seconds_bucket{endpoint="openai", le="0.1"} 456
gateway_request_duration_seconds_sum{endpoint="openai"} 1234.5
gateway_request_duration_seconds_count{endpoint="openai"} 1000

# Quota usage gauge
gateway_quota_used{user="usr_123"} 2345
gateway_quota_limit{user="usr_123"} 10000

# Rate limit hits
gateway_rate_limit_hits_total{user="usr_123", endpoint="openai"} 12

# Cache stats
gateway_cache_hits_total{endpoint="openai"} 789
gateway_cache_misses_total{endpoint="openai"} 211

# Circuit breaker state (0=CLOSED, 1=OPEN, 2=HALF_OPEN)
gateway_circuit_breaker_state{upstream="openai"} 0
```

### Grafana Dashboards

Pre-built dashboards included in `/grafana/dashboards/`:

1. **Overview** — Requests/sec, latency, error rate
2. **Per-User** — Top users, quota usage, rate limit hits
3. **Per-API** — Upstream health, latency, circuit breaker state
4. **Cost Projection** — Estimated monthly spend by API

Access Grafana at `http://localhost:3000` (default: admin/admin)

### Structured Logs

JSON logs to stdout:

```json
{
  "level": "info",
  "timestamp": "2026-06-13T14:30:00Z",
  "user_id": "usr_123",
  "method": "POST",
  "path": "/v1/openai/chat/completions",
  "upstream_url": "https://api.openai.com/v1/chat/completions",
  "status": 200,
  "latency_ms": 1234,
  "cached": false,
  "trace_id": "abc123def456",
  "error": null
}
```

---

## Development

### Local Setup

```bash
# Install dependencies
go mod download

# Start Postgres + Redis
docker compose up -d postgres redis

# Run migrations
make migrate

# Run tests
make test

# Run locally
make run
```

### Project Structure

```
api-gateway/
├── cmd/
│   └── server/
│       └── main.go              # Entry point
├── internal/
│   ├── middleware/           # Auth, rate limit, quota, cache
│   ├── storage/              # Postgres + Redis wrappers
│   ├── ratelimit/            # Sliding window algorithm
│   ├── circuitbreaker/       # Circuit breaker implementation
│   ├── proxy/                # Upstream request handling
│   └── observ/               # Metrics, tracing, logging
├── migrations/              # SQL schema migrations
├── config/
│   └── config.yaml          # Default configuration
├── test/
│   ├── integration/         # Integration tests
│   └── load/                # k6 load tests
├── grafana/
│   └── dashboards/          # Pre-built Grafana dashboards
├── docker-compose.yml       # Local dev environment
├── Dockerfile               # Multi-stage production build
├── Makefile                 # Common tasks
└── README.md
```

### Make Targets

```bash
make help       # Show all targets
make build      # Build binary
make test       # Run unit tests
make test-int   # Run integration tests
make test-load  # Run load tests
make lint       # Run golangci-lint
make fmt        # Format code
make migrate    # Run DB migrations
make docker     # Build Docker image
make run        # Run locally
```

### Testing

```bash
# Unit tests (fast, mocked dependencies)
go test ./...

# Integration tests (real Postgres + Redis)
go test ./test/integration/... -tags=integration

# Load tests (k6)
k6 run test/load/smoke.js
k6 run test/load/stress.js
```

---

## Deployment

### Docker Compose (Recommended for dev/staging)

```bash
docker compose up -d
```

Services:
- `gateway` on :8080
- `postgres` on :5432
- `redis` on :6379
- `prometheus` on :9090
- `grafana` on :3000

### Kubernetes (Production)

```bash
# Apply manifests
kubectl apply -f k8s/

# Or use Helm chart
helm install api-gateway ./charts/api-gateway
```

### Environment Variables (Production)

```bash
POSTGRES_PASSWORD=***
REDIS_PASSWORD=***
OPENAI_API_KEY=***
ANTHROPIC_API_KEY=***
LOG_LEVEL=info
METRICS_PORT=9090
```

---

## Security

### Threat Model

- **API key theft** → Use HTTPS only, rotate keys regularly
- **Quota bypass** → Atomic Postgres transactions prevent races
- **Rate limit bypass** → Redis atomic ops, distributed locking
- **Cache poisoning** → Cache keys include user ID, no shared cache
- **Upstream credential leak** → Never log upstream API keys
- **DoS attack** → Rate limit at gateway level, connection limits

### Security Checklist

- [x] HTTPS only (TLS 1.3)
- [x] API keys hashed with bcrypt
- [x] No secrets in logs
- [x] CORS disabled by default
- [x] Request size limits (10MB)
- [x] Connection timeouts (30s)
- [x] Graceful shutdown
- [x] Parameterized SQL queries
- [x] Input validation on all endpoints
- [x] Upstream URL validation

---

## Performance

### Benchmarks (Single instance, 4 CPU, 8GB RAM)

- **Throughput:** 10,000 req/sec (uncached)
- **Latency (p50):** 5ms (cached), 250ms (proxied to OpenAI)
- **Latency (p99):** 15ms (cached), 1200ms (proxied)
- **Memory:** ~200MB baseline, ~1GB under load
- **Connections:** 1000 concurrent

### Load Test Results

```bash
k6 run test/load/stress.js

scenarios: (100.00%) 1 scenario, 1000 max VUs
default: 1000 looping VUs for 5m0s

http_reqs.....................: 2,987,456 (9,958/s)
http_req_duration.............: avg=98ms min=2ms med=85ms max=1.2s p(90)=150ms p(95)=200ms
http_req_failed...............: 0.02%
```

---

## FAQ

### Why not use Kong / Tyk / AWS API Gateway?

- **Complexity:** Kong requires Kubernetes, Cassandra/Postgres, and complex plugins
- **Cost:** AWS API Gateway charges per request ($3.50/million)
- **Control:** Self-hosted means full control over data, costs, and features
- **Simplicity:** This gateway solves one problem well, not 50 problems poorly

### How does rate limiting work across multiple instances?

Redis-backed sliding window using sorted sets. All instances share the same Redis, so limits are enforced globally.

### What happens if Redis goes down?

Circuit breaker opens, gateway falls back to in-memory rate limiting (per-instance, not global). Caching is disabled. Service continues with degraded performance.

### What happens if Postgres goes down?

Health check fails (`/ready` returns 503). New requests are rejected with 503. Existing connections drain gracefully.

### Can I use this in production?

Yes, but:
- Run at least 2 instances behind a load balancer
- Use managed Postgres + Redis (RDS, ElastiCache, etc.)
- Set up Prometheus alerting
- Test your quota/rate limit logic thoroughly
- Start with conservative limits, increase gradually

### How do I add a new API provider?

Edit `config.yaml`:

```yaml
apis:
  - name: stripe
    upstream: https://api.stripe.com
    timeout: 30s
    rate_limits:
      - scope: user
        requests: 100
        window: 1s
```

No code changes needed. Gateway automatically routes `/v1/stripe/*` to Stripe.

---

## Contributing

Contributions welcome! Please:

1. Fork the repo
2. Create a feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

**Before submitting:**
- Run `make lint` and fix all issues
- Run `make test` and ensure all tests pass
- Add tests for new features
- Update documentation

---

## License

MIT License - see [LICENSE](LICENSE) for details.

---

## Roadmap

### Q3 2026
- [ ] v1.0 release (current feature set)
- [ ] Kubernetes Helm chart
- [ ] Horizontal Pod Autoscaler support
- [ ] OpenTelemetry tracing

### Q4 2026
- [ ] Web UI dashboard
- [ ] Plugin system for custom middleware
- [ ] Cost tracking (tokens → $)
- [ ] Webhook alerts
- [ ] SSO integration (Auth0, Okta)

### 2027
- [ ] Multi-tenancy
- [ ] Request replay queue
- [ ] Advanced analytics
- [ ] GraphQL support
- [ ] gRPC support

---

## Acknowledgments

Built with:
- [Go](https://go.dev) - Golang
- [Chi](https://github.com/go-chi/chi) - HTTP router
- [pgx](https://github.com/jackc/pgx) - PostgreSQL driver
- [go-redis](https://github.com/redis/go-redis) - Redis client
- [zerolog](https://github.com/rs/zerolog) - Structured logging
- [prometheus/client_golang](https://github.com/prometheus/client_golang) - Metrics

Inspired by:
- [Kong](https://konghq.com)
- [Tyk](https://tyk.io)
- [nginx](https://nginx.org)

---

## Support

- **Issues:** [GitHub Issues](https://github.com/ghalangwh-official/api-gateway/issues)
- **Discussions:** [GitHub Discussions](https://github.com/ghalangwh-official/api-gateway/discussions)
- **Email:** penggaraphandal@gmail.com

---

<div align="center">

**Built with ❤️ by [Ghalang](https://github.com/ghalangwh-official)**

*If this project saves you money or time, consider starring it ⭐*

</div>
