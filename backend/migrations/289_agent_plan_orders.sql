-- 二级代理：订阅套餐分账。套餐按订单算差价，退款按比例冲回；按量计费的汇总和入账不变。

-- 每个订单入账时把折算金额和进货折扣定下来，之后改充值倍率或折扣都不影响老订单。
-- 不建到 payment_orders 的外键：订单是硬删除，代理的账要长期保留。
CREATE TABLE IF NOT EXISTS agent_plan_orders (
    order_id    BIGINT PRIMARY KEY,
    agent_id    BIGINT NOT NULL REFERENCES agents(user_id),
    customer_id BIGINT NOT NULL,
    group_id    BIGINT NOT NULL,
    sold_at     TIMESTAMPTZ NOT NULL,
    amount      NUMERIC(20,10) NOT NULL,
    refunded    NUMERIC(20,10) NOT NULL DEFAULT 0,
    cost_rate   NUMERIC(6,4) NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_agent_plan_orders_agent_sold ON agent_plan_orders(agent_id, sold_at);

COMMENT ON TABLE agent_plan_orders IS '代理客户购买的订阅套餐，差价 = (amount - refunded) × (1 - cost_rate)';
COMMENT ON COLUMN agent_plan_orders.group_id IS '套餐所属分组 ID；0 表示订单没有记录分组';
COMMENT ON COLUMN agent_plan_orders.amount IS '客户实付（扣除支付手续费），按入账时的余额充值倍率折算成平台额度';
COMMENT ON COLUMN agent_plan_orders.refunded IS '已退款部分，与 amount 同口径';
COMMENT ON COLUMN agent_plan_orders.cost_rate IS '订单完成时的进货折扣';

ALTER TABLE agent_ledger
    ADD COLUMN IF NOT EXISTS order_id BIGINT NULL,
    ADD COLUMN IF NOT EXISTS frozen_from DATE NULL;

CREATE INDEX IF NOT EXISTS idx_agent_ledger_order_id ON agent_ledger(order_id) WHERE order_id IS NOT NULL;

COMMENT ON COLUMN agent_ledger.order_id IS '套餐订单 ID；NULL 表示按量计费的差价、结算或调整';
COMMENT ON COLUMN agent_ledger.frozen_from IS '仅套餐：冻结期从哪天起算。退款冲回沿用原订单的日期，冻结期内退款正好和冻结中的差价抵消';
COMMENT ON COLUMN agent_ledger.ref IS '幂等键：按量毛利为 客户ID:日期，套餐为 order:订单ID:日期 或 order:订单ID:refund:日期，结算和调整为请求 ID';

-- 套餐收入计入主站净利后，套餐用量的真实成本也要算进去，否则净利虚高、亏损提醒失效。
ALTER TABLE agent_usage_hourly ADD COLUMN IF NOT EXISTS plan_account_cost NUMERIC(20,10) NOT NULL DEFAULT 0;
COMMENT ON COLUMN agent_usage_hourly.plan_account_cost IS '客户用套餐额度产生的主站真实成本，仅管理后台可见；不影响 requests、revenue、cost';
