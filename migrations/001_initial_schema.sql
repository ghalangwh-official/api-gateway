-- Initial schema for API Gateway
-- Version: 1
-- Description: Core tables for users, API keys, quotas, and request logs

-- Users table
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT UNIQUE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_users_email ON users(email);

-- API keys table
CREATE TABLE IF NOT EXISTS api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    key_hash TEXT UNIQUE NOT NULL,
    name TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ
);

CREATE INDEX idx_api_keys_user_id ON api_keys(user_id);
CREATE INDEX idx_api_keys_key_hash ON api_keys(key_hash) WHERE revoked_at IS NULL;

-- Quotas table
CREATE TABLE IF NOT EXISTS quotas (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    requests_per_month INT NOT NULL DEFAULT 10000,
    current_month_usage INT NOT NULL DEFAULT 0,
    current_month_start DATE NOT NULL DEFAULT DATE_TRUNC('month', NOW()),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Request logs table (partitioned by month)
CREATE TABLE IF NOT EXISTS request_logs (
    id BIGSERIAL,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    api_key_id UUID REFERENCES api_keys(id) ON DELETE SET NULL,
    method TEXT NOT NULL,
    path TEXT NOT NULL,
    upstream_url TEXT NOT NULL,
    status_code INT,
    latency_ms INT,
    cached BOOLEAN DEFAULT FALSE,
    error_message TEXT,
    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (id, timestamp)
) PARTITION BY RANGE (timestamp);

CREATE INDEX idx_request_logs_user_id ON request_logs(user_id, timestamp DESC);
CREATE INDEX idx_request_logs_timestamp ON request_logs(timestamp DESC);

-- Create partitions for current and next month
CREATE TABLE request_logs_2026_06 PARTITION OF request_logs
    FOR VALUES FROM ('2026-06-01') TO ('2026-07-01');

CREATE TABLE request_logs_2026_07 PARTITION OF request_logs
    FOR VALUES FROM ('2026-07-01') TO ('2026-08-01');

-- Function to reset monthly quotas
CREATE OR REPLACE FUNCTION reset_monthly_quota()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.current_month_start < DATE_TRUNC('month', NOW()) THEN
        NEW.current_month_usage := 0;
        NEW.current_month_start := DATE_TRUNC('month', NOW());
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_reset_monthly_quota
    BEFORE UPDATE ON quotas
    FOR EACH ROW
    EXECUTE FUNCTION reset_monthly_quota();

-- Function to auto-create quota on user creation
CREATE OR REPLACE FUNCTION create_default_quota()
RETURNS TRIGGER AS $$
BEGIN
    INSERT INTO quotas (user_id, requests_per_month, current_month_usage, current_month_start)
    VALUES (NEW.id, 10000, 0, DATE_TRUNC('month', NOW()));
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_create_default_quota
    AFTER INSERT ON users
    FOR EACH ROW
    EXECUTE FUNCTION create_default_quota();

-- Update updated_at timestamp automatically
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER trigger_quotas_updated_at
    BEFORE UPDATE ON quotas
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
