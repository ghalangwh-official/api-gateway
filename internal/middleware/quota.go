package middleware

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

type QuotaService interface {
	CheckQuota(ctx context.Context, userID uuid.UUID) (bool, error)
	IncrementQuota(ctx context.Context, userID uuid.UUID) error
}

type QuotaMiddleware struct {
	quota QuotaService
}

func NewQuotaMiddleware(quota QuotaService) *QuotaMiddleware {
	return &QuotaMiddleware{quota: quota}
}

func (m *QuotaMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := GetUserID(r.Context())
		if !ok {
			http.Error(w, `{"error":{"code":"internal_error","message":"User ID not found in context"}}`, http.StatusInternalServerError)
			return
		}

		// Check quota
		allowed, err := m.quota.CheckQuota(r.Context(), userID)
		if err != nil {
			log.Error().Err(err).Msg("Quota check failed")
			// Fail open - allow request if quota service is down
			next.ServeHTTP(w, r)
			return
		}

		if !allowed {
			http.Error(w, `{"error":{"code":"quota_exceeded","message":"Monthly quota exceeded"}}`, http.StatusTooManyRequests)
			return
		}

		// Increment quota after request completes
		defer func() {
			if err := m.quota.IncrementQuota(context.Background(), userID); err != nil {
				log.Error().Err(err).Msg("Failed to increment quota")
			}
		}()

		next.ServeHTTP(w, r)
	})
}
