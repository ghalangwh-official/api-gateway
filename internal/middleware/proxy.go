package middleware

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
)

type ProxyConfig struct {
	Name     string
	Upstream string
	Timeout  time.Duration
}

type ProxyMiddleware struct {
	config ProxyConfig
	client *http.Client
}

func NewProxyMiddleware(config ProxyConfig) *ProxyMiddleware {
	return &ProxyMiddleware{
		config: config,
		client: &http.Client{
			Timeout: config.Timeout,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
}

func (m *ProxyMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Extract path after /v1/{api_name}/
		pathParts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/v1/"), "/", 2)
		if len(pathParts) < 2 {
			http.Error(w, `{"error":{"code":"invalid_path","message":"Path must be /v1/{api_name}/path"}}`, http.StatusBadRequest)
			return
		}

		apiName := pathParts[0]
		upstreamPath := "/" + pathParts[1]

		if apiName != m.config.Name {
			// Not for this proxy, pass to next handler
			next.ServeHTTP(w, r)
			return
		}

		// Build upstream URL
		upstreamURL := m.config.Upstream + upstreamPath
		if r.URL.RawQuery != "" {
			upstreamURL += "?" + r.URL.RawQuery
		}

		log.Debug().Str("upstream", upstreamURL).Msg("Proxying request")

		// Create upstream request
		upreq, err := http.NewRequestWithContext(r.Context(), r.Method, upstreamURL, r.Body)
		if err != nil {
			log.Error().Err(err).Msg("Failed to create upstream request")
			http.Error(w, `{"error":{"code":"internal_error","message":"Failed to create upstream request"}}`, http.StatusInternalServerError)
			return
		}

		// Copy headers (except Authorization which is for the gateway)
		for key, values := range r.Header {
			if key == "Authorization" {
				continue // Don't forward gateway auth to upstream
			}
			for _, value := range values {
				upreq.Header.Add(key, value)
			}
		}

		// Forward request to upstream
		start := time.Now()
		resp, err := m.client.Do(upreq)
		if err != nil {
			log.Error().Err(err).Msg("Upstream request failed")
			http.Error(w, fmt.Sprintf(`{"error":{"code":"upstream_error","message":"Upstream request failed: %s"}}`, err.Error()), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		latency := time.Since(start)
		log.Debug().Int("status", resp.StatusCode).Dur("latency", latency).Msg("Upstream response")

		// Copy response headers
		for key, values := range resp.Header {
			for _, value := range values {
				w.Header().Add(key, value)
			}
		}

		// Add gateway headers
		w.Header().Set("X-Gateway-Latency-Ms", fmt.Sprintf("%d", latency.Milliseconds()))

		// Write response
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
	})
}
