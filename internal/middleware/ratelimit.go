package middleware

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

type RateLimitService interface {
	RateLimit(ctx context.Context, key string, limit int, window time.Duration) (bool, error)
}

type RateLimitConfig struct {
	Requests int
	Window   time.Duration
}

type RateLimitMiddleware struct {
	redis  RateLimitService
	config RateLimitConfig
}

func NewRateLimitMiddleware(redis RateLimitService, config RateLimitConfig) *RateLimitMiddleware {
	return &RateLimitMiddleware{
		redis:  redis,
		config: config,
	}
}

func (m *RateLimitMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := GetUserID(r.Context())
		if !ok {
			http.Error(w, `{"error":{"code":"internal_error","message":"User ID not found in context"}}`, http.StatusInternalServerError)
			return
		}

		// Rate limit key: ratelimit:{user_id}:{window}
		key := fmt.Sprintf("ratelimit:%s:%s", userID.String(), m.config.Window.String())

		allowed, err := m.redis.RateLimit(r.Context(), key, m.config.Requests, m.config.Window)
		if err != nil {
			log.Error().Err(err).Msg("Rate limit check failed")
			// Fail open - allow request if rate limiter is down
			next.ServeHTTP(w, r)
			return
		}

		if !allowed {
			retryAfter := int(m.config.Window.Seconds())
			w.Header().Set("Retry-After", fmt.Sprintf("%d", retryAfter))
			w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%d", m.config.Requests))
			w.Header().Set("X-RateLimit-Window", m.config.Window.String())
			http.Error(w, fmt.Sprintf(`{"error":{"code":"rate_limit_exceeded","message":"Rate limit of %d requests/%s exceeded","details":{"limit":%d,"window":"%s","retry_after":%d}}}`,
				m.config.Requests, m.config.Window, m.config.Requests, m.config.Window, retryAfter), http.StatusTooManyRequests)
			return
		}

		next.ServeHTTP(w, r)
	})
}
