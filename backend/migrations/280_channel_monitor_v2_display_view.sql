ALTER TABLE channel_monitor_v2_config
    ADD COLUMN IF NOT EXISTS display_view TEXT NOT NULL DEFAULT 'cards'
        CHECK (display_view IN ('cards', 'pulse', 'line'));
