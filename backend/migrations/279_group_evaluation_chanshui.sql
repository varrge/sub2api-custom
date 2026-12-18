DROP TRIGGER IF EXISTS group_evaluation_platform_change ON groups;
DROP FUNCTION IF EXISTS group_evaluation_stop_on_platform_change();

-- Removing the legacy columns also removes the multi-column plan check.
ALTER TABLE group_evaluation_configs
    DROP COLUMN IF EXISTS candy_enabled,
    DROP COLUMN IF EXISTS pelican_enabled,
    DROP COLUMN IF EXISTS effort,
    DROP COLUMN IF EXISTS runs,
    DROP CONSTRAINT IF EXISTS group_evaluation_configs_interval_seconds_check,
    DROP CONSTRAINT IF EXISTS group_evaluation_configs_daily_limit_check,
    DROP CONSTRAINT IF EXISTS group_evaluation_configs_protocol_check,
    DROP CONSTRAINT IF EXISTS group_evaluation_configs_timeout_seconds_check,
    DROP CONSTRAINT IF EXISTS group_evaluation_configs_preset_check,
    ADD COLUMN IF NOT EXISTS base_url VARCHAR(500) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS api_key_encrypted TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS api_key_masked VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS protocol VARCHAR(20) NOT NULL DEFAULT 'auto',
    ADD COLUMN IF NOT EXISTS timeout_seconds INTEGER NOT NULL DEFAULT 360,
    ADD COLUMN IF NOT EXISTS preset VARCHAR(20) NOT NULL DEFAULT 'fast',
    ADD COLUMN IF NOT EXISTS sections JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS claude_deep BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS force_cache BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS conversation BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS pelican BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS iq_vision_only BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS show_report_link BOOLEAN NOT NULL DEFAULT TRUE,
    ALTER COLUMN interval_seconds SET DEFAULT 3600,
    ALTER COLUMN daily_limit SET DEFAULT 24;

UPDATE group_evaluation_configs
SET enabled = FALSE, automatic = FALSE, next_run_at = NULL, lease_token = NULL, leased_until = NULL
WHERE api_key_encrypted = '';
UPDATE group_evaluation_configs
SET interval_seconds = GREATEST(60, LEAST(86400, interval_seconds)),
    daily_limit = GREATEST(1, LEAST(200, daily_limit));

ALTER TABLE group_evaluation_configs
    ADD CHECK (interval_seconds BETWEEN 60 AND 86400),
    ADD CHECK (daily_limit BETWEEN 1 AND 200),
    ADD CHECK (protocol IN ('auto','chat','anthropic','openai')),
    ADD CHECK (timeout_seconds BETWEEN 10 AND 600),
    ADD CHECK (preset IN ('','fast','standard','deep'));

CREATE TABLE IF NOT EXISTS group_evaluation_rate_limit (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    next_create_allowed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
INSERT INTO group_evaluation_rate_limit (id, next_create_allowed_at)
VALUES (1, NOW()) ON CONFLICT (id) DO NOTHING;

DROP TABLE IF EXISTS group_evaluation_records;
CREATE TABLE IF NOT EXISTS group_evaluation_audits (
    id BIGSERIAL PRIMARY KEY,
    group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    audit_id VARCHAR(64) NOT NULL DEFAULT '',
    report_id VARCHAR(64) NOT NULL DEFAULT '',
    report_url VARCHAR(512) NOT NULL DEFAULT '',
    poll_url VARCHAR(512) NOT NULL DEFAULT '',
    status VARCHAR(20) NOT NULL CHECK (status IN ('queued','running','done','partial','cancelled','error')),
    model VARCHAR(200) NOT NULL DEFAULT '',
    protocol VARCHAR(20) NOT NULL DEFAULT 'auto',
    preset VARCHAR(20) NOT NULL DEFAULT '',
    sections JSONB NOT NULL DEFAULT '[]'::jsonb,
    skipped JSONB NOT NULL DEFAULT '[]'::jsonb,
    total_mode VARCHAR(20) NOT NULL DEFAULT '',
    total_score INTEGER,
    total_max INTEGER,
    capability_score INTEGER,
    capability_max INTEGER,
    verdict JSONB NOT NULL DEFAULT '{}'::jsonb,
    probes JSONB NOT NULL DEFAULT '[]'::jsonb,
    cert JSONB,
    error TEXT NOT NULL DEFAULT '',
    duration_ms BIGINT NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS group_evaluation_audits_recent
    ON group_evaluation_audits (group_id, created_at DESC, id DESC);
