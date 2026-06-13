package middleware

import (
	"net/http"
	"time"

	"github.com/rs/zerolog/log"
)

type LoggerMiddleware struct{}

func NewLoggerMiddleware() *LoggerMiddleware {
	return &LoggerMiddleware{}
}

func (m *LoggerMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Wrap response writer to capture status code
		wrapped := &statusRecorder{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}

		next.ServeHTTP(wrapped, r)

		latency := time.Since(start)

		userID, _ := GetUserID(r.Context())

		log.Info().
			Str("method", r.Method).
			Str("path", r.URL.Path).
			Str("user_id", userID.String()).
			Int("status", wrapped.statusCode).
			Dur("latency", latency).
			Str("ip", r.RemoteAddr).
			Msg("Request processed")
	})
}

type statusRecorder struct {
	http.ResponseWriter
	statusCode int
}

func (r *statusRecorder) WriteHeader(statusCode int) {
	r.statusCode = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}
