-- A free chance is an allowance for a local calendar day. Only record its use,
-- alongside the draw and payout. No mass card issuance or midnight cleanup.
ALTER TABLE shake_draws ADD COLUMN IF NOT EXISTS free_day DATE;
CREATE INDEX IF NOT EXISTS shake_draws_daily_idx ON shake_draws(campaign_id,user_id,free_day) WHERE free_day IS NOT NULL;
