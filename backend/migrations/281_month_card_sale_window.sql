-- Leave existing listings and previously issued cards unchanged.
ALTER TABLE month_card_products
    ADD COLUMN IF NOT EXISTS sale_starts_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS sale_ends_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS block_join_after_sale BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS disable_coupons BOOLEAN NOT NULL DEFAULT FALSE;
