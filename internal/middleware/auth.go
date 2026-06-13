package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

type contextKey string

const (
	UserIDKey contextKey = "user_id"
)

type AuthService interface {
	ValidateAPIKey(ctx context.Context, key string) (uuid.UUID, error)
}

type AuthMiddleware struct {
	auth AuthService
}

func NewAuthMiddleware(auth AuthService) *AuthMiddleware {
	return &AuthMiddleware{auth: auth}
}

func (m *AuthMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Extract API key from Authorization header
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, `{"error":{"code":"missing_auth","message":"Authorization header required"}}`, http.StatusUnauthorized)
			return
		}

		// Parse Bearer token
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			http.Error(w, `{"error":{"code":"invalid_auth","message":"Invalid Authorization format. Expected: Bearer <token>"}}`, http.StatusUnauthorized)
			return
		}

		apiKey := parts[1]

		// Validate API key
		userID, err := m.auth.ValidateAPIKey(r.Context(), apiKey)
		if err != nil {
			log.Warn().Err(err).Msg("Invalid API key")
			http.Error(w, `{"error":{"code":"invalid_api_key","message":"Invalid or revoked API key"}}`, http.StatusUnauthorized)
			return
		}

		// Add user ID to context
		ctx := context.WithValue(r.Context(), UserIDKey, userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// GetUserID extracts user ID from context
func GetUserID(ctx context.Context) (uuid.UUID, bool) {
	userID, ok := ctx.Value(UserIDKey).(uuid.UUID)
	return userID, ok
}
