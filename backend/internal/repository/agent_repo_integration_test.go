//go:build integration

package repository

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// agentFixture 的所有数据都在一个会回滚的事务里；事务内 NOW() 不变，所以时间点都用 SQL 显式改写。
type agentFixture struct {
	t         *testing.T
	ctx       context.Context
	client    *dbent.Client
	repo      service.AgentRepository
	start     time.Time // 代理开通时间，整点
	today     time.Time
	agentID   int64
	accountID int64
	apiKeys   map[int64]int64
	seq       int
	// creditRate 是每实付 1 元折合的平台额度
	creditRate float64
}

func agentStatusUpdate(status string) service.AgentUpdateInput {
	return service.AgentUpdateInput{Status: &status}
}

func newAgentFixture(t *testing.T, costRate float64) *agentFixture {
	t.Helper()
	tx := testEntTx(t)
	now := time.Now().UTC()
	f := &agentFixture{
		t:       t,
		ctx:     dbent.NewTxContext(context.Background(), tx),
		client:  tx.Client(),
		repo:    NewAgentRepository(tx.Client()),
		start:   now.AddDate(0, 0, -10).Truncate(time.Hour),
		today:   now.Truncate(24 * time.Hour),
		apiKeys: map[int64]int64{},

		creditRate: 1,
	}
	f.accountID = mustCreateAccount(t, f.client, &service.Account{Name: f.unique("agent-account")}).ID
	f.agentID = f.newAgent(costRate)
	return f
}

func (f *agentFixture) unique(prefix string) string {
	f.seq++
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), f.seq)
}

func (f *agentFixture) exec(query string, args ...any) {
	f.t.Helper()
	_, err := f.client.ExecContext(f.ctx, query, args...)
	require.NoError(f.t, err)
}

// try 用保存点隔离预期会失败的写入：PostgreSQL 事务里语句报错后，整个事务会不可用。
func (f *agentFixture) try(fn func() error) error {
	f.t.Helper()
	f.exec("SAVEPOINT agent_try")
	err := fn()
	if err != nil {
		f.exec("ROLLBACK TO SAVEPOINT agent_try")
	}
	return err
}

func (f *agentFixture) newUser() int64 {
	f.t.Helper()
	return mustCreateUser(f.t, f.client, &service.User{Email: f.unique("agent") + "@example.com"}).ID
}

func (f *agentFixture) newAgent(costRate float64) int64 {
	f.t.Helper()
	id := f.newUser()
	require.NoError(f.t, f.repo.Create(f.ctx, service.AgentCreateInput{UserID: id, FreezeDays: 7, CostRate: costRate}))
	f.exec("UPDATE agents SET created_at = $2 WHERE user_id = $1", id, f.start)
	f.exec("UPDATE agent_active_periods SET started_at = $2 WHERE agent_id = $1", id, f.start)
	f.exec("UPDATE agent_cost_rates SET effective_from = $2 WHERE agent_id = $1", id, f.start)
	return id
}

func (f *agentFixture) newCustomer(agentID int64) int64 {
	f.t.Helper()
	id := f.newUser()
	bound, err := NewAffiliateRepository(f.client, nil).BindInviter(f.ctx, id, agentID)
	require.NoError(f.t, err)
	require.True(f.t, bound)
	f.apiKeys[id] = mustCreateApiKey(f.t, f.client, &service.APIKey{UserID: id, Key: f.unique("sk-agent")}).ID
	return id
}

func (f *agentFixture) newGroup(g service.Group) int64 {
	f.t.Helper()
	g.Name = f.unique("agent-group")
	return mustCreateGroup(f.t, f.client, &g).ID
}

func (f *agentFixture) addRate(groupID any, rate any, from time.Time) {
	f.t.Helper()
	f.exec("INSERT INTO agent_cost_rates (agent_id, group_id, cost_rate, effective_from) VALUES ($1, $2, $3, $4)",
		f.agentID, groupID, rate, from)
}

func (f *agentFixture) use(customerID int64, groupID any, amount float64, at time.Time) {
	f.t.Helper()
	f.useBilled(customerID, groupID, amount, at, service.BillingTypeBalance)
}

func (f *agentFixture) useBilled(customerID int64, groupID any, amount float64, at time.Time, billingType int8) {
	f.t.Helper()
	f.insertUsage(customerID, groupID, amount, nil, at, billingType)
}

// useMarkedUp 记一笔主站价为 price、代理加价 markup 倍的用量。
func (f *agentFixture) useMarkedUp(customerID int64, groupID any, price, markup float64, at time.Time) {
	f.t.Helper()
	f.insertUsage(customerID, groupID, price, markup, at, service.BillingTypeBalance)
}

func (f *agentFixture) insertUsage(customerID int64, groupID any, price float64, markup any, at time.Time, billingType int8) string {
	f.t.Helper()
	requestID := f.unique("req")
	f.exec(`
INSERT INTO usage_logs (user_id, api_key_id, account_id, group_id, request_id, model, total_cost, actual_cost, agent_markup,
                        account_rate_multiplier, billing_type, created_at)
VALUES ($1, $2, $3, $4, $5, 'claude-test', $6::numeric * 2, $6::numeric * COALESCE($7::numeric, 1), $7::numeric, 0.3, $8, $9)`,
		customerID, f.apiKeys[customerID], f.accountID, groupID, requestID, price, markup, billingType, at)
	return requestID
}

func (f *agentFixture) cover(requestID string, amount float64) {
	f.t.Helper()
	f.exec(`
INSERT INTO site_shared_credit_allocations (request_id, api_key_id, user_id, group_id, amount_usd, covered_cost_usd)
SELECT request_id, api_key_id, user_id, group_id, $2, $2 FROM usage_logs WHERE request_id = $1`, requestID, amount)
}

func (f *agentFixture) pay(customerID int64, amount, payAmount, feeRate float64, at time.Time) int64 {
	f.t.Helper()
	return f.order("balance", nil, customerID, amount, payAmount, feeRate, at)
}

// buyPlan 记一笔已完成的套餐订单，price 是套餐标价，payAmount 是含手续费的实付。
func (f *agentFixture) buyPlan(customerID, groupID int64, price, payAmount, feeRate float64, at time.Time) int64 {
	f.t.Helper()
	return f.order("subscription", &groupID, customerID, price, payAmount, feeRate, at)
}

func (f *agentFixture) order(orderType string, groupID *int64, customerID int64, amount, payAmount, feeRate float64, at time.Time) int64 {
	f.t.Helper()
	order, err := f.client.PaymentOrder.Create().
		SetUserID(customerID).SetUserEmail("customer@example.com").SetUserName("customer").
		SetAmount(amount).SetPayAmount(payAmount).SetFeeRate(feeRate).
		SetRechargeCode(f.unique("PAY")).SetOutTradeNo(f.unique("trade")).
		SetPaymentType("alipay").SetPaymentTradeNo(f.unique("no")).
		SetOrderType(orderType).SetNillableSubscriptionGroupID(groupID).SetStatus("COMPLETED").
		SetPaidAt(at).SetCompletedAt(at).SetExpiresAt(at.Add(time.Hour)).
		SetClientIP("127.0.0.1").SetSrcHost("example.com").
		Save(f.ctx)
	require.NoError(f.t, err)
	return order.ID
}

func (f *agentFixture) refund(orderID int64, status string, amount float64) {
	f.t.Helper()
	f.exec("UPDATE payment_orders SET status = $2, refund_amount = $3 WHERE id = $1", orderID, status, amount)
}

func (f *agentFixture) settle() {
	f.t.Helper()
	result, err := f.repo.Settle(f.ctx, f.today, f.creditRate)
	require.NoError(f.t, err)
	require.True(f.t, result.Ran)
}

func (f *agentFixture) requireCredited(customerID int64, want float64, msg string) {
	f.t.Helper()
	got := querySingleFloat(f.t, f.ctx, f.client,
		"SELECT COALESCE(SUM(amount), 0)::double precision FROM agent_ledger WHERE customer_id = $1 AND kind = 'margin'", customerID)
	require.InDelta(f.t, want, got, 1e-8, msg)
}

func (f *agentFixture) requireTotals(agentID int64, revenue, cost float64) {
	f.t.Helper()
	totals, err := f.repo.Totals(f.ctx, agentID, time.Time{})
	require.NoError(f.t, err)
	require.InDelta(f.t, revenue, totals.Revenue, 1e-8)
	require.InDelta(f.t, cost, totals.Cost, 1e-8)
	require.InDelta(f.t, revenue-cost, totals.Profit, 1e-8)
}

func TestAgentSettle_RateHistoryIdempotencyAndRefunds(t *testing.T) {
	f := newAgentFixture(t, 0.7)
	customer := f.newCustomer(f.agentID)
	group := f.newGroup(service.Group{RateMultiplier: 0.5})
	order := f.pay(customer, 100, 100, 0, f.start.Add(time.Hour))

	// 同一个小时内改折扣：前 20 按 0.7，后 20 按 0.75；另有 10 没有分组，走默认折扣 0.8
	hour := f.start.Add(24 * time.Hour)
	f.addRate(group, 0.7, f.start)
	f.addRate(group, 0.75, hour.Add(30*time.Minute))
	f.addRate(nil, 0.8, f.start.Add(time.Hour))
	f.use(customer, group, 20, hour.Add(10*time.Minute))
	f.use(customer, group, 20, hour.Add(50*time.Minute))
	f.use(customer, nil, 10, hour.Add(20*time.Minute))

	const margin = 20*0.3 + 20*0.25 + 10*0.2
	for range 10 {
		f.settle()
		f.requireCredited(customer, margin, "重复执行金额不变")
		f.requireTotals(f.agentID, 50, 50-margin)
	}
	require.Equal(t, 1, querySingleInt(t, f.ctx, f.client,
		"SELECT COUNT(*) FROM agent_ledger WHERE agent_id = $1", f.agentID), "同一客户同一天只有一行")

	for _, status := range []string{"REFUND_REQUESTED", "REFUNDING", "REFUND_PENDING", "REFUND_FAILED"} {
		f.refund(order, status, 100)
		f.settle()
		f.requireCredited(customer, margin, "退款未成功时不扣毛利: "+status)
	}
	f.refund(order, "PARTIALLY_REFUNDED", 75)
	f.settle()
	f.requireCredited(customer, margin/2, "实付降到消费的一半")

	f.refund(order, "REFUNDED", 100)
	f.settle()
	f.requireCredited(customer, 0, "全额退款归零")
}

func TestAgentSettle_OnlyCountsPaidBalanceUsage(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	at := f.start.Add(5 * time.Hour)

	gifted := f.newCustomer(f.agentID)
	f.pay(gifted, 10, 10, 0, at)
	f.use(gifted, nil, 20, at)

	subscriber := f.newCustomer(f.agentID)
	f.pay(subscriber, 100, 100, 0, at)
	f.useBilled(subscriber, nil, 50, at, service.BillingTypeSubscription)

	paidBefore := f.newCustomer(f.agentID)
	f.pay(paidBefore, 100, 100, 0, f.start.Add(-time.Minute))
	f.use(paidBefore, nil, 30, f.start.Add(-time.Minute))
	f.use(paidBefore, nil, 10, at)

	f.settle()
	f.requireCredited(gifted, 2, "充 10 赠 10 用 20，只有一半算收益")
	f.requireCredited(subscriber, 0, "订阅用量不进账本")
	f.requireCredited(paidBefore, 0, "开通代理前的充值已走普通返利")
	f.requireTotals(f.agentID, 30, 24)
}

func TestAgentSettle_LateLogsAndPausedPeriod(t *testing.T) {
	f := newAgentFixture(t, 0.9)
	customer := f.newCustomer(f.agentID)
	f.pay(customer, 1000, 1000, 0, f.start)

	hour := f.start.Add(48 * time.Hour)
	f.use(customer, nil, 10, hour.Add(5*time.Minute))
	f.settle()
	f.requireTotals(f.agentID, 10, 9)

	// 停用 20 分钟后恢复，都发生在同一个小时桶里
	require.NoError(t, f.repo.Update(f.ctx, f.agentID, agentStatusUpdate(service.AgentStatusDisabled)))
	f.exec("UPDATE agent_active_periods SET ended_at = $2 WHERE agent_id = $1 AND ended_at IS NOT NULL", f.agentID, hour.Add(20*time.Minute))
	require.NoError(t, f.repo.Update(f.ctx, f.agentID, agentStatusUpdate(service.AgentStatusActive)))
	f.exec("UPDATE agent_active_periods SET started_at = $2 WHERE agent_id = $1 AND ended_at IS NULL", f.agentID, hour.Add(40*time.Minute))
	f.use(customer, nil, 100, hour.Add(30*time.Minute))
	f.use(customer, nil, 20, hour.Add(50*time.Minute))
	f.settle()
	f.requireTotals(f.agentID, 30, 27)

	// 更新的桶出现后，窗口内迟到的日志仍会补上，已汇总的整点桶不会被截断
	f.use(customer, nil, 1, hour.Add(4*time.Hour+30*time.Minute))
	f.settle()
	f.use(customer, nil, 5, hour.Add(2*time.Hour))
	f.settle()
	f.requireTotals(f.agentID, 36, 32.4)
}

func TestAgentSettle_SkipsWhenAnotherInstanceHoldsLock(t *testing.T) {
	ctx := context.Background()
	holder := testTx(t)
	_, err := holder.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", agentSettleLockID)
	require.NoError(t, err)

	result, err := NewAgentRepository(testEntClient(t)).Settle(ctx, time.Now(), 1)
	require.NoError(t, err)
	require.False(t, result.Ran)
}

func TestAgentQueries_AreIsolatedPerAgent(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	other := f.newAgent(0.5)
	mine, theirs := f.newCustomer(f.agentID), f.newCustomer(other)
	at := f.today.AddDate(0, 0, -1).Add(6 * time.Hour)
	for _, c := range []int64{mine, theirs} {
		f.pay(c, 114, 104, 4, at)
		f.use(c, nil, 10, at)
	}
	f.settle()

	customers, total, err := f.repo.ListCustomers(f.ctx, f.agentID, 1, 20)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, customers, 1)
	require.Equal(t, mine, customers[0].UserID)
	require.InDelta(t, 2, customers[0].Profit, 1e-8)
	require.InDelta(t, 2, customers[0].Credited, 1e-8)

	ledger, total, err := f.repo.ListLedger(f.ctx, f.agentID, 1, 20)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, mine, *ledger[0].CustomerID)

	f.requireTotals(f.agentID, 10, 8)
	f.requireTotals(other, 10, 5)

	points, err := f.repo.DailyTotals(f.ctx, f.agentID, f.today.AddDate(0, 0, -7), "Asia/Shanghai")
	require.NoError(t, err)
	require.Len(t, points, 1)
	require.Equal(t, at.Format("2006-01-02"), points[0].Date)

	rates, err := f.repo.CashRates(f.ctx, f.agentID)
	require.NoError(t, err)
	require.Len(t, rates, 1)
	require.Equal(t, "CNY", rates[0].Currency)
	require.InDelta(t, 100.0/114, rates[0].PerCredit, 1e-8, "扣掉 4% 手续费后的实付 ÷ 到账额度")

	summaries, err := f.repo.ListAdminSummaries(f.ctx, f.today, f.start)
	require.NoError(t, err)
	require.Len(t, summaries, 2)
	for _, s := range summaries {
		require.InDelta(t, 10, s.Recent.Revenue, 1e-8)
		require.InDelta(t, 6, s.RecentAccountCost, 1e-8, "真实成本 = total_cost 20 × 账号倍率 0.3")
		require.EqualValues(t, 1, s.CustomerCount)
		require.NotEmpty(t, s.AffCode)
	}
}

func TestAgentCostRate_GroupOverrideAndReset(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	group := f.newGroup(service.Group{RateMultiplier: 0.5})
	exclusive := f.newGroup(service.Group{RateMultiplier: 1, IsExclusive: true})
	subscription := f.newGroup(service.Group{RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeSubscription})

	priceOf := func(id int64) *service.AgentGroupPrice {
		prices, err := f.repo.ListPublicGroupPrices(f.ctx, f.agentID)
		require.NoError(t, err)
		for i := range prices {
			if prices[i].GroupID == id {
				return &prices[i]
			}
		}
		return nil
	}
	require.InDelta(t, 0.8, priceOf(group).CostRate, 1e-9)
	f.exec(`UPDATE groups SET temporary_rate_enabled=true,temporary_rate_starts_at=NOW(),
temporary_rate_ends_at=NOW()+interval '1 hour',temporary_rate_multiplier=0.25 WHERE id=$1`, group)
	require.Equal(t, 0.25, priceOf(group).RateMultiplier)
	require.Nil(t, priceOf(exclusive), "专属分组不展示给代理")
	require.Nil(t, priceOf(subscription), "套餐分组不按量计费，单独列在套餐价格里")

	rate := 0.6
	require.NoError(t, f.repo.SetCostRate(f.ctx, f.agentID, &group, &rate))
	require.InDelta(t, 0.6, priceOf(group).CostRate, 1e-9)
	require.NoError(t, f.repo.SetCostRate(f.ctx, f.agentID, &group, nil))
	require.InDelta(t, 0.8, priceOf(group).CostRate, 1e-9, "清除后恢复默认折扣")
	missing := int64(1 << 60)
	require.ErrorIs(t, f.repo.SetCostRate(f.ctx, f.agentID, &missing, &rate), service.ErrAgentGroupInvalid)
	require.ErrorIs(t, f.repo.SetCostRate(f.ctx, f.newUser(), nil, &rate), service.ErrAgentNotFound)

	stats, err := f.repo.ListGroupStats(f.ctx, f.agentID, f.start)
	require.NoError(t, err)
	ids := map[int64]bool{}
	for _, s := range stats {
		ids[s.GroupID] = true
		if s.GroupID == group {
			require.Equal(t, 0.25, s.RateMultiplier)
		}
		require.Nil(t, s.CustomCostRate)
	}
	require.True(t, ids[group] && ids[exclusive])
	require.False(t, ids[subscription], "没有套餐在卖的订阅分组不用设折扣")
}

func TestAgentLedger_PayoutRespectsFreezeAndIsIdempotent(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	customer := f.newCustomer(f.agentID)
	f.pay(customer, 100, 100, 0, f.start.Add(time.Hour))
	f.use(customer, nil, 100, f.start.Add(2*time.Hour))
	f.settle()

	add := func(kind string, amount float64, ref string) error {
		return f.try(func() error {
			return f.repo.AddLedgerEntry(f.ctx, service.AgentLedgerInput{
				AgentID: f.agentID, Kind: kind, Amount: amount, RequestID: ref, EntryDate: f.today,
			})
		})
	}
	balance := func() service.AgentBalance {
		b, err := f.repo.Balance(f.ctx, f.agentID, f.today)
		require.NoError(t, err)
		return b
	}
	userBalance := func() float64 {
		return querySingleFloat(t, f.ctx, f.client, "SELECT balance::double precision FROM users WHERE id = $1", f.agentID)
	}

	require.Equal(t, service.AgentBalance{Credited: 20, Frozen: 20}, balance())
	require.ErrorIs(t, add(service.AgentLedgerPayoutOffline, -1, "early"), service.ErrAgentPayoutExceeds)

	f.exec("UPDATE agent_ledger SET entry_date = entry_date - 7 WHERE agent_id = $1", f.agentID)
	require.Equal(t, service.AgentBalance{Credited: 20, Available: 20}, balance())

	before := userBalance()
	require.NoError(t, add(service.AgentLedgerPayoutBalance, -12.5, "p1"))
	require.InDelta(t, before+12.5, userBalance(), 1e-9)
	require.ErrorIs(t, add(service.AgentLedgerPayoutBalance, -1, "p1"), service.ErrAgentLedgerDuplicate)
	require.ErrorIs(t, add(service.AgentLedgerPayoutBalance, -7.51, "p2"), service.ErrAgentPayoutExceeds)
	require.InDelta(t, before+12.5, userBalance(), 1e-9, "失败的结算不能动余额")

	require.NoError(t, add(service.AgentLedgerPayoutOffline, -7.5, "p3"))
	require.InDelta(t, before+12.5, userBalance(), 1e-9, "线下打款只登记")
	require.Equal(t, service.AgentBalance{Credited: 20, PaidOut: 20}, balance())

	require.NoError(t, add(service.AgentLedgerAdjust, -3, "a1"))
	require.Equal(t, service.AgentBalance{Credited: 20, Adjusted: -3, Available: -3, PaidOut: 20}, balance())
}

func TestAgentCreateAndLookup(t *testing.T) {
	f := newAgentFixture(t, 0.9)
	first, second := f.newUser(), f.newUser()
	domain := f.unique("agent") + ".example.com"
	create := func(input service.AgentCreateInput) error {
		return f.try(func() error { return f.repo.Create(f.ctx, input) })
	}
	update := func(userID int64, input service.AgentUpdateInput) error {
		return f.try(func() error { return f.repo.Update(f.ctx, userID, input) })
	}

	require.ErrorIs(t, create(service.AgentCreateInput{UserID: 1 << 60, CostRate: 0.8}), service.ErrUserNotFound)
	require.NoError(t, create(service.AgentCreateInput{UserID: first, Domain: domain, CostRate: 0.8, FreezeDays: 3}))
	require.ErrorIs(t, create(service.AgentCreateInput{UserID: first, CostRate: 0.8}), service.ErrAgentAlreadyExists)
	require.ErrorIs(t, create(service.AgentCreateInput{UserID: second, Domain: domain, CostRate: 0.8}), service.ErrAgentDomainTaken)
	require.NoError(t, create(service.AgentCreateInput{UserID: second, CostRate: 0.8}))
	require.ErrorIs(t, update(second, service.AgentUpdateInput{Domain: &domain}), service.ErrAgentDomainTaken)

	agent, err := f.repo.Get(f.ctx, first)
	require.NoError(t, err)
	require.Equal(t, domain, agent.Domain)
	require.Equal(t, 3, agent.FreezeDays)
	require.InDelta(t, 0.8, agent.DefaultCostRate, 1e-9)
	require.NotEmpty(t, agent.AffCode)

	found, err := f.repo.FindActiveByDomain(f.ctx, domain)
	require.NoError(t, err)
	require.Equal(t, first, found)

	customer := f.newCustomer(first)
	invited, err := f.repo.IsInvitedByAgent(f.ctx, customer)
	require.NoError(t, err)
	require.True(t, invited)

	require.NoError(t, update(first, agentStatusUpdate(service.AgentStatusDisabled)))
	_, err = f.repo.FindActiveByDomain(f.ctx, domain)
	require.ErrorIs(t, err, service.ErrAgentNotFound, "停用后域名不再归属客户")
	active, err := f.repo.IsActive(f.ctx, first)
	require.NoError(t, err)
	require.False(t, active)

	empty := ""
	require.NoError(t, update(first, service.AgentUpdateInput{Domain: &empty}))
	require.NoError(t, update(second, service.AgentUpdateInput{Domain: &domain}), "清空后域名可以给别的代理")
	_, err = f.repo.Get(f.ctx, customer)
	require.ErrorIs(t, err, service.ErrAgentNotFound)
}

// 代理加价的部分全归代理，进货成本仍按主站售价算；同一小时内改倍率也要逐条算对。
func TestAgentSettle_MarkupGoesToTheAgent(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	customer := f.newCustomer(f.agentID)
	group := f.newGroup(service.Group{RateMultiplier: 0.5})
	order := f.pay(customer, 100, 100, 0, f.start.Add(time.Hour))

	hour := f.start.Add(24 * time.Hour)
	f.use(customer, group, 10, hour.Add(5*time.Minute))
	f.useMarkedUp(customer, group, 10, 1.5, hour.Add(20*time.Minute))
	f.useMarkedUp(customer, group, 10, 2, hour.Add(40*time.Minute))

	const revenue, cost = 10 + 15 + 20, 30 * 0.8
	for range 3 {
		f.settle()
		f.requireTotals(f.agentID, revenue, cost)
		f.requireCredited(customer, revenue-cost, "加价全部计入代理差价")
	}

	stats, err := f.repo.ListGroupStats(f.ctx, f.agentID, f.start)
	require.NoError(t, err)
	index := slices.IndexFunc(stats, func(s service.AgentGroupStats) bool { return s.GroupID == group })
	require.NotEqual(t, -1, index)
	require.InDelta(t, revenue, stats[index].Revenue, 1e-8)
	require.InDelta(t, 30, stats[index].BaseRevenue, 1e-8, "主站售价合计不含加价")
	require.InDelta(t, 18, stats[index].AccountCost, 1e-8, "真实成本不受加价影响")

	f.refund(order, "PARTIALLY_REFUNDED", 100-revenue/3)
	f.settle()
	f.requireCredited(customer, (revenue-cost)/3.0, "实付只剩消费的三分之一")
}

func TestAgentMarkup_StoreAndLookup(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	customer, outsider := f.newCustomer(f.agentID), f.newUser()
	group := f.newGroup(service.Group{RateMultiplier: 0.5})
	exclusive := f.newGroup(service.Group{RateMultiplier: 1, IsExclusive: true})
	subscription := f.newGroup(service.Group{RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeSubscription})
	set := func(groupID *int64, markup *float64) error {
		return f.try(func() error { return f.repo.SetMarkup(f.ctx, f.agentID, groupID, markup) })
	}
	val := func(v float64) *float64 { return &v }
	markups := func(customerID int64) service.AgentMarkups {
		m, err := f.repo.CustomerMarkups(f.ctx, customerID)
		require.NoError(t, err)
		return m
	}
	priceOf := func(id int64) service.AgentGroupPrice {
		prices, err := f.repo.ListPublicGroupPrices(f.ctx, f.agentID)
		require.NoError(t, err)
		index := slices.IndexFunc(prices, func(p service.AgentGroupPrice) bool { return p.GroupID == id })
		require.NotEqual(t, -1, index)
		return prices[index]
	}

	require.Equal(t, service.AgentMarkups{Default: 1}, markups(customer), "默认与主站同价")
	require.NoError(t, set(nil, val(1.2)))
	require.NoError(t, set(&group, val(1.5)))
	require.NoError(t, set(&group, val(1.6)))
	require.Equal(t, service.AgentMarkups{Default: 1.2, Groups: map[int64]float64{group: 1.6}}, markups(customer))
	require.Zero(t, markups(outsider), "没有代理的用户不加价")
	require.Zero(t, markups(f.agentID), "代理自己不是自己的客户")
	require.InDelta(t, 1.6, priceOf(group).Markup, 1e-9)
	require.InDelta(t, 1.6, *priceOf(group).CustomMarkup, 1e-9)

	require.NoError(t, set(&group, nil))
	require.InDelta(t, 1.2, priceOf(group).Markup, 1e-9, "恢复默认倍率")
	require.Nil(t, priceOf(group).CustomMarkup)
	require.ErrorIs(t, set(&exclusive, val(1.5)), service.ErrAgentGroupInvalid)
	require.ErrorIs(t, set(&subscription, val(1.5)), service.ErrAgentGroupInvalid)
	require.Error(t, set(nil, val(0.99)), "数据库也要拦住低于主站价的倍率")
	require.ErrorIs(t, f.repo.SetMarkup(f.ctx, outsider, nil, val(1.2)), service.ErrAgentNotFound)

	require.NoError(t, f.repo.Update(f.ctx, f.agentID, agentStatusUpdate(service.AgentStatusDisabled)))
	require.Zero(t, markups(customer), "代理停用后客户恢复主站价")
	require.NoError(t, f.repo.Update(f.ctx, f.agentID, agentStatusUpdate(service.AgentStatusActive)))
	require.InDelta(t, 1.2, markups(customer).Default, 1e-9, "恢复后倍率还在")
}

func TestAgentDomain_PendingThenActive(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	other := f.newAgent(0.8)
	oldDomain, domain := f.unique("old")+".example.com", f.unique("new")+".example.com"
	require.NoError(t, f.repo.Update(f.ctx, f.agentID, service.AgentUpdateInput{Domain: &oldDomain}))
	inUse := func(domain string) bool {
		used, err := f.repo.DomainInUse(f.ctx, domain)
		require.NoError(t, err)
		return used
	}
	activate := func(userID int64, domain string) error {
		return f.try(func() error { return f.repo.ActivateDomain(f.ctx, userID, domain) })
	}

	require.NoError(t, f.repo.SetPendingDomain(f.ctx, f.agentID, domain, "token-1"))
	require.NoError(t, f.repo.SetPendingDomain(f.ctx, other, domain, "token-2"), "没验证的域名不能占住，否则可以抢注")
	require.False(t, inUse(domain))
	binding, err := f.repo.DomainBinding(f.ctx, f.agentID)
	require.NoError(t, err)
	require.Equal(t, service.AgentDomainBinding{Domain: oldDomain, PendingDomain: domain, Token: "token-1"}, binding)

	require.NoError(t, f.repo.SetPendingDomain(f.ctx, f.agentID, "", "token-3"))
	require.ErrorIs(t, activate(f.agentID, domain), service.ErrAgentDomainNotPending)
	require.NoError(t, f.repo.SetPendingDomain(f.ctx, f.agentID, domain, "token-4"))
	require.NoError(t, activate(f.agentID, domain))
	binding, err = f.repo.DomainBinding(f.ctx, f.agentID)
	require.NoError(t, err)
	require.Equal(t, service.AgentDomainBinding{Domain: domain, Token: "token-1"}, binding, "验证码不变")
	require.True(t, inUse(domain))
	require.False(t, inUse(oldDomain))
	require.ErrorIs(t, activate(other, domain), service.ErrAgentDomainTaken)

	markup := 1.3
	require.NoError(t, f.repo.SetMarkup(f.ctx, f.agentID, nil, &markup))
	markups, err := f.repo.DomainMarkups(f.ctx, domain)
	require.NoError(t, err)
	require.Equal(t, service.AgentMarkups{Default: 1.3}, markups)
	require.NoError(t, f.repo.Update(f.ctx, f.agentID, agentStatusUpdate(service.AgentStatusDisabled)))
	markups, err = f.repo.DomainMarkups(f.ctx, domain)
	require.NoError(t, err)
	require.Zero(t, markups)
	require.True(t, inUse(domain), "停用后仍可续证书，老客户的接口不能断")
	_, err = f.repo.DomainBinding(f.ctx, f.newUser())
	require.ErrorIs(t, err, service.ErrAgentNotFound)
}

func TestAgentBrand_SitesAndAnnouncementReads(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	other := f.newAgent(0.8)
	domain, otherDomain := f.unique("shop")+".example.com", f.unique("plain")+".example.com"
	require.NoError(t, f.repo.Update(f.ctx, f.agentID, service.AgentUpdateInput{Domain: &domain}))
	require.NoError(t, f.repo.Update(f.ctx, other, service.AgentUpdateInput{Domain: &otherDomain}))
	noDomain := f.newAgent(0.8)
	require.NoError(t, f.repo.SetBrand(f.ctx, noDomain, service.AgentBrand{SiteName: "没有域名"}))
	site := func(domain string) service.AgentSite {
		sites, err := f.repo.ListSites(f.ctx)
		require.NoError(t, err)
		require.Contains(t, sites, domain)
		require.NotContains(t, sites, "")
		return sites[domain]
	}

	brand, err := f.repo.Brand(f.ctx, f.agentID)
	require.NoError(t, err)
	require.Zero(t, brand)
	require.Equal(t, service.AgentSite{AgentID: f.agentID, Domain: domain}, site(domain))

	want := service.AgentBrand{
		SiteName: "代理站", SiteLogo: "data:image/png;base64,AA==", ContactInfo: "微信 abc", DocURL: "https://docs.example.com",
		AnnouncementTitle: "标题", AnnouncementContent: "内容",
	}
	require.NoError(t, f.repo.SetBrand(f.ctx, f.agentID, want))
	brand, err = f.repo.Brand(f.ctx, f.agentID)
	require.NoError(t, err)
	require.Equal(t, want, brand)
	require.Equal(t, service.AgentSite{
		AgentID: f.agentID, Domain: domain, SiteName: want.SiteName, SiteLogo: want.SiteLogo, ContactInfo: want.ContactInfo, DocURL: want.DocURL,
	}, site(domain))
	require.Equal(t, service.AgentSite{AgentID: other, Domain: otherDomain}, site(otherDomain))

	alice, bob := f.newUser(), f.newUser()
	announcement := func(userID int64) *service.UserAnnouncement {
		a, err := f.repo.SiteAnnouncement(f.ctx, f.agentID, userID)
		require.NoError(t, err)
		return a
	}
	first := announcement(alice)
	require.Equal(t, "标题", first.Announcement.Title)
	require.Equal(t, service.AnnouncementNotifyModePopup, first.Announcement.NotifyMode)
	require.False(t, first.Announcement.CreatedAt.IsZero())
	require.Nil(t, first.ReadAt)
	require.ErrorIs(t, f.repo.MarkSiteAnnouncementRead(f.ctx, other, alice, first.Announcement.ID), service.ErrAnnouncementNotFound)
	for range 2 {
		require.NoError(t, f.repo.MarkSiteAnnouncementRead(f.ctx, f.agentID, alice, first.Announcement.ID))
	}
	require.NotNil(t, announcement(alice).ReadAt)
	require.Nil(t, announcement(bob).ReadAt, "已读状态按用户分开")

	want.SiteName = "改名"
	require.NoError(t, f.repo.SetBrand(f.ctx, f.agentID, want))
	require.NotNil(t, announcement(alice).ReadAt, "只改站名不该让客户再看一次公告")

	want.AnnouncementContent = "新内容"
	require.NoError(t, f.repo.SetBrand(f.ctx, f.agentID, want))
	second := announcement(alice)
	require.Nil(t, second.ReadAt, "公告改了要重新提醒")
	require.NotEqual(t, first.Announcement.ID, second.Announcement.ID)
	require.ErrorIs(t, f.repo.MarkSiteAnnouncementRead(f.ctx, f.agentID, alice, first.Announcement.ID), service.ErrAnnouncementNotFound,
		"页面上还开着旧公告时点已读，不能把新公告也标成已读")

	require.NoError(t, f.repo.Update(f.ctx, f.agentID, agentStatusUpdate(service.AgentStatusDisabled)))
	require.Equal(t, service.AgentSite{AgentID: f.agentID, Domain: domain}, site(domain), "停用后恢复主站品牌")
	require.NoError(t, f.repo.SetBrand(f.ctx, f.agentID, service.AgentBrand{}))
	require.Nil(t, announcement(alice))
}

func TestAgentBrand_Review(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	submission := func() *service.AgentBrandSubmission {
		s, err := f.repo.BrandSubmission(f.ctx, f.agentID)
		require.NoError(t, err)
		return s
	}
	live := func() service.AgentBrand {
		b, err := f.repo.Brand(f.ctx, f.agentID)
		require.NoError(t, err)
		return b
	}
	review := func() *service.AgentBrandReview {
		reviews, err := f.repo.ListBrandReviews(f.ctx)
		require.NoError(t, err)
		for i := range reviews {
			if reviews[i].AgentID == f.agentID {
				return &reviews[i]
			}
		}
		return nil
	}
	v1 := service.AgentBrand{
		SiteName: "第一版", SiteLogo: "data:image/png;base64,AA==", ContactInfo: "微信 abc", DocURL: "https://docs.example.com",
		AnnouncementTitle: "标题", AnnouncementContent: "内容",
	}
	require.Nil(t, submission())
	require.Nil(t, review())

	require.NoError(t, f.repo.SubmitBrand(f.ctx, f.agentID, v1))
	first := submission()
	require.Equal(t, service.AgentBrandPending, first.Status)
	require.Equal(t, v1, first.Brand)
	require.Zero(t, live(), "没审核不能生效")

	v2 := v1
	v2.SiteName, v2.ContactInfo = "第二版", "微信 xyz"
	require.NoError(t, f.repo.SubmitBrand(f.ctx, f.agentID, v2))
	second := submission()
	require.NotEqual(t, first.ID, second.ID)
	require.ErrorIs(t, f.repo.ApproveBrand(f.ctx, first.ID), service.ErrAgentBrandReviewStale, "代理改过内容后，不能批准管理员没看过的版本")
	require.ErrorIs(t, f.repo.RejectBrand(f.ctx, first.ID, "x"), service.ErrAgentBrandReviewStale)
	require.Zero(t, live())

	require.Equal(t, v2, review().Brand)
	require.Zero(t, review().Live)
	require.NotEmpty(t, review().Email)
	require.NoError(t, f.repo.ApproveBrand(f.ctx, second.ID))
	require.Equal(t, v2, live())
	require.Nil(t, submission())
	require.Nil(t, review())
	require.ErrorIs(t, f.repo.ApproveBrand(f.ctx, second.ID), service.ErrAgentBrandReviewStale, "重复点批准")

	customer := f.newUser()
	announcement, err := f.repo.SiteAnnouncement(f.ctx, f.agentID, customer)
	require.NoError(t, err)
	require.NoError(t, f.repo.MarkSiteAnnouncementRead(f.ctx, f.agentID, customer, announcement.Announcement.ID))

	require.NoError(t, f.repo.SubmitBrand(f.ctx, f.agentID, v1))
	third := submission()
	require.Equal(t, v2, review().Live, "审核时能对照已生效的内容")
	require.NoError(t, f.repo.RejectBrand(f.ctx, third.ID, "站名冒充主站"))
	require.Nil(t, review(), "驳回后不再待审核")
	require.Equal(t, service.AgentBrandRejected, submission().Status)
	require.Equal(t, "站名冒充主站", submission().RejectReason)
	require.Equal(t, v1, submission().Brand, "代理要能看到被驳回的内容接着改")
	require.Equal(t, v2, live())
	require.ErrorIs(t, f.repo.ApproveBrand(f.ctx, third.ID), service.ErrAgentBrandReviewStale)

	require.NoError(t, f.repo.SubmitBrand(f.ctx, f.agentID, v1))
	require.Equal(t, service.AgentBrandPending, submission().Status, "重新提交后清掉驳回状态")
	require.Empty(t, submission().RejectReason)
	require.NoError(t, f.repo.ApproveBrand(f.ctx, submission().ID))
	announcement, err = f.repo.SiteAnnouncement(f.ctx, f.agentID, customer)
	require.NoError(t, err)
	require.NotNil(t, announcement.ReadAt, "公告没变，批准后不该让客户再看一次")

	require.NoError(t, f.repo.SubmitBrand(f.ctx, f.agentID, v2))
	require.NoError(t, f.repo.SetBrand(f.ctx, f.agentID, service.AgentBrand{}))
	require.Zero(t, live())
	require.Nil(t, submission(), "清空品牌时撤回待审核的提交")
}

func TestAgentCustomerSite(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	site := func(userID int64) *service.AgentSite {
		s, err := f.repo.CustomerSite(f.ctx, userID)
		require.NoError(t, err)
		return s
	}
	customer, early, admin := f.newCustomer(f.agentID), f.newCustomer(f.agentID), f.newCustomer(f.agentID)
	f.exec("UPDATE users SET created_at = $2 WHERE id = $1", early, f.start.Add(-time.Hour))
	f.exec("UPDATE users SET role = 'admin' WHERE id = $1", admin)
	brand := service.AgentBrand{SiteName: "代理站", ContactInfo: "微信 abc"}
	require.NoError(t, f.repo.SetBrand(f.ctx, f.agentID, brand))
	require.Nil(t, site(customer), "代理没绑域名，客户用的就是主站")

	domain := f.unique("shop") + ".example.com"
	require.NoError(t, f.repo.Update(f.ctx, f.agentID, service.AgentUpdateInput{Domain: &domain}))
	require.Equal(t, &service.AgentSite{AgentID: f.agentID, Domain: domain, SiteName: "代理站", ContactInfo: "微信 abc"}, site(customer))
	require.Nil(t, site(early), "开通代理之前注册的客户只认识主站")
	require.Nil(t, site(admin), "管理员的重置密码链接不能指向代理控制的域名")
	require.Nil(t, site(f.agentID), "代理不是自己的客户")
	require.Nil(t, site(f.newUser()))

	require.NoError(t, f.repo.Update(f.ctx, f.agentID, agentStatusUpdate(service.AgentStatusDisabled)))
	require.Nil(t, site(customer), "停用后恢复主站")
}

// 三条写入路径各有一份列清单，漏掉任何一处，账本都会把代理加价当成主站收入。
func TestUsageLog_AgentMarkupOnEveryWritePath(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	unique := fmt.Sprintf("agent-markup-%d", time.Now().UnixNano())
	customer := mustCreateUser(t, client, &service.User{Email: unique + "@example.com"})
	key := mustCreateApiKey(t, client, &service.APIKey{UserID: customer.ID, Key: "sk-" + unique})
	account := mustCreateAccount(t, client, &service.Account{Name: unique})
	// 批量写入走独立连接，没法放进会回滚的事务，所以要自己清理，免得影响其他测试
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM usage_logs WHERE account_id = $1", "DELETE FROM accounts WHERE id = $1",
		} {
			_, err := integrationDB.ExecContext(ctx, query, account.ID)
			require.NoError(t, err)
		}
	})
	repo := newUsageLogRepositoryWithSQL(client, integrationDB)

	for name, write := range map[string]func(*service.UsageLog) error{
		"single": func(log *service.UsageLog) error {
			_, err := repo.createSingle(ctx, integrationDB, log)
			return err
		},
		"batched":     func(log *service.UsageLog) error { _, err := repo.Create(ctx, log); return err },
		"best effort": func(log *service.UsageLog) error { return repo.CreateBestEffort(ctx, log) },
	} {
		t.Run(name, func(t *testing.T) {
			markup := 1.25
			ids := map[string]*float64{unique + name + "-with": &markup, unique + name + "-without": nil}
			for id, value := range ids {
				require.NoError(t, write(&service.UsageLog{
					UserID: customer.ID, APIKeyID: key.ID, AccountID: account.ID, RequestID: id, Model: "claude-3",
					TotalCost: 2, ActualCost: 1.25, AgentMarkup: value, CreatedAt: time.Now().UTC(),
				}))
			}
			for id, want := range ids {
				var got sql.NullFloat64
				require.Eventually(t, func() bool {
					return integrationDB.QueryRowContext(ctx,
						"SELECT agent_markup::double precision FROM usage_logs WHERE request_id = $1 AND api_key_id = $2", id, key.ID).Scan(&got) == nil
				}, 3*time.Second, 20*time.Millisecond)
				require.Equal(t, want != nil, got.Valid)
				if want != nil {
					require.InDelta(t, *want, got.Float64, 1e-9)
				}
			}
		})
	}
}

func TestBatchImageRepository_KeepsAgentMarkup(t *testing.T) {
	ctx := context.Background()
	repo := newBatchImageRepositoryWithSQL(testTx(t))
	markup := 1.25
	for suffix, want := range map[string]*float64{"with": &markup, "without": nil} {
		batchID := batchImageTestID(t, suffix)
		_, err := repo.CreateBatchImageJob(ctx, service.CreateBatchImageJobParams{
			BatchID: batchID, UserID: 1001, Provider: service.BatchImageProviderGeminiAPI,
			Model: "gemini-2.5-flash-image", ItemCount: 1, AgentMarkup: want,
		})
		require.NoError(t, err)
		job, err := repo.GetBatchImageJobByBatchID(ctx, batchID)
		require.NoError(t, err)
		require.Equal(t, want, job.AgentMarkup)
	}
}

func (f *agentFixture) ledgerRows(orderID int64) []float64 {
	f.t.Helper()
	entries, _, err := f.repo.ListLedger(f.ctx, f.agentID, 1, 100)
	require.NoError(f.t, err)
	var amounts []float64
	for _, e := range entries {
		if e.OrderID != nil && *e.OrderID == orderID {
			amounts = append(amounts, e.Amount)
		}
	}
	slices.Reverse(amounts) // 账单按时间倒序
	return amounts
}

func (f *agentFixture) requirePlanLedger(orderID int64, want []float64, msg string) {
	f.t.Helper()
	got := f.ledgerRows(orderID)
	require.Len(f.t, got, len(want), msg)
	require.InDeltaSlice(f.t, want, got, 1e-8, msg)
}

func TestAgentPlans_ConvertedDiscountedAndRefundedPerOrder(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	customer := f.newCustomer(f.agentID)
	custom := f.newGroup(service.Group{RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeSubscription})
	plain := f.newGroup(service.Group{RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeSubscription})
	hour := f.start.Add(24 * time.Hour)
	f.addRate(custom, 0.6, f.start)
	f.addRate(custom, 0.5, hour.Add(30*time.Minute))
	markup := 1.5
	require.NoError(t, f.repo.SetMarkup(f.ctx, f.agentID, nil, &markup))

	// 每 1 元实付折合 0.5 额度；标价 $10、实付 ¥71.75（含 2.5% 手续费），净收 ¥70，折合 35
	f.creditRate = 0.5
	before := f.buyPlan(customer, custom, 10, 71.75, 2.5, hour)
	after := f.buyPlan(customer, custom, 10, 71.75, 2.5, hour.Add(time.Hour))
	fallback := f.buyPlan(customer, plain, 100, 100, 0, hour)

	for range 5 {
		f.settle()
		f.requirePlanLedger(before, []float64{35 * 0.4}, "用分组折扣 60%")
		f.requirePlanLedger(after, []float64{35 * 0.5}, "改折扣后的新订单用 50%")
		f.requirePlanLedger(fallback, []float64{50 * 0.2}, "没单独设折扣时用默认 80%")
	}
	const profit = 35*0.4 + 35*0.5 + 50*0.2
	f.requireTotals(f.agentID, 120, 120-profit)

	// 入账后改充值倍率和折扣，老订单不变
	f.creditRate = 9
	f.addRate(custom, 0.99, f.start)
	f.settle()
	f.requireTotals(f.agentID, 120, 120-profit)

	for _, status := range []string{"REFUND_REQUESTED", "REFUNDING", "REFUND_PENDING", "REFUND_FAILED"} {
		f.refund(fallback, status, 100)
		f.settle()
		f.requirePlanLedger(fallback, []float64{10}, "退款未成功时不冲回: "+status)
	}
	f.refund(before, "PARTIALLY_REFUNDED", 2.5)
	f.refund(fallback, "REFUNDED", 100)
	for range 3 {
		f.settle()
		f.requirePlanLedger(before, []float64{14, -3.5}, "退四分之一，差价冲回四分之一")
		f.requirePlanLedger(fallback, []float64{10, -10}, "全额退款冲回全部差价")
	}
	f.requireTotals(f.agentID, 120-35*0.25-50, 120-35*0.25-50-(profit-13.5))
	f.requireCredited(customer, profit-13.5, "累计入账等于退款后的差价")

	totals, err := f.repo.Totals(f.ctx, f.agentID, time.Time{})
	require.NoError(t, err)
	require.InDelta(t, profit-13.5, totals.PlanProfit, 1e-8)
	rates, err := f.repo.CashRates(f.ctx, f.agentID)
	require.NoError(t, err)
	require.Len(t, rates, 1)
	require.InDelta(t, 2, rates[0].PerCredit, 1e-8, "只卖套餐的代理也能折算现金：¥240 ÷ 120 额度")
}

func TestAgentPlans_OnlyCountsOrdersOwedToTheAgent(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	group := f.newGroup(service.Group{RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeSubscription})
	customer := f.newCustomer(f.agentID)
	at := f.start.Add(48 * time.Hour)

	beforeOpening := f.buyPlan(customer, group, 100, 100, 0, f.start.Add(-time.Minute))
	rebated := f.buyPlan(customer, group, 100, 100, 0, at)
	f.exec("INSERT INTO payment_audit_logs (order_id, action) VALUES ($1::bigint::text, 'AFFILIATE_REBATE_APPLIED')", rebated)
	unpaid := f.buyPlan(customer, group, 100, 100, 0, at)
	f.refund(unpaid, "PENDING", 0)
	refundedFirst := f.buyPlan(customer, group, 100, 100, 0, at)
	f.refund(refundedFirst, "REFUNDED", 100)
	outsider := f.newUser()
	f.buyPlan(outsider, group, 100, 100, 0, at)

	require.NoError(t, f.repo.Update(f.ctx, f.agentID, agentStatusUpdate(service.AgentStatusDisabled)))
	f.exec("UPDATE agent_active_periods SET ended_at = $2 WHERE agent_id = $1", f.agentID, at.Add(time.Hour))
	require.NoError(t, f.repo.Update(f.ctx, f.agentID, agentStatusUpdate(service.AgentStatusActive)))
	f.exec("UPDATE agent_active_periods SET started_at = $2 WHERE agent_id = $1 AND ended_at IS NULL", f.agentID, at.Add(3*time.Hour))
	whileDisabled := f.buyPlan(customer, group, 100, 100, 0, at.Add(2*time.Hour))
	resumed := f.buyPlan(customer, group, 100, 100, 0, at.Add(4*time.Hour))

	f.settle()
	for id, msg := range map[int64]string{
		beforeOpening: "开通代理前买的", rebated: "已经发过邀请返利的", unpaid: "没付款的",
		refundedFirst: "入账前就全额退款的", whileDisabled: "停用期间买的",
	} {
		require.Empty(t, f.ledgerRows(id), msg)
	}
	f.requirePlanLedger(resumed, []float64{20}, "恢复后买的")
	f.requireTotals(f.agentID, 100, 80)
}

// 冻结期就是给退款留的：期内退款要和冻结中的差价抵消，不能先把可结算金额扣成负数。
func TestAgentPlans_RefundFollowsTheFreezeOfItsSale(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	group := f.newGroup(service.Group{RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeSubscription})
	customer := f.newCustomer(f.agentID)
	balance := func() service.AgentBalance {
		b, err := f.repo.Balance(f.ctx, f.agentID, f.today)
		require.NoError(t, err)
		return b
	}
	early := f.buyPlan(customer, group, 100, 100, 0, f.start)
	late := f.buyPlan(customer, group, 50, 50, 0, f.start)
	f.settle()
	require.Equal(t, service.AgentBalance{Credited: 30, Frozen: 30}, balance())

	f.today = f.today.AddDate(0, 0, 3)
	f.refund(early, "REFUNDED", 100)
	f.settle()
	require.Equal(t, service.AgentBalance{Credited: 10, Frozen: 10}, balance(), "冻结期内退款")

	f.today = f.today.AddDate(0, 0, 4)
	f.settle()
	require.Equal(t, service.AgentBalance{Credited: 10, Available: 10}, balance(), "满 7 天解冻")

	f.refund(late, "PARTIALLY_REFUNDED", 25)
	f.settle()
	require.Equal(t, service.AgentBalance{Credited: 5, Available: 5}, balance(), "解冻后退款立即扣可结算")
}

func TestAgentPlans_DoNotTouchBalanceBilling(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	standard := f.newGroup(service.Group{RateMultiplier: 1})
	planGroup := f.newGroup(service.Group{RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeSubscription})
	f.exec("INSERT INTO subscription_plans (group_id, name, price, currency, validity_days, validity_unit, for_sale) VALUES ($1, 'Pro', 30, 'CNY', 1, 'month', TRUE), ($1, 'Off', 30, 'CNY', 1, 'month', FALSE)", planGroup)
	customer := f.newCustomer(f.agentID)
	hour := f.start.Add(24 * time.Hour)

	f.pay(customer, 10, 10, 0, hour)
	f.use(customer, standard, 20, hour)
	f.useBilled(customer, planGroup, 50, hour.Add(-time.Minute), service.BillingTypeSubscription) // 买套餐之前，用的是别处来的订阅
	f.settle()
	f.requireCredited(customer, 2, "充 10 用 20，一半入账")

	order := f.buyPlan(customer, planGroup, 30, 30, 0, hour)
	f.useBilled(customer, planGroup, 5, hour.Add(time.Minute), service.BillingTypeSubscription)
	// 同一客户、分组、小时里两种计费都有时也不能互相覆盖
	f.use(customer, planGroup, 1, hour.Add(2*time.Minute))
	for range 3 {
		f.settle()
		f.requireCredited(customer, 10*(4+0.2)/21+6, "套餐实付不能抬高按量计费的入账上限")
	}
	f.requirePlanLedger(order, []float64{6}, "套餐差价")
	f.requireTotals(f.agentID, 51, 40.8)

	customers, _, err := f.repo.ListCustomers(f.ctx, f.agentID, 1, 20)
	require.NoError(t, err)
	require.InDelta(t, 51, customers[0].Revenue, 1e-8)
	require.InDelta(t, 6, customers[0].PlanProfit, 1e-8)
	require.EqualValues(t, 2, customers[0].Requests, "只数按量计费的请求")

	stats, err := f.repo.ListGroupStats(f.ctx, f.agentID, f.start)
	require.NoError(t, err)
	index := slices.IndexFunc(stats, func(s service.AgentGroupStats) bool { return s.GroupID == planGroup })
	require.NotEqual(t, -1, index)
	require.True(t, stats[index].Subscription)
	require.InDelta(t, 31, stats[index].Revenue, 1e-8)
	require.InDelta(t, (5+1)*2*0.3, stats[index].AccountCost, 1e-8, "真实成本含套餐用量，不含买套餐之前的")

	summaries, err := f.repo.ListAdminSummaries(f.ctx, f.today, f.start)
	require.NoError(t, err)
	require.InDelta(t, 40.8, summaries[0].Recent.Cost, 1e-8)
	require.InDelta(t, (20+5+1)*2*0.3, summaries[0].RecentAccountCost, 1e-8)

	rate := 0.5
	require.NoError(t, f.repo.SetCostRate(f.ctx, f.agentID, &planGroup, &rate), "套餐分组可以单独设进货折扣")
	plans, err := f.repo.ListPlanPrices(f.ctx, f.agentID)
	require.NoError(t, err)
	index = slices.IndexFunc(plans, func(p service.AgentPlanPrice) bool { return p.Name == "Pro" })
	require.NotEqual(t, -1, index)
	require.InDelta(t, 0.5, plans[index].CostRate, 1e-9)
	require.Equal(t, "CNY", plans[index].Currency)
	require.Equal(t, "subscription", plans[index].PlanType)
	require.False(t, slices.ContainsFunc(plans, func(p service.AgentPlanPrice) bool { return p.Name == "Off" }), "下架的套餐不展示")
}

func TestAgentSettle_BonusAndRefundCap(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	full, half := f.newCustomer(f.agentID), f.newCustomer(f.agentID)
	for _, customer := range []int64{full, half} {
		order := f.pay(customer, 120, 100, 0, f.start)
		f.exec("UPDATE payment_orders SET bonus_amount = 20 WHERE id = $1", order)
		if customer == half {
			f.refund(order, "PARTIALLY_REFUNDED", 60)
			f.use(customer, nil, 60, f.start)
		} else {
			f.refund(order, "REFUND_FAILED", 120)
			f.use(customer, nil, 120, f.start)
		}
	}
	zero := f.pay(full, 0, 0, 0, f.start)
	f.refund(zero, "REFUNDED", 0)
	for range 10 {
		f.settle()
		f.requireTotals(f.agentID, 180, 144)
		f.requireCredited(full, 20, "毛利 24 × 本金 100 / 消费 120")
		f.requireCredited(half, 10, "毛利 12 × 退款后本金 50 / 消费 60")
	}
	rates, err := f.repo.CashRates(f.ctx, f.agentID)
	require.NoError(t, err)
	require.Len(t, rates, 1)
	require.InDelta(t, 1, rates[0].PerCredit, 1e-8, "折算现金时分母不含赠送")
}

func TestAgentSettle_SharedCreditUsesCustomerShare(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	customer := f.newCustomer(f.agentID)
	group := f.newGroup(service.Group{RateMultiplier: 1})
	f.pay(customer, 100, 100, 0, f.start)
	partial := f.insertUsage(customer, group, 10, 1.2, f.start, service.BillingTypeBalance)
	f.cover(partial, 3)
	// 两个表的精度不同，全额替付可能留下不足 0.000000005 的尾差。
	full := f.insertUsage(customer, group, 3.0000000001, nil, f.start, service.BillingTypeBalance)
	f.cover(full, 3)
	for range 10 {
		f.settle()
		f.requireTotals(f.agentID, 9, 6)
		f.requireCredited(customer, 3, "客户自付 9，进货 7.5 × 0.8")
	}
	stats, err := f.repo.ListGroupStats(f.ctx, f.agentID, f.start)
	require.NoError(t, err)
	i := slices.IndexFunc(stats, func(s service.AgentGroupStats) bool { return s.GroupID == group })
	require.NotEqual(t, -1, i)
	require.InDelta(t, 7.5, stats[i].BaseRevenue, 1e-8)
	require.InDelta(t, 4.5, stats[i].AccountCost, 1e-8, "只记部分替付的真实成本 6 × 75%")
	totals, err := f.repo.Totals(f.ctx, f.agentID, time.Time{})
	require.NoError(t, err)
	require.EqualValues(t, 1, totals.Requests, "全额替付不计请求数")
}

func TestAgentSettle_MonthCardBalanceSplit(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	customer := f.newCustomer(f.agentID)
	group := f.newGroup(service.Group{RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeSubscription})
	f.pay(customer, 100, 100, 0, f.start)
	f.order("month_card", &group, customer, 30, 30, 0, f.start)
	id := f.insertUsage(customer, group, 10, nil, f.start.Add(time.Hour), service.BillingTypeSubscription)
	f.exec("UPDATE usage_logs SET account_stats_cost = 5, account_rate_multiplier = 1 WHERE request_id = $1", id)
	f.cover(id, 1)
	f.exec(`
INSERT INTO month_card_allocations (request_id, api_key_id, user_id, group_id, kind, amount_usd, started_at)
VALUES ($1, $2, $3, $4, 'card', 5, $5), ($1, $2, $3, $4, 'balance', 4, $5)`, id, f.apiKeys[customer], customer, group, f.start)
	for range 10 {
		f.settle()
		f.requireTotals(f.agentID, 34, 27.2)
		f.requireCredited(customer, 6.8, "月卡销售毛利 6 加余额补扣毛利 0.8")
	}
	var requests int64
	var revenue, base, cost, account, planAccount float64
	err := scanSingleRow(f.ctx, f.client, `
SELECT requests, revenue, base_revenue, cost, account_cost, plan_account_cost
FROM agent_usage_hourly WHERE customer_id = $1`, []any{customer}, &requests, &revenue, &base, &cost, &account, &planAccount)
	require.NoError(t, err)
	require.EqualValues(t, 1, requests)
	require.InDelta(t, 4, revenue, 1e-8, "补扣金额已扣过共享额度")
	require.InDelta(t, 4, base, 1e-8)
	require.InDelta(t, 3.2, cost, 1e-8)
	require.InDelta(t, 2, account, 1e-8)
	require.InDelta(t, 3, planAccount, 1e-8)
}

func TestAgentPlans_MonthCardRefundAndFailedIssuance(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	customer := f.newCustomer(f.agentID)
	group := f.newGroup(service.Group{RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeSubscription})
	sold := f.order("month_card", &group, customer, 50, 50, 0, f.start)
	failed := f.order("month_card", &group, customer, 50, 50, 0, f.start)
	f.refund(failed, "COMPLETED", 50)
	f.settle()
	f.requirePlanLedger(sold, []float64{10}, "月卡分账")
	require.Empty(t, f.ledgerRows(failed), "未发卡、等待全额退款的订单不分账")
	for _, status := range []string{"REFUNDING", "REFUND_PENDING", "REFUND_FAILED"} {
		f.refund(sold, status, 50)
		f.refund(failed, status, 50)
		f.settle()
		f.requirePlanLedger(sold, []float64{10}, "退款尚未成功不能冲回")
		require.Empty(t, f.ledgerRows(failed), "未发卡的订单退款重试时仍然不能入账")
	}
	f.refund(sold, "REFUNDED", 50)
	f.refund(failed, "REFUNDED", 50)
	for range 10 {
		f.settle()
		f.requirePlanLedger(sold, []float64{10, -10}, "全额退款冲回")
		f.requireCredited(customer, 0, "退款后不计差价")
		f.requireTotals(f.agentID, 0, 0)
	}
}

func TestAgentPlans_MonthCardSaleWindow(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	group := f.newGroup(service.Group{RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeSubscription})
	f.exec(`
INSERT INTO month_card_products (group_id, name, price_cny, base_quota_usd, max_members, for_sale, sale_starts_at, sale_ends_at)
VALUES ($1, 'active', 36, 50, 2, TRUE, NOW(), NULL),
       ($1, 'later', 36, 50, 2, TRUE, NOW() + INTERVAL '1 day', NULL),
       ($1, 'ended', 36, 50, 2, TRUE, NULL, NOW()),
       ($1, 'off', 36, 50, 2, FALSE, NULL, NULL)`, group)
	plans, err := f.repo.ListPlanPrices(f.ctx, f.agentID)
	require.NoError(t, err)
	require.Len(t, plans, 1)
	require.Equal(t, "active", plans[0].Name)
	require.Equal(t, "month_card", plans[0].PlanType)
	require.Equal(t, "CNY", plans[0].Currency)
	require.Equal(t, 30, plans[0].ValidityDays)
	require.Equal(t, "day", plans[0].ValidityUnit)
	require.InDelta(t, 36, plans[0].Price, 1e-8)
	require.InDelta(t, 0.8, plans[0].CostRate, 1e-8)
	stats, err := f.repo.ListGroupStats(f.ctx, f.agentID, f.start)
	require.NoError(t, err)
	require.True(t, slices.ContainsFunc(stats, func(s service.AgentGroupStats) bool { return s.GroupID == group && s.Subscription }))
}

func TestAgentSettle_EnterpriseAndLegacyCustomers(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	enterprise, early := f.newCustomer(f.agentID), f.newCustomer(f.agentID)
	group := f.newGroup(service.Group{RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeSubscription})
	f.exec("UPDATE users SET account_type = 'enterprise' WHERE id = $1", enterprise)
	f.exec("UPDATE users SET created_at = $2 WHERE id = $1", early, f.start.Add(-time.Hour))
	markup := 1.3
	require.NoError(t, f.repo.SetMarkup(f.ctx, f.agentID, nil, &markup))
	m, err := f.repo.CustomerMarkups(f.ctx, enterprise)
	require.NoError(t, err)
	require.Zero(t, m, "企业不加价")
	m, err = f.repo.CustomerMarkups(f.ctx, early)
	require.NoError(t, err)
	require.Equal(t, markup, m.Default, "开通代理前邀请的客户仍按代理倍率计费")

	// 同时覆盖企业转回个人后查询历史订单，快照缺少 account_type 时仍按个人处理。
	for _, customer := range []int64{enterprise, early} {
		f.pay(customer, 100, 200, 0, f.start)
		f.buyPlan(customer, group, 100, 100, 0, f.start)
		f.order("month_card", &group, customer, 100, 100, 0, f.start)
		f.exec(`UPDATE payment_orders SET provider_snapshot = '{"account_type":"enterprise"}' WHERE user_id = $1`, customer)
		f.use(customer, nil, 10, f.start)
	}
	f.pay(early, 5, 5, 0, f.start)
	f.buyPlan(early, group, 10, 10, 0, f.start)
	f.settle()
	f.requireTotals(f.agentID, 20, 16)
	f.requireCredited(enterprise, 0, "企业用量和订单不分账")
	f.requireCredited(early, 3, "旧套餐入账 2，旧充值本金 5 对应 1")
	customers, total, err := f.repo.ListCustomers(f.ctx, f.agentID, 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, customers, 1)
	require.Equal(t, early, customers[0].UserID)
	agent, err := f.repo.Get(f.ctx, f.agentID)
	require.NoError(t, err)
	require.EqualValues(t, 1, agent.CustomerCount)
	summaries, err := f.repo.ListAdminSummaries(f.ctx, f.today, f.start)
	require.NoError(t, err)
	require.Len(t, summaries, 1)
	require.EqualValues(t, 1, summaries[0].CustomerCount)
	rates, err := f.repo.CashRates(f.ctx, f.agentID)
	require.NoError(t, err)
	require.Len(t, rates, 1)
	require.InDelta(t, 1, rates[0].PerCredit, 1e-8)
}

func TestAgentSettle_PendingBillingRecoveredBeyondLookback(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	customer := f.newCustomer(f.agentID)
	group := f.newGroup(service.Group{RateMultiplier: 1})
	subscription := f.newGroup(service.Group{RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeSubscription})
	f.pay(customer, 100, 100, 0, f.start)
	f.order("month_card", &subscription, customer, 30, 30, 0, f.start)
	// 失败的固定价请求和月卡会先记日志，成功重放才落分摊记录并在同一事务删除 pending。
	covered := f.insertUsage(customer, group, 5, nil, f.start, service.BillingTypeBalance)
	card := f.insertUsage(customer, subscription, 10, nil, f.start, service.BillingTypeSubscription)
	for _, id := range []string{covered, card} {
		f.exec(`INSERT INTO month_card_billing_pending (request_id, api_key_id, user_id, request_fingerprint, command)
VALUES ($1, $2, $3, 'test', '{}')`, id, f.apiKeys[customer], customer)
	}
	f.use(customer, group, 1, f.start.Add(5*time.Hour))
	for range 2 {
		f.settle()
		f.requireTotals(f.agentID, 31, 24.8)
		f.requireCredited(customer, 6.2, "待扣费的日志不产生毛利")
	}

	f.cover(covered, 5)
	f.exec(`INSERT INTO month_card_allocations (request_id, api_key_id, user_id, group_id, kind, amount_usd, started_at)
VALUES ($1, $2, $3, $4, 'balance', 4, $5)`, card, f.apiKeys[customer], customer, subscription, f.start)
	f.exec("DELETE FROM month_card_billing_pending WHERE user_id = $1", customer)
	for range 2 {
		f.settle()
		f.requireTotals(f.agentID, 35, 28)
		f.requireCredited(customer, 7, "超出窗口后全额替付仍不计差价，月卡补扣只入账一次")
	}
	require.Zero(t, querySingleInt(t, f.ctx, f.client,
		"SELECT COUNT(*) FROM agent_usage_hourly WHERE customer_id = $1 AND billing_pending", customer))
	require.InDelta(t, 3.6, querySingleFloat(t, f.ctx, f.client,
		"SELECT SUM(plan_account_cost) FROM agent_usage_hourly WHERE customer_id = $1", customer), 1e-8, "补算时套餐真实成本同样按比例更新")
}

func TestAgentSettle_AccountTypeAtUsageTime(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	customer := f.newCustomer(f.agentID)
	f.pay(customer, 100, 100, 0, f.start)
	convert := func(kind string, at time.Time) {
		t.Helper()
		f.exec(`INSERT INTO enterprise_conversions(operation_id,user_id,actor_id,account_type,balance_before,balance_after,created_at)
VALUES ($1,$2,$3,$4,100,100,$5)`, f.unique("change"), customer, f.agentID, kind, at)
		f.exec("UPDATE users SET account_type = $1 WHERE id = $2", kind, customer)
	}
	f.use(customer, nil, 10, f.start)
	convert("enterprise", f.start.Add(time.Minute))
	f.use(customer, nil, 20, f.start.Add(2*time.Minute))
	f.settle()
	f.requireCredited(customer, 2, "转换前的个人消费应正常入账")
	convert("personal", f.start.Add(3*time.Minute))
	f.use(customer, nil, 5, f.start.Add(4*time.Minute))
	for range 2 {
		f.settle()
		f.requireTotals(f.agentID, 15, 12)
		f.requireCredited(customer, 3, "转回个人后不能补计企业期间的消费")
	}
}

func TestAgentCreate_RejectsEnterpriseInviter(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	id := f.newUser()
	f.exec("UPDATE users SET account_type = 'enterprise' WHERE id = $1", id)
	require.ErrorIs(t, f.repo.Create(f.ctx, service.AgentCreateInput{UserID: id, CostRate: 0.8}), service.ErrEnterpriseFeature)
	require.NoError(t, f.repo.Update(f.ctx, f.agentID, agentStatusUpdate(service.AgentStatusDisabled)))
	f.exec("UPDATE users SET account_type = 'enterprise' WHERE id = $1", f.agentID)
	require.ErrorIs(t, f.repo.Update(f.ctx, f.agentID, agentStatusUpdate(service.AgentStatusActive)), service.ErrEnterpriseFeature)
}

func TestAgentSettle_RoundsEachBalanceCharge(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	c := f.newCustomer(f.agentID)
	f.pay(c, 1, 1, 0, f.start)
	for range 10 {
		f.use(c, nil, 0.000078125, f.start)
	}
	f.use(c, nil, 0.0000000001, f.start)
	f.settle()
	totals, err := f.repo.Totals(f.ctx, f.agentID, time.Time{})
	require.NoError(t, err)
	require.EqualValues(t, 10, totals.Requests)
	require.Equal(t, 0.00078130, totals.Revenue)
	f.requireCredited(c, 0.00015626, "每笔按钱包精度舍入")
}

func TestAgentSettle_UnfulfilledOrdersAndUncommittedCacheCharge(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	c := f.newCustomer(f.agentID)
	group := f.newGroup(service.Group{RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeSubscription})
	f.pay(c, 10, 10, 0, f.start)
	f.buyPlan(c, group, 20, 20, 0, f.start)
	f.exec(`UPDATE payment_orders SET provider_snapshot='{"account_type":"personal","enterprise_unfulfilled_refund":true}',
status='REFUND_REQUESTED' WHERE user_id=$1`, c)
	f.use(c, nil, 10, f.start)
	f.settle()
	f.requireCredited(c, 0, "账号转换后收到的延迟支付没有发货，不能入账")
	f.requireTotals(f.agentID, 10, 8)

	f.pay(c, 20, 20, 0, f.start)
	id := f.insertUsage(c, nil, 5, nil, f.start, service.BillingTypeBalance)
	cacheID := service.GeminiCachedContentUsageRequestIDPrefix + id
	f.exec("UPDATE usage_logs SET request_id=$2 WHERE request_id=$1", id, cacheID)
	f.settle()
	f.requireCredited(c, 2, "固定费用扣费失败且未写入重试表，不是销售额")
	f.exec(`INSERT INTO usage_billing_dedup(request_id,api_key_id,request_fingerprint) VALUES ($1,$2,'committed')`, cacheID, f.apiKeys[c])
	f.settle()
	f.requireCredited(c, 3, "固定费用扣费成功后入账")
}

func TestAgentPlans_FirstSettlementDuringRefund(t *testing.T) {
	f := newAgentFixture(t, 0.8)
	c := f.newCustomer(f.agentID)
	group := f.newGroup(service.Group{RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeSubscription})
	for _, status := range []string{"REFUNDING", "REFUND_PENDING", "REFUND_FAILED"} {
		order := f.order("month_card", &group, c, 50, 50, 0, f.start)
		f.exec(`WITH product AS (
    INSERT INTO month_card_products (group_id,name,price_cny,base_quota_usd,max_members)
    VALUES ($1,'card',50,100,2) RETURNING id
)
INSERT INTO month_card_cards (code,user_id,group_id,order_id,product_id,product_name,group_name,platform,total_quota_usd,starts_at,expires_at)
SELECT $2,$3,$1,$4,id,'card','group','openai',100,NOW(),NOW()+INTERVAL '720 hours' FROM product`, group, f.unique("card"), c, order)
		f.refund(order, status, 50)
		f.settle()
		f.requirePlanLedger(order, []float64{10}, "已发卡，退款尚未成功")
		f.refund(order, "REFUNDED", 50)
		f.settle()
		f.requirePlanLedger(order, []float64{10, -10}, "退款成功后冲回")
	}
}
