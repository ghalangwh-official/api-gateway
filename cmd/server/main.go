package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ghalangwh-official/api-gateway/internal/middleware"
	"github.com/ghalangwh-official/api-gateway/internal/storage"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

const version = "v0.1.0"

func main() {
	// Initialize logger
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.RFC3339})

	log.Info().Str("version", version).Msg("Starting API Gateway")

	// Get config from env
	pgHost := getEnv("POSTGRES_HOST", "localhost")
	pgPort := getEnv("POSTGRES_PORT", "5432")
	pgDB := getEnv("POSTGRES_DB", "gateway")
	pgUser := getEnv("POSTGRES_USER", "gateway")
	pgPass := getEnv("POSTGRES_PASSWORD", "gateway_dev_password")

	redisHost := getEnv("REDIS_HOST", "localhost")
	redisPort := getEnv("REDIS_PORT", "6379")
	redisPass := getEnv("REDIS_PASSWORD", "")

	// Connect to Postgres
	pgConnStr := fmt.Sprintf("postgres://%s:%s@%s:%s/%s", pgUser, pgPass, pgHost, pgPort, pgDB)
	pg, err := storage.NewPostgresStore(pgConnStr)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to connect to Postgres")
	}
	defer pg.Close()
	log.Info().Msg("Connected to Postgres")

	// Connect to Redis
	redisAddr := redisHost + ":" + redisPort
	redis, err := storage.NewRedisStore(redisAddr, redisPass, 0)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to connect to Redis")
	}
	defer redis.Close()
	log.Info().Msg("Connected to Redis")

	// Setup router
	router := chi.NewRouter()

	// Global middleware
	router.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		ExposedHeaders:   []string{"X-RateLimit-Limit", "X-RateLimit-Remaining", "X-Cache-Status"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	loggerMw := middleware.NewLoggerMiddleware()
	router.Use(loggerMw.Handler)

	// Health checks
	router.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	router.Get("/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		if err := pg.Health(ctx); err != nil {
			http.Error(w, `{"status":"not ready","reason":"postgres down"}`, http.StatusServiceUnavailable)
			return
		}

		if err := redis.Health(ctx); err != nil {
			http.Error(w, `{"status":"not ready","reason":"redis down"}`, http.StatusServiceUnavailable)
			return
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"status": "ready"})
	})

	// Metrics
	router.Handle("/metrics", promhttp.Handler())

	// Root
	router.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"service": "api-gateway",
			"version": version,
		})
	})

	// Admin API
	router.Route("/admin", func(r chi.Router) {
		// Users
		r.Post("/users", createUserHandler(pg))
		r.Get("/users/{id}", getUserHandler(pg))
		r.Delete("/users/{id}", deleteUserHandler(pg))

		// API Keys
		r.Post("/users/{id}/keys", createAPIKeyHandler(pg))
		r.Get("/users/{id}/keys", listAPIKeysHandler(pg))
		r.Delete("/keys/{id}", revokeAPIKeyHandler(pg))

		// Quota
		r.Get("/users/{id}/quota", getQuotaHandler(pg))
		r.Put("/users/{id}/quota", updateQuotaHandler(pg))

		// Logs
		r.Get("/logs", queryLogsHandler(pg))
	})

	// Proxy API with middleware chain
	router.Route("/v1", func(r chi.Router) {
		// Auth middleware
		authMw := middleware.NewAuthMiddleware(pg)
		r.Use(authMw.Handler)

		// Rate limit middleware (100 req/min)
		rateMw := middleware.NewRateLimitMiddleware(redis, middleware.RateLimitConfig{
			Requests: 100,
			Window:   1 * time.Minute,
		})
		r.Use(rateMw.Handler)

		// Quota middleware
		quotaMw := middleware.NewQuotaMiddleware(pg)
		r.Use(quotaMw.Handler)

		// Cache middleware
		cacheMw := middleware.NewCacheMiddleware(redis, middleware.CacheConfig{
			Enabled: true,
			TTL:     1 * time.Hour,
			Methods: []string{"GET"},
		})
		r.Use(cacheMw.Handler)

		// Proxy middleware for OpenAI
		openaiProxy := middleware.NewProxyMiddleware(middleware.ProxyConfig{
			Name:     "openai",
			Upstream: "https://api.openai.com",
			Timeout:  60 * time.Second,
		})
		r.Handle("/openai/*", openaiProxy.Handler(http.NotFoundHandler()))

		// Proxy middleware for Anthropic
		anthropicProxy := middleware.NewProxyMiddleware(middleware.ProxyConfig{
			Name:     "anthropic",
			Upstream: "https://api.anthropic.com",
			Timeout:  60 * time.Second,
		})
		r.Handle("/anthropic/*", anthropicProxy.Handler(http.NotFoundHandler()))
	})

	// Start server
	srv := &http.Server{
		Addr:         ":8080",
		Handler:      router,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		log.Info().Str("addr", srv.Addr).Msg("Server listening")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("Server failed")
		}
	}()

	// Wait for interrupt
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info().Msg("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Error().Err(err).Msg("Server forced to shutdown")
	}

	log.Info().Msg("Server stopped")
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// Admin API handlers

func createUserHandler(pg *storage.PostgresStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Email string `json:"email"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
			return
		}

		user, err := pg.CreateUser(r.Context(), req.Email)
		if err != nil {
			log.Error().Err(err).Msg("Create user failed")
			http.Error(w, `{"error":"failed to create user"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(user)
	}
}

func getUserHandler(pg *storage.PostgresStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := chi.URLParam(r, "id")
		id, err := uuid.Parse(idStr)
		if err != nil {
			http.Error(w, `{"error":"invalid user id"}`, http.StatusBadRequest)
			return
		}

		user, err := pg.GetUser(r.Context(), id)
		if err != nil {
			http.Error(w, `{"error":"user not found"}`, http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(user)
	}
}

func deleteUserHandler(pg *storage.PostgresStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := chi.URLParam(r, "id")
		id, err := uuid.Parse(idStr)
		if err != nil {
			http.Error(w, `{"error":"invalid user id"}`, http.StatusBadRequest)
			return
		}

		if err := pg.DeleteUser(r.Context(), id); err != nil {
			log.Error().Err(err).Msg("Delete user failed")
			http.Error(w, `{"error":"failed to delete user"}`, http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func createAPIKeyHandler(pg *storage.PostgresStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := chi.URLParam(r, "id")
		userID, err := uuid.Parse(idStr)
		if err != nil {
			http.Error(w, `{"error":"invalid user id"}`, http.StatusBadRequest)
			return
		}

		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
			return
		}

		key, err := pg.CreateAPIKey(r.Context(), userID, req.Name)
		if err != nil {
			log.Error().Err(err).Msg("Create API key failed")
			http.Error(w, `{"error":"failed to create api key"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(key)
	}
}

func listAPIKeysHandler(pg *storage.PostgresStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := chi.URLParam(r, "id")
		userID, err := uuid.Parse(idStr)
		if err != nil {
			http.Error(w, `{"error":"invalid user id"}`, http.StatusBadRequest)
			return
		}

		keys, err := pg.ListAPIKeys(r.Context(), userID)
		if err != nil {
			log.Error().Err(err).Msg("List API keys failed")
			http.Error(w, `{"error":"failed to list api keys"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"keys": keys})
	}
}

func revokeAPIKeyHandler(pg *storage.PostgresStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := chi.URLParam(r, "id")
		id, err := uuid.Parse(idStr)
		if err != nil {
			http.Error(w, `{"error":"invalid key id"}`, http.StatusBadRequest)
			return
		}

		if err := pg.RevokeAPIKey(r.Context(), id); err != nil {
			log.Error().Err(err).Msg("Revoke API key failed")
			http.Error(w, `{"error":"failed to revoke api key"}`, http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func getQuotaHandler(pg *storage.PostgresStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := chi.URLParam(r, "id")
		userID, err := uuid.Parse(idStr)
		if err != nil {
			http.Error(w, `{"error":"invalid user id"}`, http.StatusBadRequest)
			return
		}

		quota, err := pg.GetQuota(r.Context(), userID)
		if err != nil {
			log.Error().Err(err).Msg("Get quota failed")
			http.Error(w, `{"error":"failed to get quota"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(quota)
	}
}

func updateQuotaHandler(pg *storage.PostgresStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := chi.URLParam(r, "id")
		userID, err := uuid.Parse(idStr)
		if err != nil {
			http.Error(w, `{"error":"invalid user id"}`, http.StatusBadRequest)
			return
		}

		var req struct {
			RequestsPerMonth int `json:"requests_per_month"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
			return
		}

		if err := pg.UpdateQuotaLimit(r.Context(), userID, req.RequestsPerMonth); err != nil {
			log.Error().Err(err).Msg("Update quota failed")
			http.Error(w, `{"error":"failed to update quota"}`, http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func queryLogsHandler(pg *storage.PostgresStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userIDStr := r.URL.Query().Get("user_id")
		var userID *uuid.UUID
		if userIDStr != "" {
			id, err := uuid.Parse(userIDStr)
			if err != nil {
				http.Error(w, `{"error":"invalid user id"}`, http.StatusBadRequest)
				return
			}
			userID = &id
		}

		logs, err := pg.QueryLogs(r.Context(), userID, 100, 0)
		if err != nil {
			log.Error().Err(err).Msg("Query logs failed")
			http.Error(w, `{"error":"failed to query logs"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"logs": logs})
	}
}
