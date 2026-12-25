-- A confirmed batch is immutable. One recipient row represents all of that
-- user's cards; only actual draws create additional rows.
CREATE TABLE IF NOT EXISTS shake_grant_batches (
    id TEXT PRIMARY KEY,
    campaign_id TEXT NOT NULL REFERENCES shake_campaigns(id),
    config_version INTEGER NOT NULL,
    plan JSONB NOT NULL,
    card_tier VARCHAR(8) NOT NULL CHECK (card_tier IN ('low','medium','high')),
    quantity INTEGER NOT NULL CHECK (quantity BETWEEN 1 AND 100),
    send_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL CHECK (expires_at > send_at),
    preview_users BIGINT NOT NULL,
    estimate_usd NUMERIC(30,8) NOT NULL,
    created_by BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    confirmed_at TIMESTAMPTZ,
    issued_at TIMESTAMPTZ,
    recipients BIGINT NOT NULL DEFAULT 0,
    revoked_at TIMESTAMPTZ,
    revoked_by BIGINT
);
CREATE INDEX IF NOT EXISTS shake_batches_campaign_idx ON shake_grant_batches(campaign_id,confirmed_at DESC);
CREATE INDEX IF NOT EXISTS shake_batches_pending_idx ON shake_grant_batches(send_at)
    WHERE confirmed_at IS NOT NULL AND issued_at IS NULL AND revoked_at IS NULL;
CREATE TABLE IF NOT EXISTS shake_batch_recipients (
    batch_id TEXT NOT NULL REFERENCES shake_grant_batches(id),
    user_id BIGINT NOT NULL REFERENCES users(id),
    PRIMARY KEY (batch_id,user_id)
);
CREATE INDEX IF NOT EXISTS shake_batch_recipients_user_idx ON shake_batch_recipients(user_id,batch_id);
ALTER TABLE shake_draws ADD COLUMN IF NOT EXISTS grant_batch_id TEXT REFERENCES shake_grant_batches(id);
CREATE INDEX IF NOT EXISTS shake_draws_grant_idx ON shake_draws(grant_batch_id,user_id) WHERE grant_batch_id IS NOT NULL;
