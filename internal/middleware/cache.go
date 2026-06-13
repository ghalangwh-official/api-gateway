package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/rs/zerolog/log"
)

type CacheService interface {
	GetCache(ctx context.Context, key string) ([]byte, error)
	SetCache(ctx context.Context, key string, value []byte, ttl time.Duration) error
}

type CacheConfig struct {
	Enabled bool
	TTL     time.Duration
	Methods []string
}

type CacheMiddleware struct {
	redis  CacheService
	config CacheConfig
}

func NewCacheMiddleware(redis CacheService, config CacheConfig) *CacheMiddleware {
	return &CacheMiddleware{
		redis:  redis,
		config: config,
	}
}

func (m *CacheMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !m.config.Enabled {
			next.ServeHTTP(w, r)
			return
		}

		// Only cache configured methods (typically GET)
		cacheable := false
		for _, method := range m.config.Methods {
			if r.Method == method {
				cacheable = true
				break
			}
		}

		if !cacheable {
			next.ServeHTTP(w, r)
			return
		}

		// Generate cache key: hash(method + path + user_id)
		userID, _ := GetUserID(r.Context())
		cacheKey := m.generateCacheKey(r.Method, r.URL.String(), userID.String())

		// Check cache
		cached, err := m.redis.GetCache(r.Context(), cacheKey)
		if err != nil {
			log.Error().Err(err).Msg("Cache get failed")
		} else if cached != nil {
			// Cache hit
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Cache-Status", "HIT")
			w.WriteHeader(http.StatusOK)
			w.Write(cached)
			return
		}

		// Cache miss - capture response
		rec := &responseRecorder{
			ResponseWriter: w,
			body:           &bytes.Buffer{},
			headers:        w.Header(),
		}

		next.ServeHTTP(rec, r)

		// Store successful responses in cache
		if rec.statusCode == http.StatusOK && rec.body.Len() > 0 {
			if err := m.redis.SetCache(context.Background(), cacheKey, rec.body.Bytes(), m.config.TTL); err != nil {
				log.Error().Err(err).Msg("Cache set failed")
			}
		}

		w.Header().Set("X-Cache-Status", "MISS")
	})
}

func (m *CacheMiddleware) generateCacheKey(method, path, userID string) string {
	hash := sha256.Sum256([]byte(fmt.Sprintf("%s:%s:%s", method, path, userID)))
	return fmt.Sprintf("cache:%x", hash)
}

type responseRecorder struct {
	http.ResponseWriter
	body       *bytes.Buffer
	headers    http.Header
	statusCode int
}

func (r *responseRecorder) Write(b []byte) (int, error) {
	r.body.Write(b)
	return r.ResponseWriter.Write(b)
}

func (r *responseRecorder) WriteHeader(statusCode int) {
	r.statusCode = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}
