package storage

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type User struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type APIKey struct {
	ID         uuid.UUID  `json:"id"`
	UserID     uuid.UUID  `json:"user_id"`
	KeyHash    string     `json:"-"`
	Key        string     `json:"key,omitempty"` // Only set on creation
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

type Quota struct {
	UserID              uuid.UUID `json:"user_id"`
	RequestsPerMonth    int       `json:"requests_per_month"`
	CurrentMonthUsage   int       `json:"current_month_usage"`
	CurrentMonthStart   time.Time `json:"current_month_start"`
	UpdatedAt           time.Time `json:"updated_at"`
	UsagePercentage     float64   `json:"usage_percentage"`
}

type RequestLog struct {
	ID           int64     `json:"id"`
	UserID       uuid.UUID `json:"user_id"`
	APIKeyID     *uuid.UUID `json:"api_key_id,omitempty"`
	Method       string    `json:"method"`
	Path         string    `json:"path"`
	UpstreamURL  string    `json:"upstream_url"`
	StatusCode   int       `json:"status_code"`
	LatencyMs    int       `json:"latency_ms"`
	Cached       bool      `json:"cached"`
	ErrorMessage *string   `json:"error_message,omitempty"`
	Timestamp    time.Time `json:"timestamp"`
}

// CreateUser creates a new user
func (s *PostgresStore) CreateUser(ctx context.Context, email string) (*User, error) {
	user := &User{}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO users (email) VALUES ($1) RETURNING id, email, created_at, updated_at`,
		email,
	).Scan(&user.ID, &user.Email, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	return user, nil
}

// GetUser retrieves a user by ID
func (s *PostgresStore) GetUser(ctx context.Context, id uuid.UUID) (*User, error) {
	user := &User{}
	err := s.pool.QueryRow(ctx,
		`SELECT id, email, created_at, updated_at FROM users WHERE id = $1`,
		id,
	).Scan(&user.ID, &user.Email, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	return user, nil
}

// GetUserByEmail retrieves a user by email
func (s *PostgresStore) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	user := &User{}
	err := s.pool.QueryRow(ctx,
		`SELECT id, email, created_at, updated_at FROM users WHERE email = $1`,
		email,
	).Scan(&user.ID, &user.Email, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("get user by email: %w", err)
	}
	return user, nil
}

// DeleteUser deletes a user (cascade deletes keys, quota, logs)
func (s *PostgresStore) DeleteUser(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	return nil
}

// GenerateAPIKey generates a new API key string
func GenerateAPIKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "gw_" + base64.URLEncoding.EncodeToString(b), nil
}

// CreateAPIKey creates a new API key for a user
func (s *PostgresStore) CreateAPIKey(ctx context.Context, userID uuid.UUID, name string) (*APIKey, error) {
	key, err := GenerateAPIKey()
	if err != nil {
		return nil, fmt.Errorf("generate key: %w", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(key), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash key: %w", err)
	}

	apiKey := &APIKey{Key: key}
	err = s.pool.QueryRow(ctx,
		`INSERT INTO api_keys (user_id, key_hash, name) VALUES ($1, $2, $3) RETURNING id, user_id, name, created_at`,
		userID, string(hash), name,
	).Scan(&apiKey.ID, &apiKey.UserID, &apiKey.Name, &apiKey.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create api key: %w", err)
	}

	return apiKey, nil
}

// ValidateAPIKey validates an API key and returns the associated user ID
func (s *PostgresStore) ValidateAPIKey(ctx context.Context, key string) (uuid.UUID, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, key_hash FROM api_keys WHERE revoked_at IS NULL`,
	)
	if err != nil {
		return uuid.Nil, fmt.Errorf("query keys: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id, userID uuid.UUID
		var hash string
		if err := rows.Scan(&id, &userID, &hash); err != nil {
			continue
		}

		if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(key)); err == nil {
			// Update last_used_at
			go func() {
				ctx := context.Background()
				s.pool.Exec(ctx, `UPDATE api_keys SET last_used_at = NOW() WHERE id = $1`, id)
			}()
			return userID, nil
		}
	}

	return uuid.Nil, fmt.Errorf("invalid api key")
}

// ListAPIKeys lists all API keys for a user
func (s *PostgresStore) ListAPIKeys(ctx context.Context, userID uuid.UUID) ([]*APIKey, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, name, created_at, last_used_at, revoked_at FROM api_keys WHERE user_id = $1 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("list keys: %w", err)
	}
	defer rows.Close()

	var keys []*APIKey
	for rows.Next() {
		key := &APIKey{}
		if err := rows.Scan(&key.ID, &key.UserID, &key.Name, &key.CreatedAt, &key.LastUsedAt, &key.RevokedAt); err != nil {
			return nil, fmt.Errorf("scan key: %w", err)
		}
		keys = append(keys, key)
	}

	return keys, nil
}

// RevokeAPIKey revokes an API key
func (s *PostgresStore) RevokeAPIKey(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `UPDATE api_keys SET revoked_at = NOW() WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("revoke key: %w", err)
	}
	return nil
}

// GetQuota retrieves quota for a user
func (s *PostgresStore) GetQuota(ctx context.Context, userID uuid.UUID) (*Quota, error) {
	quota := &Quota{}
	err := s.pool.QueryRow(ctx,
		`SELECT user_id, requests_per_month, current_month_usage, current_month_start, updated_at FROM quotas WHERE user_id = $1`,
		userID,
	).Scan(&quota.UserID, &quota.RequestsPerMonth, &quota.CurrentMonthUsage, &quota.CurrentMonthStart, &quota.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("get quota: %w", err)
	}

	quota.UsagePercentage = float64(quota.CurrentMonthUsage) / float64(quota.RequestsPerMonth) * 100
	return quota, nil
}

// UpdateQuotaLimit updates the monthly quota limit for a user
func (s *PostgresStore) UpdateQuotaLimit(ctx context.Context, userID uuid.UUID, limit int) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE quotas SET requests_per_month = $1 WHERE user_id = $2`,
		limit, userID,
	)
	if err != nil {
		return fmt.Errorf("update quota limit: %w", err)
	}
	return nil
}

// IncrementQuota increments the current month usage (atomic)
func (s *PostgresStore) IncrementQuota(ctx context.Context, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE quotas SET current_month_usage = current_month_usage + 1 WHERE user_id = $1`,
		userID,
	)
	if err != nil {
		return fmt.Errorf("increment quota: %w", err)
	}
	return nil
}

// CheckQuota checks if user has quota remaining
func (s *PostgresStore) CheckQuota(ctx context.Context, userID uuid.UUID) (bool, error) {
	quota, err := s.GetQuota(ctx, userID)
	if err != nil {
		return false, err
	}
	return quota.CurrentMonthUsage < quota.RequestsPerMonth, nil
}

// LogRequest logs a request
func (s *PostgresStore) LogRequest(ctx context.Context, log *RequestLog) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO request_logs (user_id, api_key_id, method, path, upstream_url, status_code, latency_ms, cached, error_message, timestamp)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		log.UserID, log.APIKeyID, log.Method, log.Path, log.UpstreamURL, log.StatusCode, log.LatencyMs, log.Cached, log.ErrorMessage, log.Timestamp,
	)
	if err != nil {
		return fmt.Errorf("log request: %w", err)
	}
	return nil
}

// QueryLogs queries request logs with pagination
func (s *PostgresStore) QueryLogs(ctx context.Context, userID *uuid.UUID, limit, offset int) ([]*RequestLog, error) {
	query := `SELECT id, user_id, api_key_id, method, path, upstream_url, status_code, latency_ms, cached, error_message, timestamp FROM request_logs`
	args := []interface{}{}

	if userID != nil {
		query += ` WHERE user_id = $1`
		args = append(args, *userID)
	}

	query += ` ORDER BY timestamp DESC LIMIT $` + fmt.Sprintf("%d", len(args)+1) + ` OFFSET $` + fmt.Sprintf("%d", len(args)+2)
	args = append(args, limit, offset)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query logs: %w", err)
	}
	defer rows.Close()

	var logs []*RequestLog
	for rows.Next() {
		log := &RequestLog{}
		if err := rows.Scan(&log.ID, &log.UserID, &log.APIKeyID, &log.Method, &log.Path, &log.UpstreamURL, &log.StatusCode, &log.LatencyMs, &log.Cached, &log.ErrorMessage, &log.Timestamp); err != nil {
			return nil, fmt.Errorf("scan log: %w", err)
		}
		logs = append(logs, log)
	}

	return logs, nil
}
