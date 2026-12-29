-- 二级代理：代理身份、进货折扣、用量小时汇总、资金账本。
--
-- 客户归属沿用 user_affiliates.inviter_id，不新增关系表。
-- usage_logs 会按保留期清理，汇总表和账本是差价的唯一长期依据，不要跟着清理。

CREATE TABLE IF NOT EXISTS agents (
    user_id     BIGINT PRIMARY KEY REFERENCES users(id),
    status      VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    domain      VARCHAR(253) NULL UNIQUE,
    freeze_days INTEGER NOT NULL DEFAULT 7 CHECK (freeze_days BETWEEN 0 AND 365),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

COMMENT ON TABLE agents IS '二级代理身份';
COMMENT ON COLUMN agents.domain IS '代理站域名（小写，非默认端口要带上，如 example.com:8443）；从该域名注册且没带邀请码的用户归到此代理';
COMMENT ON COLUMN agents.freeze_days IS '毛利入账后多少天可以结算';
COMMENT ON COLUMN agents.created_at IS '开通时间；早于它完成的充值已按普通邀请返利处理，不再计入代理差价';

-- 计差价的时间段。停用时关闭当前段，恢复时新开一段，
-- 这样停用期间的用量不计差价，重算小时桶也不会丢掉停用前的部分。
CREATE TABLE IF NOT EXISTS agent_active_periods (
    id         BIGSERIAL PRIMARY KEY,
    agent_id   BIGINT NOT NULL REFERENCES agents(user_id),
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ended_at   TIMESTAMPTZ NULL,
    CHECK (ended_at IS NULL OR ended_at >= started_at)
);

CREATE UNIQUE INDEX IF NOT EXISTS agent_active_periods_open_key
    ON agent_active_periods(agent_id) WHERE ended_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_agent_active_periods_agent_id ON agent_active_periods(agent_id);

COMMENT ON TABLE agent_active_periods IS '代理计差价的有效时间段，区间互不重叠';

-- 只追加：改折扣就是插入一条新的生效记录，历史用量仍按当时的折扣计算。
CREATE TABLE IF NOT EXISTS agent_cost_rates (
    id             BIGSERIAL PRIMARY KEY,
    agent_id       BIGINT NOT NULL REFERENCES agents(user_id),
    group_id       BIGINT NULL,
    cost_rate      NUMERIC(6,4) NULL CHECK (cost_rate > 0 AND cost_rate <= 1),
    effective_from TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (group_id IS NOT NULL OR cost_rate IS NOT NULL)
);

CREATE INDEX IF NOT EXISTS idx_agent_cost_rates_lookup
    ON agent_cost_rates(agent_id, group_id, effective_from DESC, id DESC);

COMMENT ON TABLE agent_cost_rates IS '代理进货折扣，只追加不修改';
COMMENT ON COLUMN agent_cost_rates.group_id IS '分组 ID；NULL 为代理默认折扣';
COMMENT ON COLUMN agent_cost_rates.cost_rate IS '进货价 = 主站售价 × cost_rate；分组记录为 NULL 表示恢复使用默认折扣';

CREATE TABLE IF NOT EXISTS agent_usage_hourly (
    agent_id     BIGINT NOT NULL REFERENCES agents(user_id),
    customer_id  BIGINT NOT NULL,
    group_id     BIGINT NOT NULL,
    bucket       TIMESTAMPTZ NOT NULL,
    requests     BIGINT NOT NULL,
    revenue      NUMERIC(20,10) NOT NULL,
    cost         NUMERIC(20,10) NOT NULL,
    account_cost NUMERIC(20,10) NOT NULL,
    billing_pending BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (agent_id, customer_id, group_id, bucket)
);

CREATE INDEX IF NOT EXISTS idx_agent_usage_hourly_bucket ON agent_usage_hourly(bucket);
CREATE INDEX IF NOT EXISTS idx_agent_usage_hourly_pending ON agent_usage_hourly(bucket, customer_id) WHERE billing_pending;

COMMENT ON TABLE agent_usage_hourly IS '代理客户的余额计费用量，按小时汇总，可重复计算';
COMMENT ON COLUMN agent_usage_hourly.billing_pending IS '有待重试的扣费，超出常规回看窗口后仍需重算该客户的这个小时';
COMMENT ON COLUMN agent_usage_hourly.group_id IS '分组 ID；0 表示用量日志没有记录分组';
COMMENT ON COLUMN agent_usage_hourly.revenue IS '销售额：客户实际扣费';
COMMENT ON COLUMN agent_usage_hourly.cost IS '代理的进货成本：销售额 × 当时的进货折扣';
COMMENT ON COLUMN agent_usage_hourly.account_cost IS '主站真实账号成本，仅管理后台可见';

CREATE TABLE IF NOT EXISTS agent_ledger (
    id          BIGSERIAL PRIMARY KEY,
    agent_id    BIGINT NOT NULL REFERENCES agents(user_id),
    customer_id BIGINT NULL,
    kind        VARCHAR(16) NOT NULL CHECK (kind IN ('margin', 'payout_balance', 'payout_offline', 'adjust')),
    amount      NUMERIC(20,8) NOT NULL,
    entry_date  DATE NOT NULL,
    ref         VARCHAR(100) NOT NULL,
    note        VARCHAR(500) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK ((kind = 'margin') = (customer_id IS NOT NULL)),
    UNIQUE (agent_id, kind, ref)
);

CREATE INDEX IF NOT EXISTS idx_agent_ledger_agent_date ON agent_ledger(agent_id, entry_date DESC, id DESC);

COMMENT ON TABLE agent_ledger IS '代理资金账本，余额 = amount 之和；毛利每个客户每天一行，当天累加，隔天不再改动';
COMMENT ON COLUMN agent_ledger.amount IS '平台额度；毛利为正、退款冲回为负、结算为负';
COMMENT ON COLUMN agent_ledger.entry_date IS '站点时区的入账日期，冻结期从这天起算';
COMMENT ON COLUMN agent_ledger.ref IS '幂等键：毛利为 客户ID:日期，结算和调整为请求 ID';
