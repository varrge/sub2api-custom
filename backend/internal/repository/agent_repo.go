package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/user"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

const (
	// agentSettleLockID 是汇总入账的 PostgreSQL advisory lock，保证多实例部署时同一时刻只有一个在入账，
	// 否则两个实例会算出相同的差额并各记一次。
	agentSettleLockID int64 = 0x6167656e74 // "agent"

	// agentRollupLookback 覆盖用量日志异步落库的延迟：每次都重算这段时间内的小时桶。
	agentRollupLookback = 3 * time.Hour

	// 以下两段依赖别名 o = payment_orders。退款没有成功的订单仍算已付款。
	agentPaidStatusSQL = `o.status IN ('COMPLETED', 'PARTIALLY_REFUNDED', 'REFUNDED', 'REFUND_REQUESTED',
                    'REFUNDING', 'REFUND_PENDING', 'REFUND_FAILED')
   AND o.provider_snapshot->>'account_type' IS DISTINCT FROM 'enterprise'
   AND o.provider_snapshot->>'enterprise_unfulfilled_refund' IS DISTINCT FROM 'true'`
	agentPaidAtSQL = `COALESCE(o.completed_at, o.paid_at, o.created_at)`

	// agentPaidOrderSQL 选出代理客户真正付了钱的余额充值订单（o = payment_orders，a = agents）。
	// 开通代理之前完成的充值已按普通邀请返利处理，不再计入。
	agentPaidOrderSQL = `o.order_type = 'balance' AND ` + agentPaidStatusSQL + `
   AND ` + agentPaidAtSQL + ` >= a.created_at`

	// agentNetPaidSQL 是客户实付扣掉支付手续费后的金额，单位为支付币种（o = payment_orders）。
	agentNetPaidSQL = `(o.pay_amount / (1 + o.fee_rate / 100))`

	// agentFrozenSQL 判断一笔账是否还在冻结期，不需要冻结的为 NULL。
	// 按量毛利只冻结正数，冲回立即生效。套餐的差价和冲回都从卖出那天起算，
	// 否则冻结期内退款会先把可结算金额扣成负数，过几天又加回来。
	agentFrozenSQL = `(CASE WHEN l.order_id IS NOT NULL THEN l.frozen_from
             WHEN l.kind = 'margin' AND l.amount > 0 THEN l.entry_date END > $1::date - a.freeze_days)`

	// agentBalanceColumns 依赖别名 l = agent_ledger、a = agents，$1 = 今天的日期。
	agentBalanceColumns = `
       COALESCE(SUM(l.amount) FILTER (WHERE l.kind = 'margin'), 0)::double precision,
       COALESCE(SUM(l.amount) FILTER (WHERE l.kind = 'adjust'), 0)::double precision,
       COALESCE(SUM(l.amount) FILTER (WHERE ` + agentFrozenSQL + ` IS NOT TRUE), 0)::double precision,
       COALESCE(SUM(l.amount) FILTER (WHERE ` + agentFrozenSQL + `), 0)::double precision,
       COALESCE(-SUM(l.amount) FILTER (WHERE l.kind IN ('payout_balance', 'payout_offline')), 0)::double precision`

	// agentSiteColumns 依赖别名 a = agents、b = agent_brands，由 scanAgentSite 读取。
	agentSiteColumns = `a.user_id, a.domain, COALESCE(b.site_name, ''), COALESCE(b.site_logo, ''),
       COALESCE(b.contact_info, ''), COALESCE(b.doc_url, '')`

	agentBrandColumns = `site_name, site_logo, contact_info, doc_url, announcement_title, announcement_content`

	// agentBrandUpsertSQL 覆盖已生效的品牌（b = agent_brands）。
	// 公告内容真的变了才换版本，否则只改 Logo 也会让客户再看到一次弹窗。
	agentBrandUpsertSQL = `
ON CONFLICT (agent_id) DO UPDATE
SET site_name = EXCLUDED.site_name,
    site_logo = EXCLUDED.site_logo,
    contact_info = EXCLUDED.contact_info,
    doc_url = EXCLUDED.doc_url,
    announcement_title = EXCLUDED.announcement_title,
    announcement_content = EXCLUDED.announcement_content,
    announcement_version = CASE WHEN (b.announcement_title, b.announcement_content)
                                     = (EXCLUDED.announcement_title, EXCLUDED.announcement_content)
                                THEN b.announcement_version ELSE b.announcement_version + 1 END,
    announcement_at = CASE WHEN (b.announcement_title, b.announcement_content)
                                = (EXCLUDED.announcement_title, EXCLUDED.announcement_content)
                           THEN b.announcement_at ELSE NOW() END,
    updated_at = NOW()`

	// 个人账号转为企业后，原邀请关系仍在，客户列表和人数与可加价客户保持一致。
	agentCustomersSQL = `
FROM user_affiliates ua
JOIN users u ON u.id = ua.user_id AND u.account_type = 'personal'`

	// agentSalesSQL 把按量用量和套餐订单合成一份销售明细，所有统计都从这里汇总。
	// 套餐不加价，销售额就是主站售价；它的真实成本随用量产生，记在用量那一侧。
	agentSalesSQL = `(
    SELECT agent_id, customer_id, group_id, bucket AS sold_at, requests, revenue, base_revenue, cost,
           account_cost + plan_account_cost AS account_cost, 0 AS plan_profit
    FROM agent_usage_hourly
    UNION ALL
    SELECT agent_id, customer_id, group_id, sold_at, 0, amount - refunded, amount - refunded,
           (amount - refunded) * cost_rate, 0, (amount - refunded) * (1 - cost_rate)
    FROM agent_plan_orders
) s`

	agentTotalsColumns = `
       COALESCE(SUM(s.requests), 0)::bigint,
       COALESCE(SUM(s.revenue), 0)::double precision,
       COALESCE(SUM(s.cost), 0)::double precision,
       COALESCE(SUM(s.revenue - s.cost), 0)::double precision,
       COALESCE(SUM(s.plan_profit), 0)::double precision`

	agentDateLayout = "2006-01-02"
)

// agentCostRateSQL 返回取某一时刻进货折扣的子查询：先看分组专属，没有再用默认。
// 参数都是代码里写死的列名，不接受外部输入。
func agentCostRateSQL(agentID, groupID, at string) string {
	const latest = `(SELECT c.cost_rate FROM agent_cost_rates c
    WHERE c.agent_id = %s AND %s AND c.effective_from <= %s
    ORDER BY c.effective_from DESC, c.id DESC LIMIT 1)`
	return "COALESCE(" +
		fmt.Sprintf(latest, agentID, "c.group_id = "+groupID, at) + ", " +
		fmt.Sprintf(latest, agentID, "c.group_id IS NULL", at) + ")"
}

// 正常扣费在写用量前提交分摊。月卡和固定费用可能先写日志，重试成功后才原子地删除
// month_card_billing_pending 并提交分摊。等待期间只标记小时桶，不把待扣费当作销售额。
// $1 是窗口起点，$2、$3 仅用于补算窗口外的单个客户、单个小时。
// 账号转换记录存的是新身份。若用量之后发生过切换，下一次转为企业说明当时是个人；
// 否则沿用当前身份。转换接口禁止同类型转换，查询走 enterprise_conversions_user_created。
const agentUsageWindowSQL = `
 AND u.created_at >= $1::timestamptz
 AND u.created_at < COALESCE($2::timestamptz, 'infinity')
 AND ($3::bigint IS NULL OR u.user_id = $3)
 AND COALESCE((
    SELECT e.account_type = 'enterprise' FROM enterprise_conversions e
    WHERE e.user_id = u.user_id AND e.created_at > u.created_at
    ORDER BY e.created_at, e.id LIMIT 1
 ), customer.account_type = 'personal')`

// 共享额度按加价后的售价替付。月卡补扣的余额已经扣过共享额度，不再减一次，也不加价。
var agentRollupSQL = `
INSERT INTO agent_usage_hourly (agent_id, customer_id, group_id, bucket, requests, revenue, base_revenue, cost, account_cost, billing_pending)
SELECT p.agent_id, u.user_id, COALESCE(u.group_id, 0), date_trunc('hour', u.created_at, 'UTC'),
       COUNT(*) FILTER (WHERE s.paid > 0),
       SUM(s.paid),
       SUM(b.price),
       SUM(b.price * r.cost_rate),
       SUM(COALESCE(u.account_stats_cost, u.total_cost) * COALESCE(u.account_rate_multiplier, 1)
           * LEAST(1, s.paid / u.actual_cost)),
       BOOL_OR(pending.request_id IS NOT NULL)
FROM agent_active_periods p
JOIN user_affiliates ua ON ua.inviter_id = p.agent_id
JOIN users customer ON customer.id = ua.user_id
JOIN usage_logs u ON u.user_id = ua.user_id
 AND u.billing_type IN (0, 1)
 AND u.actual_cost > 0` + agentUsageWindowSQL + `
 AND u.created_at >= p.started_at
 AND (p.ended_at IS NULL OR u.created_at < p.ended_at)
LEFT JOIN month_card_billing_pending pending ON pending.request_id = u.request_id AND pending.api_key_id = u.api_key_id
LEFT JOIN site_shared_credit_allocations sc ON sc.request_id = u.request_id AND sc.api_key_id = u.api_key_id AND u.billing_type = 0
LEFT JOIN month_card_allocations mc ON mc.request_id = u.request_id AND mc.api_key_id = u.api_key_id
 AND mc.kind = 'balance' AND u.billing_type = 1
JOIN LATERAL (SELECT ` + agentCostRateSQL("p.agent_id", "u.group_id", "u.created_at") + ` AS cost_rate) r
  ON r.cost_rate IS NOT NULL
CROSS JOIN LATERAL (
    SELECT CASE WHEN pending.request_id IS NOT NULL THEN 0
                WHEN u.billing_type = 1 THEN COALESCE(mc.amount_usd, 0)
                -- 显式缓存固定费用写重试记录之前就可能失败，必须有扣费成功记录。
                WHEN u.request_id LIKE '` + service.GeminiCachedContentUsageRequestIDPrefix + `%'
                 AND NOT EXISTS (SELECT 1 FROM usage_billing_dedup d WHERE d.request_id=u.request_id AND d.api_key_id=u.api_key_id)
                 AND NOT EXISTS (SELECT 1 FROM usage_billing_dedup_archive d WHERE d.request_id=u.request_id AND d.api_key_id=u.api_key_id)
                THEN 0
                ELSE GREATEST(0, ROUND(u.actual_cost - COALESCE(sc.covered_cost_usd, 0), 8)) END AS paid
) s
CROSS JOIN LATERAL (SELECT s.paid / COALESCE(u.agent_markup, 1) AS price) b
WHERE s.paid > 0 OR pending.request_id IS NOT NULL
GROUP BY 1, 2, 3, 4
ON CONFLICT (agent_id, customer_id, group_id, bucket) DO UPDATE
SET requests = EXCLUDED.requests,
    revenue = EXCLUDED.revenue,
    base_revenue = EXCLUDED.base_revenue,
    cost = EXCLUDED.cost,
    account_cost = EXCLUDED.account_cost,
    billing_pending = EXCLUDED.billing_pending`

// agentPlanOrderSQL 把代理客户新完成的套餐订单记下来，$1 = 每 1 元实付折合的平台额度。
// 已经发过普通邀请返利的订单（发货时邀请人还不是代理）不再计差价。
var agentPlanOrderSQL = `
INSERT INTO agent_plan_orders (order_id, agent_id, customer_id, group_id, sold_at, amount, cost_rate)
SELECT o.id, p.agent_id, o.user_id, COALESCE(o.subscription_group_id, 0), ` + agentPaidAtSQL + `,
       ` + agentNetPaidSQL + ` * $1::numeric, r.cost_rate
FROM agent_active_periods p
JOIN user_affiliates ua ON ua.inviter_id = p.agent_id
JOIN payment_orders o ON o.user_id = ua.user_id
 AND o.order_type IN ('subscription', 'month_card')
 -- 无法发卡的自动退款订单短暂处于 COMPLETED，不能先给代理分账。
 AND NOT (o.order_type = 'month_card' AND o.refund_amount >= o.amount
          AND NOT EXISTS (SELECT 1 FROM month_card_cards card WHERE card.order_id = o.id))
 AND ` + agentPaidStatusSQL + `
 AND ` + agentPaidAtSQL + ` >= p.started_at
 AND (p.ended_at IS NULL OR ` + agentPaidAtSQL + ` < p.ended_at)
JOIN LATERAL (SELECT ` + agentCostRateSQL("p.agent_id", "o.subscription_group_id", agentPaidAtSQL) + ` AS cost_rate) r
  ON r.cost_rate IS NOT NULL
WHERE NOT EXISTS (
    SELECT 1 FROM payment_audit_logs pal
    WHERE pal.order_id = o.id::text AND pal.action = 'AFFILIATE_REBATE_APPLIED'
)
ON CONFLICT (order_id) DO NOTHING`

// refund_amount 在申请退款时就可能写入，只有真正退款成功才算。
const agentPlanRefundSQL = `
UPDATE agent_plan_orders po
SET refunded = po.amount * LEAST(1, o.refund_amount / o.amount)
FROM payment_orders o
WHERE o.id = po.order_id
  AND o.status IN ('PARTIALLY_REFUNDED', 'REFUNDED')
  AND o.amount > 0
  AND po.refunded = 0`

// 只算客户在代理名下买过这个套餐之后的用量，开通代理前买的、后台赠送的不算到代理头上。
// 余额补扣分摊的真实成本已计入按量汇总，套餐只记剩余部分。
const agentPlanAccountCostSQL = `
INSERT INTO agent_usage_hourly (agent_id, customer_id, group_id, bucket, requests, revenue, base_revenue, cost, account_cost, plan_account_cost)
SELECT po.agent_id, po.customer_id, po.group_id, date_trunc('hour', u.created_at, 'UTC'), 0, 0, 0, 0, 0,
       SUM(COALESCE(u.account_stats_cost, u.total_cost) * COALESCE(u.account_rate_multiplier, 1)
           * (1 - LEAST(1, COALESCE(mc.amount_usd / NULLIF(u.actual_cost, 0), 0))))
FROM (
    SELECT agent_id, customer_id, group_id, MIN(sold_at) AS first_sold_at
    FROM agent_plan_orders
    GROUP BY 1, 2, 3
) po
JOIN users customer ON customer.id = po.customer_id
JOIN usage_logs u ON u.user_id = po.customer_id
 AND u.group_id = po.group_id
 AND u.billing_type = 1` + agentUsageWindowSQL + `
 AND u.created_at >= po.first_sold_at
LEFT JOIN month_card_allocations mc ON mc.request_id = u.request_id AND mc.api_key_id = u.api_key_id AND mc.kind = 'balance'
WHERE NOT EXISTS (
    SELECT 1 FROM month_card_billing_pending pending
    WHERE pending.request_id = u.request_id AND pending.api_key_id = u.api_key_id
)
GROUP BY 1, 2, 3, 4
ON CONFLICT (agent_id, customer_id, group_id, bucket) DO UPDATE
SET plan_account_cost = EXCLUDED.plan_account_cost`

// agentPlanCreditSQL 和 agentCreditSQL 一样只记差额，但按订单算：套餐是客户直接付的钱，不存在赠送额度。
// 卖出和退款各记一行，账单上能看清。
const agentPlanCreditSQL = `
WITH credited AS (
    SELECT order_id, SUM(amount) AS amount, MIN(frozen_from) AS frozen_from
    FROM agent_ledger
    WHERE order_id IS NOT NULL
    GROUP BY 1
), target AS (
    SELECT po.agent_id, po.customer_id, po.order_id,
           ROUND((po.amount - po.refunded) * (1 - po.cost_rate), 8) - COALESCE(c.amount, 0) AS delta,
           COALESCE(c.frozen_from, $1::date) AS frozen_from
    FROM agent_plan_orders po
    LEFT JOIN credited c USING (order_id)
)
INSERT INTO agent_ledger (agent_id, customer_id, kind, amount, entry_date, ref, order_id, frozen_from)
SELECT agent_id, customer_id, 'margin', delta, $1::date,
       'order:' || order_id || CASE WHEN delta < 0 THEN ':refund:' ELSE ':' END || $1::date, order_id, frozen_from
FROM target
WHERE delta <> 0
ON CONFLICT (agent_id, kind, ref) DO UPDATE SET amount = agent_ledger.amount + EXCLUDED.amount`

// agentCreditSQL：应结毛利 = 累计毛利 × min(1, 累计实付 ÷ 累计消费)，只记与已入账的差额。
// 赠送余额产生的消费因此不计收益，退款会自动变成负数冲回，重复执行也不会多记。
const agentCreditSQL = `
WITH used AS (
    SELECT agent_id, customer_id, SUM(revenue) AS revenue, SUM(revenue - cost) AS profit
    FROM agent_usage_hourly
    GROUP BY 1, 2
), paid AS (
    -- refund_amount 在申请退款时就写成全额，退款失败也不清零，只有真正退款成功才能减
    SELECT used.agent_id, used.customer_id,
           SUM((o.amount - o.bonus_amount) *
               CASE WHEN o.amount <= 0 THEN 0
                    WHEN o.status IN ('PARTIALLY_REFUNDED', 'REFUNDED')
                    THEN 1 - LEAST(1, o.refund_amount / o.amount)
                    ELSE 1 END) AS amount
    FROM used
    JOIN agents a ON a.user_id = used.agent_id
    JOIN payment_orders o ON o.user_id = used.customer_id
     AND ` + agentPaidOrderSQL + `
    GROUP BY 1, 2
), credited AS (
    SELECT agent_id, customer_id, SUM(amount) AS amount
    FROM agent_ledger
    WHERE kind = 'margin' AND order_id IS NULL
    GROUP BY 1, 2
), target AS (
    SELECT used.agent_id, used.customer_id,
           ROUND(used.profit * LEAST(1, COALESCE(paid.amount, 0) / used.revenue), 8)
             - COALESCE(credited.amount, 0) AS delta
    FROM used
    LEFT JOIN paid USING (agent_id, customer_id)
    LEFT JOIN credited USING (agent_id, customer_id)
    WHERE used.revenue > 0
)
INSERT INTO agent_ledger (agent_id, customer_id, kind, amount, entry_date, ref)
SELECT agent_id, customer_id, 'margin', delta, $1::date, customer_id || ':' || $1::date
FROM target
WHERE delta <> 0
ON CONFLICT (agent_id, kind, ref) DO UPDATE SET amount = agent_ledger.amount + EXCLUDED.amount`

type agentRepository struct {
	client *dbent.Client
}

func NewAgentRepository(client *dbent.Client) service.AgentRepository {
	return &agentRepository{client: client}
}

func (r *agentRepository) Settle(ctx context.Context, today time.Time, creditRate float64) (service.AgentSettleResult, error) {
	var result service.AgentSettleResult
	err := withEntTx(ctx, r.client, func(ctx context.Context, tx *dbent.Client) error {
		if err := scanSingleRow(ctx, tx, "SELECT pg_try_advisory_xact_lock($1)", []any{agentSettleLockID}, &result.Ran); err != nil {
			return fmt.Errorf("acquire agent settle lock: %w", err)
		}
		if !result.Ran {
			return nil
		}
		// 结算只占一个 CPU 核，不和转发、计费抢数据库资源。
		if _, err := tx.ExecContext(ctx, "SET LOCAL max_parallel_workers_per_gather = 0"); err != nil {
			return fmt.Errorf("limit agent settle parallelism: %w", err)
		}

		var latestBucket, firstStart sql.NullTime
		if err := scanSingleRow(ctx, tx, `
SELECT (SELECT MAX(bucket) FROM agent_usage_hourly),
       (SELECT MIN(started_at) FROM agent_active_periods)`, nil, &latestBucket, &firstStart); err != nil {
			return fmt.Errorf("load agent settle window: %w", err)
		}
		if !firstStart.Valid {
			return nil
		}
		since := firstStart.Time
		if latestBucket.Valid {
			// latestBucket 是整点，减去整小时后仍是整点，保证每个重算的桶都是完整的一小时。
			since = latestBucket.Time.Add(-agentRollupLookback)
		}

		// 先清除标记，仍在等待的请求会在同一事务内重新标记。全额替付不会写入销售额，
		// 也能正确清除标记。超出常规窗口时只查该客户、该小时，避免回扫全部历史。
		type retryBucket struct {
			customerID int64
			bucket     time.Time
		}
		retries, err := queryAgentRows(ctx, tx, "pending agent usage", `
WITH pending AS (
    UPDATE agent_usage_hourly SET billing_pending = FALSE WHERE billing_pending
    RETURNING customer_id, bucket
)
SELECT DISTINCT customer_id, bucket FROM pending WHERE bucket < $1`, []any{since}, func(rows *sql.Rows) (r retryBucket, err error) {
			err = rows.Scan(&r.customerID, &r.bucket)
			return r, err
		})
		if err != nil {
			return err
		}

		type step struct {
			name  string
			query string
			args  []any
			count *int64
		}
		steps := []step{
			{"record agent plan orders", agentPlanOrderSQL, []any{creditRate}, nil},
			{"apply agent plan refunds", agentPlanRefundSQL, nil, nil},
		}
		addWindow := func(args ...any) {
			steps = append(steps,
				step{"roll up agent usage", agentRollupSQL, args, &result.UsageRows},
				step{"roll up agent plan usage cost", agentPlanAccountCostSQL, args, nil})
		}
		addWindow(since, nil, nil)
		for _, retry := range retries {
			addWindow(retry.bucket, retry.bucket.Add(time.Hour), retry.customerID)
		}
		date := today.Format(agentDateLayout)
		steps = append(steps,
			step{"credit agent margin", agentCreditSQL, []any{date}, &result.LedgerEntries},
			step{"credit agent plan margin", agentPlanCreditSQL, []any{date}, &result.LedgerEntries})
		for _, step := range steps {
			res, err := tx.ExecContext(ctx, step.query, step.args...)
			if err != nil {
				return fmt.Errorf("%s: %w", step.name, err)
			}
			if step.count != nil {
				affected, _ := res.RowsAffected()
				*step.count += affected
			}
		}
		return nil
	})
	if err != nil {
		return service.AgentSettleResult{}, err
	}
	return result, nil
}

func (r *agentRepository) Get(ctx context.Context, userID int64) (*service.Agent, error) {
	var a service.Agent
	err := scanSingleRow(ctx, clientFromContext(ctx, r.client), `
SELECT a.user_id, a.status, COALESCE(a.domain, ''), a.freeze_days, a.markup::double precision, a.created_at,
       `+agentCostRateSQL("a.user_id", "NULL", "NOW()")+`::double precision,
       COALESCE((SELECT aff_code FROM user_affiliates WHERE user_id = a.user_id), ''),
       (SELECT COUNT(*) `+agentCustomersSQL+` WHERE ua.inviter_id = a.user_id)
FROM agents a
WHERE a.user_id = $1`, []any{userID},
		&a.UserID, &a.Status, &a.Domain, &a.FreezeDays, &a.Markup, &a.CreatedAt, &a.DefaultCostRate, &a.AffCode, &a.CustomerCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrAgentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get agent: %w", err)
	}
	return &a, nil
}

func (r *agentRepository) Exists(ctx context.Context, userID int64) (bool, error) {
	return r.queryBool(ctx, "SELECT EXISTS (SELECT 1 FROM agents WHERE user_id = $1)", userID)
}

func (r *agentRepository) IsActive(ctx context.Context, userID int64) (bool, error) {
	return r.queryBool(ctx, "SELECT EXISTS (SELECT 1 FROM agents WHERE user_id = $1 AND status = 'active')", userID)
}

func (r *agentRepository) IsInvitedByAgent(ctx context.Context, customerID int64) (bool, error) {
	return r.queryBool(ctx, `
SELECT EXISTS (
    SELECT 1 FROM user_affiliates ua JOIN agents a ON a.user_id = ua.inviter_id WHERE ua.user_id = $1
)`, customerID)
}

func (r *agentRepository) queryBool(ctx context.Context, query string, args ...any) (bool, error) {
	var v bool
	if err := scanSingleRow(ctx, clientFromContext(ctx, r.client), query, args, &v); err != nil {
		return false, fmt.Errorf("query agent: %w", err)
	}
	return v, nil
}

func (r *agentRepository) FindActiveByDomain(ctx context.Context, domain string) (int64, error) {
	var userID int64
	err := scanSingleRow(ctx, clientFromContext(ctx, r.client),
		"SELECT user_id FROM agents WHERE domain = $1 AND status = 'active'", []any{domain}, &userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, service.ErrAgentNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("find agent by domain: %w", err)
	}
	return userID, nil
}

// 和账号转换共用用户行锁，避免开通代理后无法绑定邀请人。
func requirePersonalAgent(ctx context.Context, tx *dbent.Client, id int64) error {
	var accountType string
	err := scanSingleRow(ctx, tx, "SELECT account_type FROM users WHERE id = $1 AND deleted_at IS NULL FOR UPDATE", []any{id}, &accountType)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrUserNotFound
	}
	if err != nil {
		return fmt.Errorf("lock agent user: %w", err)
	}
	if accountType != service.AccountTypePersonal {
		return service.ErrEnterpriseFeature
	}
	return nil
}

func (r *agentRepository) Create(ctx context.Context, input service.AgentCreateInput) error {
	return withEntTx(ctx, r.client, func(ctx context.Context, tx *dbent.Client) error {
		if err := requirePersonalAgent(ctx, tx, input.UserID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO agents (user_id, domain, freeze_days) VALUES ($1, NULLIF($2, ''), $3)`,
			input.UserID, input.Domain, input.FreezeDays); err != nil {
			return translateAgentConflict(err)
		}
		// 代理要有邀请码才能发推广链接
		if _, err := ensureUserAffiliateWithClient(ctx, tx, input.UserID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO agent_active_periods (agent_id) VALUES ($1)", input.UserID); err != nil {
			return fmt.Errorf("open agent period: %w", err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO agent_cost_rates (agent_id, cost_rate) VALUES ($1, $2)",
			input.UserID, input.CostRate); err != nil {
			return fmt.Errorf("insert agent default cost rate: %w", err)
		}
		return nil
	})
}

func (r *agentRepository) Update(ctx context.Context, userID int64, input service.AgentUpdateInput) error {
	return withEntTx(ctx, r.client, func(ctx context.Context, tx *dbent.Client) error {
		if input.Status != nil && *input.Status == service.AgentStatusActive {
			if err := requirePersonalAgent(ctx, tx, userID); err != nil {
				return err
			}
		}
		var oldStatus string
		if err := lockAgent(ctx, tx, userID, &oldStatus); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
UPDATE agents
SET status = COALESCE($2, status),
    domain = CASE WHEN $3::text IS NULL THEN domain ELSE NULLIF($3::text, '') END,
    freeze_days = COALESCE($4, freeze_days),
    updated_at = NOW()
WHERE user_id = $1`, userID, input.Status, input.Domain, input.FreezeDays); err != nil {
			return translateAgentConflict(err)
		}
		if input.Status == nil || *input.Status == oldStatus {
			return nil
		}
		periodSQL := "UPDATE agent_active_periods SET ended_at = NOW() WHERE agent_id = $1 AND ended_at IS NULL"
		if *input.Status == service.AgentStatusActive {
			periodSQL = "INSERT INTO agent_active_periods (agent_id) VALUES ($1)"
		}
		if _, err := tx.ExecContext(ctx, periodSQL, userID); err != nil {
			return fmt.Errorf("switch agent period: %w", err)
		}
		return nil
	})
}

func (r *agentRepository) SetCostRate(ctx context.Context, userID int64, groupID *int64, costRate *float64) error {
	return withEntTx(ctx, r.client, func(ctx context.Context, tx *dbent.Client) error {
		if err := lockAgent(ctx, tx, userID, nil); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `
INSERT INTO agent_cost_rates (agent_id, group_id, cost_rate)
SELECT $1, $2, $3
WHERE $2::bigint IS NULL OR EXISTS (SELECT 1 FROM groups WHERE id = $2 AND deleted_at IS NULL)`,
			userID, groupID, costRate)
		if err != nil {
			return fmt.Errorf("insert agent cost rate: %w", err)
		}
		if affected, _ := res.RowsAffected(); affected == 0 {
			return service.ErrAgentGroupInvalid
		}
		return nil
	})
}

func (r *agentRepository) SetMarkup(ctx context.Context, userID int64, groupID *int64, markup *float64) error {
	return withEntTx(ctx, r.client, func(ctx context.Context, tx *dbent.Client) error {
		if err := lockAgent(ctx, tx, userID, nil); err != nil {
			return err
		}
		if groupID == nil {
			_, err := tx.ExecContext(ctx, "UPDATE agents SET markup = $2, updated_at = NOW() WHERE user_id = $1", userID, *markup)
			if err != nil {
				return fmt.Errorf("update agent markup: %w", err)
			}
			return nil
		}
		if markup == nil {
			_, err := tx.ExecContext(ctx, "DELETE FROM agent_group_markups WHERE agent_id = $1 AND group_id = $2", userID, *groupID)
			if err != nil {
				return fmt.Errorf("delete agent group markup: %w", err)
			}
			return nil
		}
		res, err := tx.ExecContext(ctx, `
INSERT INTO agent_group_markups (agent_id, group_id, markup)
SELECT $1, g.id, $3
FROM groups g
WHERE g.id = $2 AND g.deleted_at IS NULL AND g.subscription_type = 'standard' AND NOT g.is_exclusive
ON CONFLICT (agent_id, group_id) DO UPDATE SET markup = EXCLUDED.markup, updated_at = NOW()`,
			userID, *groupID, *markup)
		if err != nil {
			return fmt.Errorf("upsert agent group markup: %w", err)
		}
		if affected, _ := res.RowsAffected(); affected == 0 {
			return service.ErrAgentGroupInvalid
		}
		return nil
	})
}

func (r *agentRepository) CustomerMarkups(ctx context.Context, customerID int64) (service.AgentMarkups, error) {
	return r.queryMarkups(ctx, agentCustomersSQL+`
JOIN agents a ON a.user_id = ua.inviter_id AND a.status = 'active'
LEFT JOIN agent_group_markups gm ON gm.agent_id = a.user_id
WHERE ua.user_id = $1`, customerID)
}

func (r *agentRepository) DomainMarkups(ctx context.Context, domain string) (service.AgentMarkups, error) {
	return r.queryMarkups(ctx, `
FROM agents a
LEFT JOIN agent_group_markups gm ON gm.agent_id = a.user_id
WHERE a.domain = $1 AND a.status = 'active'`, domain)
}

// queryMarkups 的 from 都是代码里写死的，不接受外部输入。
func (r *agentRepository) queryMarkups(ctx context.Context, from string, arg any) (service.AgentMarkups, error) {
	var markups service.AgentMarkups
	_, err := queryAgentRows(ctx, clientFromContext(ctx, r.client), "agent markups",
		"SELECT a.markup::double precision, gm.group_id, gm.markup::double precision"+from, []any{arg},
		func(rows *sql.Rows) (struct{}, error) {
			var groupID sql.NullInt64
			var markup sql.NullFloat64
			if err := rows.Scan(&markups.Default, &groupID, &markup); err != nil {
				return struct{}{}, err
			}
			if groupID.Valid {
				if markups.Groups == nil {
					markups.Groups = make(map[int64]float64)
				}
				markups.Groups[groupID.Int64] = markup.Float64
			}
			return struct{}{}, nil
		})
	if err != nil {
		return service.AgentMarkups{}, err
	}
	return markups, nil
}

func (r *agentRepository) DomainBinding(ctx context.Context, userID int64) (service.AgentDomainBinding, error) {
	var b service.AgentDomainBinding
	err := scanSingleRow(ctx, clientFromContext(ctx, r.client), `
SELECT COALESCE(domain, ''), COALESCE(pending_domain, ''), COALESCE(domain_token, '')
FROM agents WHERE user_id = $1`, []any{userID}, &b.Domain, &b.PendingDomain, &b.Token)
	if errors.Is(err, sql.ErrNoRows) {
		return b, service.ErrAgentNotFound
	}
	if err != nil {
		return b, fmt.Errorf("get agent domain binding: %w", err)
	}
	return b, nil
}

func (r *agentRepository) DomainInUse(ctx context.Context, domain string) (bool, error) {
	return r.queryBool(ctx, "SELECT EXISTS (SELECT 1 FROM agents WHERE domain = $1)", domain)
}

func (r *agentRepository) SetPendingDomain(ctx context.Context, userID int64, domain, newToken string) error {
	// 验证码只在第一次生成，换域名时不变，代理改填错的域名后不用重新加 TXT 记录的值
	return r.updateAgent(ctx, `
UPDATE agents
SET pending_domain = NULLIF($2, ''), domain_token = COALESCE(domain_token, $3), updated_at = NOW()
WHERE user_id = $1`, service.ErrAgentNotFound, userID, domain, newToken)
}

func (r *agentRepository) ActivateDomain(ctx context.Context, userID int64, domain string) error {
	return r.updateAgent(ctx, `
UPDATE agents
SET domain = pending_domain, pending_domain = NULL, updated_at = NOW()
WHERE user_id = $1 AND pending_domain = $2`, service.ErrAgentDomainNotPending, userID, domain)
}

func (r *agentRepository) ListSites(ctx context.Context) (map[string]service.AgentSite, error) {
	sites, err := queryAgentRows(ctx, clientFromContext(ctx, r.client), "agent sites", `
SELECT `+agentSiteColumns+`
FROM agents a
LEFT JOIN agent_brands b ON b.agent_id = a.user_id AND a.status = 'active'
WHERE a.domain IS NOT NULL`, nil, scanAgentSite)
	if err != nil {
		return nil, err
	}
	byDomain := make(map[string]service.AgentSite, len(sites))
	for _, site := range sites {
		byDomain[site.Domain] = site
	}
	return byDomain, nil
}

func (r *agentRepository) CustomerSite(ctx context.Context, customerID int64) (*service.AgentSite, error) {
	// 开通代理之前就注册的客户只认识主站；管理员的邮件里不能出现代理控制的域名
	sites, err := queryAgentRows(ctx, clientFromContext(ctx, r.client), "customer site", `
SELECT `+agentSiteColumns+`
FROM user_affiliates ua
JOIN users u ON u.id = ua.user_id AND u.role <> 'admin'
JOIN agents a ON a.user_id = ua.inviter_id AND a.status = 'active' AND a.domain IS NOT NULL
             AND u.created_at >= a.created_at
LEFT JOIN agent_brands b ON b.agent_id = a.user_id
WHERE ua.user_id = $1`, []any{customerID}, scanAgentSite)
	if err != nil || len(sites) == 0 {
		return nil, err
	}
	return &sites[0], nil
}

func scanAgentSite(rows *sql.Rows) (site service.AgentSite, err error) {
	err = rows.Scan(&site.AgentID, &site.Domain, &site.SiteName, &site.SiteLogo, &site.ContactInfo, &site.DocURL)
	return site, err
}

func (r *agentRepository) Brand(ctx context.Context, userID int64) (service.AgentBrand, error) {
	var b service.AgentBrand
	err := scanSingleRow(ctx, clientFromContext(ctx, r.client),
		"SELECT "+agentBrandColumns+" FROM agent_brands WHERE agent_id = $1", []any{userID}, agentBrandFields(&b)...)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return b, fmt.Errorf("get agent brand: %w", err)
	}
	return b, nil
}

func (r *agentRepository) SetBrand(ctx context.Context, userID int64, brand service.AgentBrand) error {
	_, err := clientFromContext(ctx, r.client).ExecContext(ctx, `
WITH dropped AS (DELETE FROM agent_brand_submissions WHERE agent_id = $1)
INSERT INTO agent_brands AS b (agent_id, `+agentBrandColumns+`, announcement_version, announcement_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, 1, NOW())`+agentBrandUpsertSQL, agentBrandArgs(userID, brand)...)
	if err != nil {
		return fmt.Errorf("save agent brand: %w", err)
	}
	return nil
}

func (r *agentRepository) BrandSubmission(ctx context.Context, userID int64) (*service.AgentBrandSubmission, error) {
	var s service.AgentBrandSubmission
	err := scanSingleRow(ctx, clientFromContext(ctx, r.client),
		"SELECT id, status, reject_reason, submitted_at, "+agentBrandColumns+" FROM agent_brand_submissions WHERE agent_id = $1",
		[]any{userID}, append([]any{&s.ID, &s.Status, &s.RejectReason, &s.SubmittedAt}, agentBrandFields(&s.Brand)...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get agent brand submission: %w", err)
	}
	return &s, nil
}

func (r *agentRepository) SubmitBrand(ctx context.Context, userID int64, brand service.AgentBrand) error {
	_, err := clientFromContext(ctx, r.client).ExecContext(ctx, `
INSERT INTO agent_brand_submissions (agent_id, `+agentBrandColumns+`)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (agent_id) DO UPDATE
SET id = EXCLUDED.id,
    site_name = EXCLUDED.site_name,
    site_logo = EXCLUDED.site_logo,
    contact_info = EXCLUDED.contact_info,
    doc_url = EXCLUDED.doc_url,
    announcement_title = EXCLUDED.announcement_title,
    announcement_content = EXCLUDED.announcement_content,
    status = EXCLUDED.status,
    reject_reason = EXCLUDED.reject_reason,
    submitted_at = EXCLUDED.submitted_at`, agentBrandArgs(userID, brand)...)
	if err != nil {
		return fmt.Errorf("submit agent brand: %w", err)
	}
	return nil
}

func (r *agentRepository) ListBrandReviews(ctx context.Context) ([]service.AgentBrandReview, error) {
	return queryAgentRows(ctx, clientFromContext(ctx, r.client), "agent brand reviews", `
SELECT s.id, s.status, s.submitted_at, s.agent_id, COALESCE(u.email, ''), COALESCE(a.domain, ''),
       s.site_name, s.site_logo, s.contact_info, s.doc_url, s.announcement_title, s.announcement_content,
       COALESCE(b.site_name, ''), COALESCE(b.site_logo, ''), COALESCE(b.contact_info, ''), COALESCE(b.doc_url, ''),
       COALESCE(b.announcement_title, ''), COALESCE(b.announcement_content, '')
FROM agent_brand_submissions s
JOIN agents a ON a.user_id = s.agent_id
LEFT JOIN users u ON u.id = s.agent_id
LEFT JOIN agent_brands b ON b.agent_id = s.agent_id
WHERE s.status = 'pending'
ORDER BY s.submitted_at, s.id`, nil, func(rows *sql.Rows) (service.AgentBrandReview, error) {
		var v service.AgentBrandReview
		dest := []any{&v.ID, &v.Status, &v.SubmittedAt, &v.AgentID, &v.Email, &v.Domain}
		dest = append(dest, agentBrandFields(&v.Brand)...)
		return v, rows.Scan(append(dest, agentBrandFields(&v.Live)...)...)
	})
}

func (r *agentRepository) ApproveBrand(ctx context.Context, submissionID int64) error {
	return r.updateAgent(ctx, `
WITH approved AS (
    DELETE FROM agent_brand_submissions WHERE id = $1 AND status = 'pending'
    RETURNING agent_id, `+agentBrandColumns+`
)
INSERT INTO agent_brands AS b (agent_id, `+agentBrandColumns+`, announcement_version, announcement_at)
SELECT agent_id, `+agentBrandColumns+`, 1, NOW() FROM approved`+agentBrandUpsertSQL,
		service.ErrAgentBrandReviewStale, submissionID)
}

func (r *agentRepository) RejectBrand(ctx context.Context, submissionID int64, reason string) error {
	return r.updateAgent(ctx, `
UPDATE agent_brand_submissions SET status = 'rejected', reject_reason = $2
WHERE id = $1 AND status = 'pending'`, service.ErrAgentBrandReviewStale, submissionID, reason)
}

// agentBrandFields 和 agentBrandArgs 的顺序与 agentBrandColumns 一致。
func agentBrandFields(b *service.AgentBrand) []any {
	return []any{&b.SiteName, &b.SiteLogo, &b.ContactInfo, &b.DocURL, &b.AnnouncementTitle, &b.AnnouncementContent}
}

func agentBrandArgs(agentID int64, b service.AgentBrand) []any {
	return []any{agentID, b.SiteName, b.SiteLogo, b.ContactInfo, b.DocURL, b.AnnouncementTitle, b.AnnouncementContent}
}

func (r *agentRepository) SiteAnnouncement(ctx context.Context, agentID, userID int64) (*service.UserAnnouncement, error) {
	var a service.UserAnnouncement
	var readAt sql.NullTime
	err := scanSingleRow(ctx, clientFromContext(ctx, r.client), `
SELECT b.announcement_version, b.announcement_title, b.announcement_content, b.announcement_at, r.read_at
FROM agent_brands b
LEFT JOIN agent_announcement_reads r
       ON r.agent_id = b.agent_id AND r.user_id = $2 AND r.version = b.announcement_version
WHERE b.agent_id = $1 AND b.announcement_title <> ''`, []any{agentID, userID},
		&a.Announcement.ID, &a.Announcement.Title, &a.Announcement.Content, &a.Announcement.CreatedAt, &readAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get agent announcement: %w", err)
	}
	a.Announcement.UpdatedAt = a.Announcement.CreatedAt
	a.Announcement.NotifyMode = service.AnnouncementNotifyModePopup
	if readAt.Valid {
		a.ReadAt = &readAt.Time
	}
	return &a, nil
}

func (r *agentRepository) MarkSiteAnnouncementRead(ctx context.Context, agentID, userID, announcementID int64) error {
	res, err := clientFromContext(ctx, r.client).ExecContext(ctx, `
INSERT INTO agent_announcement_reads (agent_id, user_id, version)
SELECT agent_id, $2, announcement_version
FROM agent_brands
WHERE agent_id = $1 AND announcement_version = $3 AND announcement_title <> ''
ON CONFLICT (agent_id, user_id) DO UPDATE SET version = EXCLUDED.version, read_at = NOW()`, agentID, userID, announcementID)
	if err != nil {
		return fmt.Errorf("mark agent announcement read: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return service.ErrAnnouncementNotFound
	}
	return nil
}

func (r *agentRepository) updateAgent(ctx context.Context, query string, noRows error, args ...any) error {
	res, err := clientFromContext(ctx, r.client).ExecContext(ctx, query, args...)
	if err != nil {
		return translateAgentConflict(err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return noRows
	}
	return nil
}

func (r *agentRepository) Totals(ctx context.Context, userID int64, since time.Time) (service.AgentTotals, error) {
	var t service.AgentTotals
	err := scanSingleRow(ctx, clientFromContext(ctx, r.client),
		"SELECT "+agentTotalsColumns+" FROM "+agentSalesSQL+" WHERE s.agent_id = $1 AND s.sold_at >= $2",
		[]any{userID, since}, &t.Requests, &t.Revenue, &t.Cost, &t.Profit, &t.PlanProfit)
	if err != nil {
		return t, fmt.Errorf("query agent totals: %w", err)
	}
	return t, nil
}

func (r *agentRepository) DailyTotals(ctx context.Context, userID int64, since time.Time, tz string) ([]service.AgentDailyPoint, error) {
	return queryAgentRows(ctx, clientFromContext(ctx, r.client), "agent daily totals", `
SELECT to_char(s.sold_at AT TIME ZONE $3, 'YYYY-MM-DD') AS day, `+agentTotalsColumns+`
FROM `+agentSalesSQL+`
WHERE s.agent_id = $1 AND s.sold_at >= $2
GROUP BY day
ORDER BY day`, []any{userID, since, tz}, func(rows *sql.Rows) (p service.AgentDailyPoint, err error) {
		err = rows.Scan(&p.Date, &p.Requests, &p.Revenue, &p.Cost, &p.Profit, &p.PlanProfit)
		return p, err
	})
}

func (r *agentRepository) Balance(ctx context.Context, userID int64, today time.Time) (service.AgentBalance, error) {
	return queryAgentBalance(ctx, clientFromContext(ctx, r.client), userID, today)
}

func (r *agentRepository) CashRates(ctx context.Context, userID int64) ([]service.AgentCashRate, error) {
	return queryAgentRows(ctx, clientFromContext(ctx, r.client), "agent cash rates", `
SELECT COALESCE(NULLIF(UPPER(o.provider_snapshot->>'currency'), ''), 'CNY') AS currency,
       (SUM(`+agentNetPaidSQL+`) / SUM(COALESCE(po.amount, o.amount - o.bonus_amount)))::double precision
FROM agents a
JOIN user_affiliates ua ON ua.inviter_id = a.user_id
JOIN payment_orders o ON o.user_id = ua.user_id
LEFT JOIN agent_plan_orders po ON po.order_id = o.id AND po.agent_id = a.user_id
WHERE a.user_id = $1
  AND (po.order_id IS NOT NULL OR (`+agentPaidOrderSQL+`))
GROUP BY currency
HAVING SUM(COALESCE(po.amount, o.amount - o.bonus_amount)) > 0`, []any{userID}, func(rows *sql.Rows) (c service.AgentCashRate, err error) {
		err = rows.Scan(&c.Currency, &c.PerCredit)
		return c, err
	})
}

// 与 Group.BaseRateMultiplierAt 一致，起点包含、终点不含。
const agentCurrentGroupRateSQL = `(CASE WHEN g.temporary_rate_enabled AND g.temporary_rate_multiplier > 0
    AND g.temporary_rate_starts_at <= NOW() AND NOW() < g.temporary_rate_ends_at
    THEN g.temporary_rate_multiplier ELSE g.rate_multiplier END)`

func (r *agentRepository) ListPublicGroupPrices(ctx context.Context, userID int64) ([]service.AgentGroupPrice, error) {
	return queryAgentRows(ctx, clientFromContext(ctx, r.client), "agent group prices", `
SELECT g.id, g.name, g.platform, `+agentCurrentGroupRateSQL+`::double precision,
       `+agentCostRateSQL("a.user_id", "g.id", "NOW()")+`::double precision,
       COALESCE(gm.markup, a.markup)::double precision, gm.markup::double precision
FROM agents a
CROSS JOIN groups g
LEFT JOIN agent_group_markups gm ON gm.agent_id = a.user_id AND gm.group_id = g.id
WHERE a.user_id = $1
  AND g.deleted_at IS NULL AND g.status = 'active'
  AND g.subscription_type = 'standard' AND NOT g.is_exclusive
ORDER BY g.sort_order, g.id`, []any{userID}, func(rows *sql.Rows) (p service.AgentGroupPrice, err error) {
		err = rows.Scan(&p.GroupID, &p.Name, &p.Platform, &p.RateMultiplier, &p.CostRate, &p.Markup, &p.CustomMarkup)
		return p, err
	})
}

func (r *agentRepository) ListPlanPrices(ctx context.Context, userID int64) ([]service.AgentPlanPrice, error) {
	return queryAgentRows(ctx, clientFromContext(ctx, r.client), "agent plan prices", `
SELECT p.id, p.plan_type, p.name, g.name, p.price::double precision, p.currency, p.validity_days, p.validity_unit,
       `+agentCostRateSQL("a.user_id", "g.id", "NOW()")+`::double precision
FROM agents a
CROSS JOIN (
    SELECT id, 'subscription' AS plan_type, name, group_id, price, currency, validity_days, validity_unit, sort_order
    FROM subscription_plans WHERE for_sale
    UNION ALL
    SELECT id, 'month_card', name, group_id, price_cny, 'CNY', 30, 'day', sort_order
    FROM month_card_products
    WHERE for_sale AND (sale_starts_at IS NULL OR sale_starts_at <= NOW())
                   AND (sale_ends_at IS NULL OR NOW() < sale_ends_at)
) p
JOIN groups g ON g.id = p.group_id
WHERE a.user_id = $1
  AND g.deleted_at IS NULL AND g.status = 'active' AND g.subscription_type = 'subscription'
ORDER BY p.sort_order, p.id, p.plan_type`, []any{userID}, func(rows *sql.Rows) (p service.AgentPlanPrice, err error) {
		err = rows.Scan(&p.PlanID, &p.PlanType, &p.Name, &p.GroupName, &p.Price, &p.Currency, &p.ValidityDays, &p.ValidityUnit, &p.CostRate)
		return p, err
	})
}

func (r *agentRepository) ListGroupStats(ctx context.Context, userID int64, since time.Time) ([]service.AgentGroupStats, error) {
	return queryAgentRows(ctx, clientFromContext(ctx, r.client), "agent group stats", `
SELECT g.id, g.name, g.platform, g.subscription_type = 'subscription', `+agentCurrentGroupRateSQL+`::double precision,
       `+agentCostRateSQL("a.user_id", "g.id", "NOW()")+`::double precision,
       COALESCE(gm.markup, a.markup)::double precision, gm.markup::double precision,
       (SELECT c.cost_rate::double precision FROM agent_cost_rates c
        WHERE c.agent_id = a.user_id AND c.group_id = g.id
        ORDER BY c.effective_from DESC, c.id DESC LIMIT 1),
       COALESCE(h.revenue, 0)::double precision,
       COALESCE(h.base_revenue, 0)::double precision,
       COALESCE(h.cost, 0)::double precision,
       COALESCE(h.account_cost, 0)::double precision
FROM agents a
CROSS JOIN groups g
LEFT JOIN agent_group_markups gm ON gm.agent_id = a.user_id AND gm.group_id = g.id
LEFT JOIN (
    SELECT group_id, SUM(revenue) AS revenue, SUM(base_revenue) AS base_revenue,
           SUM(cost) AS cost, SUM(account_cost) AS account_cost
    FROM `+agentSalesSQL+`
    WHERE agent_id = $1 AND sold_at >= $2
    GROUP BY group_id
) h ON h.group_id = g.id
WHERE a.user_id = $1
  AND g.deleted_at IS NULL AND g.status = 'active'
  AND (g.subscription_type = 'standard'
       OR EXISTS (SELECT 1 FROM subscription_plans p WHERE p.group_id = g.id)
       OR EXISTS (SELECT 1 FROM month_card_products p WHERE p.group_id = g.id))
ORDER BY g.sort_order, g.id`, []any{userID, since}, func(rows *sql.Rows) (s service.AgentGroupStats, err error) {
		err = rows.Scan(&s.GroupID, &s.Name, &s.Platform, &s.Subscription, &s.RateMultiplier, &s.CostRate, &s.Markup, &s.CustomMarkup, &s.CustomCostRate,
			&s.Revenue, &s.BaseRevenue, &s.Cost, &s.AccountCost)
		return s, err
	})
}

func (r *agentRepository) ListCustomers(ctx context.Context, userID int64, page, pageSize int) ([]service.AgentCustomer, int64, error) {
	var total int64
	if err := scanSingleRow(ctx, clientFromContext(ctx, r.client), "SELECT COUNT(*) "+agentCustomersSQL+" WHERE ua.inviter_id = $1", []any{userID}, &total); err != nil {
		return nil, 0, fmt.Errorf("count agent customers: %w", err)
	}
	items, err := queryAgentRows(ctx, clientFromContext(ctx, r.client), "agent customers", `
SELECT ua.user_id, COALESCE(u.email, ''), COALESCE(u.username, ''), COALESCE(u.created_at, ua.created_at),
       COALESCE(l.credited, 0)::double precision,
       COALESCE(h.requests, 0)::bigint,
       COALESCE(h.revenue, 0)::double precision,
       COALESCE(h.cost, 0)::double precision,
       COALESCE(h.revenue - h.cost, 0)::double precision,
       COALESCE(h.plan_profit, 0)::double precision`+agentCustomersSQL+`
LEFT JOIN (
    SELECT customer_id, SUM(requests) AS requests, SUM(revenue) AS revenue, SUM(cost) AS cost, SUM(plan_profit) AS plan_profit
    FROM `+agentSalesSQL+` WHERE agent_id = $1 GROUP BY customer_id
) h ON h.customer_id = ua.user_id
LEFT JOIN (
    SELECT customer_id, SUM(amount) AS credited
    FROM agent_ledger WHERE agent_id = $1 AND kind = 'margin' GROUP BY customer_id
) l ON l.customer_id = ua.user_id
WHERE ua.inviter_id = $1
ORDER BY COALESCE(h.revenue, 0) DESC, ua.user_id DESC
LIMIT $2 OFFSET $3`, []any{userID, pageSize, (page - 1) * pageSize}, func(rows *sql.Rows) (c service.AgentCustomer, err error) {
		err = rows.Scan(&c.UserID, &c.Email, &c.Username, &c.JoinedAt, &c.Credited, &c.Requests, &c.Revenue, &c.Cost, &c.Profit, &c.PlanProfit)
		return c, err
	})
	return items, total, err
}

func (r *agentRepository) ListLedger(ctx context.Context, userID int64, page, pageSize int) ([]service.AgentLedgerEntry, int64, error) {
	var total int64
	if err := scanSingleRow(ctx, clientFromContext(ctx, r.client), "SELECT COUNT(*) FROM agent_ledger WHERE agent_id = $1", []any{userID}, &total); err != nil {
		return nil, 0, fmt.Errorf("count agent ledger: %w", err)
	}
	items, err := queryAgentRows(ctx, clientFromContext(ctx, r.client), "agent ledger", `
SELECT l.id, l.kind, l.amount::double precision, to_char(l.entry_date, 'YYYY-MM-DD'),
       l.customer_id, COALESCE(u.email, ''), l.order_id, l.note, l.created_at
FROM agent_ledger l
LEFT JOIN users u ON u.id = l.customer_id
WHERE l.agent_id = $1
ORDER BY l.entry_date DESC, l.id DESC
LIMIT $2 OFFSET $3`, []any{userID, pageSize, (page - 1) * pageSize}, func(rows *sql.Rows) (e service.AgentLedgerEntry, err error) {
		err = rows.Scan(&e.ID, &e.Kind, &e.Amount, &e.EntryDate, &e.CustomerID, &e.CustomerEmail, &e.OrderID, &e.Note, &e.CreatedAt)
		return e, err
	})
	return items, total, err
}

func (r *agentRepository) ListAdminSummaries(ctx context.Context, today, recentSince time.Time) ([]service.AgentAdminSummary, error) {
	return queryAgentRows(ctx, clientFromContext(ctx, r.client), "agent summaries", `
SELECT a.user_id, COALESCE(u.email, ''), COALESCE(u.username, ''),
       a.status, COALESCE(a.domain, ''), a.freeze_days, a.markup::double precision, a.created_at,
       `+agentCostRateSQL("a.user_id", "NULL", "NOW()")+`::double precision,
       COALESCE((SELECT aff_code FROM user_affiliates WHERE user_id = a.user_id), ''),
       (SELECT COUNT(*) `+agentCustomersSQL+` WHERE ua.inviter_id = a.user_id),
       total.*, recent.*, balance.*
FROM agents a
LEFT JOIN users u ON u.id = a.user_id
CROSS JOIN LATERAL (SELECT `+agentTotalsColumns+` FROM `+agentSalesSQL+` WHERE s.agent_id = a.user_id) total
CROSS JOIN LATERAL (
    SELECT `+agentTotalsColumns+`, COALESCE(SUM(s.account_cost), 0)::double precision
    FROM `+agentSalesSQL+` WHERE s.agent_id = a.user_id AND s.sold_at >= $2
) recent
CROSS JOIN LATERAL (SELECT `+agentBalanceColumns+` FROM agent_ledger l WHERE l.agent_id = a.user_id) balance
ORDER BY a.created_at DESC, a.user_id DESC`, []any{today.Format(agentDateLayout), recentSince}, func(rows *sql.Rows) (s service.AgentAdminSummary, err error) {
		err = rows.Scan(&s.UserID, &s.Email, &s.Username, &s.Status, &s.Domain, &s.FreezeDays, &s.Markup, &s.CreatedAt,
			&s.DefaultCostRate, &s.AffCode, &s.CustomerCount,
			&s.Total.Requests, &s.Total.Revenue, &s.Total.Cost, &s.Total.Profit, &s.Total.PlanProfit,
			&s.Recent.Requests, &s.Recent.Revenue, &s.Recent.Cost, &s.Recent.Profit, &s.Recent.PlanProfit, &s.RecentAccountCost,
			&s.Balance.Credited, &s.Balance.Adjusted, &s.Balance.Available, &s.Balance.Frozen, &s.Balance.PaidOut)
		return s, err
	})
}

func (r *agentRepository) AddLedgerEntry(ctx context.Context, input service.AgentLedgerInput) error {
	return withEntTx(ctx, r.client, func(ctx context.Context, tx *dbent.Client) error {
		// 锁住代理行，避免两笔结算同时通过可结算金额检查
		if err := lockAgent(ctx, tx, input.AgentID, nil); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO agent_ledger (agent_id, kind, amount, entry_date, ref, note)
VALUES ($1, $2, $3, $4::date, $5, $6)`,
			input.AgentID, input.Kind, input.Amount, input.EntryDate.Format(agentDateLayout), input.RequestID, input.Note); err != nil {
			return translatePersistenceError(err, nil, service.ErrAgentLedgerDuplicate)
		}
		if input.Kind == service.AgentLedgerAdjust {
			return nil
		}

		balance, err := queryAgentBalance(ctx, tx, input.AgentID, input.EntryDate)
		if err != nil {
			return err
		}
		if balance.Available < 0 {
			return service.ErrAgentPayoutExceeds
		}
		if input.Kind != service.AgentLedgerPayoutBalance {
			return nil
		}
		affected, err := tx.User.Update().
			Where(user.IDEQ(input.AgentID)).
			AddBalance(-input.Amount).
			AddTotalRecharged(-input.Amount).
			Save(ctx)
		if err != nil {
			return fmt.Errorf("credit agent balance: %w", err)
		}
		if affected == 0 {
			return service.ErrUserNotFound
		}
		return nil
	})
}

func lockAgent(ctx context.Context, tx *dbent.Client, userID int64, status *string) error {
	var current string
	err := scanSingleRow(ctx, tx, "SELECT status FROM agents WHERE user_id = $1 FOR UPDATE", []any{userID}, &current)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrAgentNotFound
	}
	if err != nil {
		return fmt.Errorf("lock agent: %w", err)
	}
	if status != nil {
		*status = current
	}
	return nil
}

func queryAgentBalance(ctx context.Context, q sqlQueryer, userID int64, today time.Time) (service.AgentBalance, error) {
	var b service.AgentBalance
	err := scanSingleRow(ctx, q, "SELECT "+agentBalanceColumns+`
FROM agents a
JOIN agent_ledger l ON l.agent_id = a.user_id
WHERE a.user_id = $2`, []any{today.Format(agentDateLayout), userID}, &b.Credited, &b.Adjusted, &b.Available, &b.Frozen, &b.PaidOut)
	if err != nil {
		return b, fmt.Errorf("query agent balance: %w", err)
	}
	return b, nil
}

func queryAgentRows[T any](ctx context.Context, q sqlQueryer, what, query string, args []any, scan func(*sql.Rows) (T, error)) (items []T, err error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query %s: %w", what, err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()

	items = []T{}
	for rows.Next() {
		item, scanErr := scan(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan %s: %w", what, scanErr)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func translateAgentConflict(err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && strings.Contains(pqErr.Constraint, "domain") {
		return service.ErrAgentDomainTaken.WithCause(err)
	}
	return translatePersistenceError(err, nil, service.ErrAgentAlreadyExists)
}
