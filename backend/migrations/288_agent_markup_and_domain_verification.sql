-- 二级代理：自设售价倍率、自助绑定域名。
-- 客户售价 = 主站售价 × 倍率。主站调价后代理售价自动跟着变，不需要同步。

ALTER TABLE agents
    ADD COLUMN IF NOT EXISTS markup NUMERIC(6,4) NOT NULL DEFAULT 1 CHECK (markup BETWEEN 1 AND 10),
    ADD COLUMN IF NOT EXISTS pending_domain VARCHAR(253) NULL,
    ADD COLUMN IF NOT EXISTS domain_token VARCHAR(64) NULL;

COMMENT ON COLUMN agents.markup IS '默认售价倍率；分组单独设置见 agent_group_markups';
COMMENT ON COLUMN agents.pending_domain IS '代理自助填写、还没通过 DNS 验证的域名；不占用 domain 的唯一约束，防止抢注别人的域名';
COMMENT ON COLUMN agents.domain_token IS '域名所有权验证码，代理要把它写进域名的 TXT 记录';

CREATE TABLE IF NOT EXISTS agent_group_markups (
    agent_id   BIGINT NOT NULL REFERENCES agents(user_id),
    group_id   BIGINT NOT NULL,
    markup     NUMERIC(6,4) NOT NULL CHECK (markup BETWEEN 1 AND 10),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (agent_id, group_id)
);

COMMENT ON TABLE agent_group_markups IS '代理对单个分组设置的售价倍率；没有记录则用 agents.markup';

-- 扣费时用的倍率随用量一起记下来，账本据此还原主站售价再算进货成本。
-- 不能事后按时间回查：倍率有缓存，回查结果可能和当时实际扣费用的不一致。
-- 可空且无默认值，PostgreSQL 11+ 只改元数据，不会重写 usage_logs 大表。
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS agent_markup NUMERIC(6,4) NULL;
COMMENT ON COLUMN usage_logs.agent_markup IS '扣费时叠加的代理售价倍率，已包含在 actual_cost 里；NULL 表示没有叠加';

-- 加价后销售额不再等于主站售价合计，判断进货折扣是否低于真实成本要用后者。
ALTER TABLE agent_usage_hourly ADD COLUMN IF NOT EXISTS base_revenue NUMERIC(20,10) NULL;
UPDATE agent_usage_hourly SET base_revenue = revenue WHERE base_revenue IS NULL;
ALTER TABLE agent_usage_hourly ALTER COLUMN base_revenue SET NOT NULL;
COMMENT ON COLUMN agent_usage_hourly.base_revenue IS '同一批用量按主站售价计的金额，不含代理加价';
COMMENT ON COLUMN agent_usage_hourly.cost IS '代理的进货成本：base_revenue × 当时的进货折扣';

-- 批量图片在提交时定价、完成后才扣费，倍率要跟着任务走。
ALTER TABLE batch_image_jobs ADD COLUMN IF NOT EXISTS agent_markup NUMERIC(6,4) NULL;
COMMENT ON COLUMN batch_image_jobs.agent_markup IS '提交时叠加的代理售价倍率，已包含在各项单价里；NULL 表示没有叠加';
