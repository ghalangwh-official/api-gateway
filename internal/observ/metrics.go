package observ

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// RequestsTotal counts total requests by user, endpoint, status
	RequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_requests_total",
			Help: "Total number of requests processed",
		},
		[]string{"user", "endpoint", "status"},
	)

	// RequestDuration measures request latency
	RequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "gateway_request_duration_seconds",
			Help:    "Request duration in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"endpoint"},
	)

	// QuotaUsed tracks current quota usage
	QuotaUsed = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "gateway_quota_used",
			Help: "Current month quota usage",
		},
		[]string{"user"},
	)

	// QuotaLimit tracks quota limits
	QuotaLimit = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "gateway_quota_limit",
			Help: "Monthly quota limit",
		},
		[]string{"user"},
	)

	// RateLimitHits counts rate limit hits
	RateLimitHits = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_rate_limit_hits_total",
			Help: "Total number of rate limit hits",
		},
		[]string{"user", "endpoint"},
	)

	// CacheHits counts cache hits
	CacheHits = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_cache_hits_total",
			Help: "Total number of cache hits",
		},
		[]string{"endpoint"},
	)

	// CacheMisses counts cache misses
	CacheMisses = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_cache_misses_total",
			Help: "Total number of cache misses",
		},
		[]string{"endpoint"},
	)
)
