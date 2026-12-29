//go:build unit

package service

import (
	"cmp"
	"context"
	"errors"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/stretchr/testify/require"
)

// agentRepoStub 只实现测试用到的方法，其余方法被调用时会因嵌入的 nil 接口 panic。
type agentRepoStub struct {
	AgentRepository
	agentID int64
	active  bool
	domain  string
	invited map[int64]bool

	created   []AgentCreateInput
	updated   []AgentUpdateInput
	rates     []*float64
	ledger    []AgentLedgerInput
	settled   chan float64
	settleErr error
}

func (r *agentRepoStub) Exists(_ context.Context, userID int64) (bool, error) {
	return userID == r.agentID, nil
}

func (r *agentRepoStub) IsActive(_ context.Context, userID int64) (bool, error) {
	return userID == r.agentID && r.active, nil
}

func (r *agentRepoStub) FindActiveByDomain(_ context.Context, domain string) (int64, error) {
	if r.active && domain == r.domain {
		return r.agentID, nil
	}
	return 0, ErrAgentNotFound
}

func (r *agentRepoStub) IsInvitedByAgent(_ context.Context, customerID int64) (bool, error) {
	return r.invited[customerID], nil
}

func (r *agentRepoStub) Create(_ context.Context, input AgentCreateInput) error {
	r.created = append(r.created, input)
	return nil
}

func (r *agentRepoStub) Update(_ context.Context, _ int64, input AgentUpdateInput) error {
	r.updated = append(r.updated, input)
	return nil
}

func (r *agentRepoStub) SetCostRate(_ context.Context, _ int64, _ *int64, rate *float64) error {
	r.rates = append(r.rates, rate)
	return nil
}

func (r *agentRepoStub) AddLedgerEntry(_ context.Context, input AgentLedgerInput) error {
	r.ledger = append(r.ledger, input)
	return nil
}

func (r *agentRepoStub) ListCustomers(context.Context, int64, int, int) ([]AgentCustomer, int64, error) {
	return []AgentCustomer{{UserID: 2, Email: "customer@example.com"}}, 1, nil
}

func (r *agentRepoStub) Settle(ctx context.Context, _ time.Time, creditRate float64) (AgentSettleResult, error) {
	select {
	case r.settled <- creditRate:
	case <-ctx.Done():
	}
	return AgentSettleResult{Ran: true}, r.settleErr
}

// agentAffiliateRepoStub 记录绑定关系，模拟"已有邀请人时不覆盖"。
type agentAffiliateRepoStub struct {
	AffiliateRepository
	codes    map[string]int64
	inviters map[int64]int64
}

func (r *agentAffiliateRepoStub) EnsureUserAffiliate(_ context.Context, userID int64) (*AffiliateSummary, error) {
	summary := &AffiliateSummary{UserID: userID}
	if inviter, ok := r.inviters[userID]; ok {
		summary.InviterID = &inviter
	}
	return summary, nil
}

func (r *agentAffiliateRepoStub) GetAffiliateByCode(_ context.Context, code string) (*AffiliateSummary, error) {
	if id, ok := r.codes[code]; ok {
		return &AffiliateSummary{UserID: id, AffCode: code}, nil
	}
	return nil, ErrAffiliateProfileNotFound
}

func (r *agentAffiliateRepoStub) BindInviter(_ context.Context, userID, inviterID int64) (bool, error) {
	if _, ok := r.inviters[userID]; ok {
		return false, nil
	}
	r.inviters[userID] = inviterID
	return true, nil
}

func TestBindInviterOnSignup(t *testing.T) {
	const agentID, friendID, newUser = int64(10), int64(20), int64(30)
	tests := []struct {
		name             string
		affiliateEnabled bool
		agentDisabled    bool
		code             string
		host             string
		domain           string // 默认 agent.example.com
		wantInviter      int64
		wantErr          error
	}{
		{name: "代理域名且没带邀请码", host: "Agent.Example.com:443", wantInviter: agentID},
		{name: "返利关闭时代理邀请码仍生效", code: "agentcode", host: "main.example.com", wantInviter: agentID},
		{name: "返利关闭时普通邀请码不生效", code: "FRIEND", host: "main.example.com"},
		{name: "返利开启时邀请码优先于域名", affiliateEnabled: true, code: "FRIEND", host: "agent.example.com", wantInviter: friendID},
		{name: "邀请码无效时按域名归属", affiliateEnabled: true, code: "NOPE1", host: "agent.example.com", wantInviter: agentID, wantErr: ErrAffiliateCodeInvalid},
		{name: "主站域名不归属代理", host: "main.example.com"},
		{name: "停用的代理不再收新客户", agentDisabled: true, code: "AGENTCODE", host: "agent.example.com"},
		{name: "只靠端口区分的代理入口", host: "main.example.com:8443", domain: "main.example.com:8443", wantInviter: agentID},
		{name: "同域名的主站入口不归属端口代理", host: "main.example.com", domain: "main.example.com:8443"},
		{name: "没有域名信息", affiliateEnabled: true, code: "AGENTCODE", wantInviter: agentID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			enabled := "false"
			if tt.affiliateEnabled {
				enabled = "true"
			}
			domain := cmp.Or(tt.domain, "agent.example.com")
			repo := &agentAffiliateRepoStub{
				codes:    map[string]int64{"AGENTCODE": agentID, "FRIEND": friendID},
				inviters: map[int64]int64{},
			}
			settings := NewSettingService(&paymentFulfillmentSettingRepoStub{values: map[string]string{SettingKeyAffiliateEnabled: enabled}}, nil)
			svc := ProvideAffiliateService(repo, settings, nil, nil,
				&agentRepoStub{agentID: agentID, active: !tt.agentDisabled, domain: domain})

			ctx := context.Background()
			if tt.host != "" {
				ctx = WithSignupDomain(ctx, tt.host)
			}
			require.ErrorIs(t, svc.BindInviterOnSignup(ctx, newUser, tt.code), tt.wantErr)
			require.Equal(t, tt.wantInviter, repo.inviters[newUser])
		})
	}
}

func TestApplyAffiliateRebateForOrder_AgentCustomer(t *testing.T) {
	for _, tt := range []struct {
		name       string
		orderType  string
		byAgent    bool
		wantRebate bool
	}{
		{"代理客户充值", payment.OrderTypeBalance, true, false},
		{"代理客户买套餐", payment.OrderTypeSubscription, true, false},
		{"普通邀请充值", payment.OrderTypeBalance, false, true},
		{"普通邀请买套餐", payment.OrderTypeSubscription, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			client := newPaymentConfigServiceTestClient(t)
			ensurePaymentAuditOrderActionUniqueIndex(t, ctx, client)
			user, err := client.User.Create().SetEmail("agent-customer@example.com").SetPasswordHash("hash").SetUsername("c").Save(ctx)
			require.NoError(t, err)
			order, err := client.PaymentOrder.Create().
				SetUserID(user.ID).SetUserEmail(user.Email).SetUserName(user.Username).
				SetAmount(100).SetPayAmount(100).SetFeeRate(0).
				SetRechargeCode("PAY-AGENT").SetOutTradeNo("agent").
				SetPaymentType(payment.TypeAlipay).SetPaymentTradeNo("trade-agent").
				SetOrderType(tt.orderType).SetStatus(OrderStatusPaid).
				SetExpiresAt(time.Now().Add(time.Hour)).SetClientIP("127.0.0.1").SetSrcHost("api.example.com").
				Save(ctx)
			require.NoError(t, err)

			agentID := int64(9001)
			affiliateRepo := &paymentFulfillmentAffiliateRepoStub{
				inviteeSummary: &AffiliateSummary{UserID: user.ID, InviterID: &agentID, CreatedAt: time.Now()},
				inviterSummary: &AffiliateSummary{UserID: agentID, CreatedAt: time.Now()},
			}
			settings := NewSettingService(&paymentFulfillmentSettingRepoStub{values: map[string]string{
				SettingKeyAffiliateEnabled:    "true",
				SettingKeyAffiliateRebateRate: "15",
			}}, nil)
			svc := &PaymentService{
				entClient: client,
				affiliateService: ProvideAffiliateService(affiliateRepo, settings, nil, nil,
					&agentRepoStub{invited: map[int64]bool{user.ID: tt.byAgent}}),
			}
			require.NoError(t, svc.applyAffiliateRebateForOrder(ctx, order))
			if tt.wantRebate {
				require.Len(t, affiliateRepo.accrueCalls, 1)
			} else {
				require.Empty(t, affiliateRepo.accrueCalls)
			}
		})
	}
}

func TestAgentService_PanelRequiresAgent(t *testing.T) {
	ctx := context.Background()
	svc := NewAgentService(&agentRepoStub{agentID: 1}, nil, nil)

	_, err := svc.GetOverview(ctx, 2)
	require.ErrorIs(t, err, ErrAgentRequired)
	_, err = svc.ListPrices(ctx, 2)
	require.ErrorIs(t, err, ErrAgentRequired)
	_, _, err = svc.ListLedger(ctx, 2, 1, 20)
	require.ErrorIs(t, err, ErrAgentRequired)
	_, _, err = svc.ListCustomers(ctx, 2, 1, 20)
	require.ErrorIs(t, err, ErrAgentRequired)

	customers, total, err := svc.ListCustomers(ctx, 1, 1, 20)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.NotContains(t, customers[0].Email, "customer", "代理看到的客户邮箱要打码")
}

func TestAgentService_AdminValidation(t *testing.T) {
	ctx := context.Background()
	repo := &agentRepoStub{}
	svc := NewAgentService(repo, nil, nil)
	ptr := func(v float64) *float64 { return &v }
	groupID, badGroup := int64(5), int64(0)
	text := func(s string) *string { return &s }

	for _, rate := range []float64{0, -0.1, 0.00001, 1.0001, math.NaN(), math.Inf(1)} {
		require.ErrorIs(t, svc.AdminCreate(ctx, AgentCreateInput{UserID: 1, CostRate: rate}), ErrAgentCostRateInvalid)
		require.ErrorIs(t, svc.AdminSetCostRate(ctx, 1, nil, ptr(rate)), ErrAgentCostRateInvalid)
	}
	require.ErrorIs(t, svc.AdminCreate(ctx, AgentCreateInput{UserID: 1, CostRate: 0.8, FreezeDays: 366}), ErrAgentFreezeDaysInvalid)
	for _, domain := range []string{"localhost", "a b.com", "http://a.com", "a.com/x", "-a.com", ".", "a.com:", "a.com:0", "a.com:99999x", strings.Repeat("a.", 130) + "com"} {
		require.ErrorIs(t, svc.AdminCreate(ctx, AgentCreateInput{UserID: 1, CostRate: 0.8, Domain: domain}), ErrAgentDomainInvalid, domain)
	}
	require.ErrorIs(t, svc.AdminUpdate(ctx, 1, AgentUpdateInput{Status: text("paused")}), ErrAgentStatusInvalid)
	require.ErrorIs(t, svc.AdminSetCostRate(ctx, 1, nil, nil), ErrAgentCostRateInvalid, "默认折扣不能清空")
	require.ErrorIs(t, svc.AdminSetCostRate(ctx, 1, &badGroup, ptr(0.8)), ErrAgentGroupInvalid)
	require.Empty(t, repo.created)
	require.Empty(t, repo.updated)
	require.Empty(t, repo.rates)

	require.NoError(t, svc.AdminCreate(ctx, AgentCreateInput{UserID: 1, CostRate: 0.80004, Domain: " Agent.Example.COM:8443 "}))
	require.Equal(t, AgentCreateInput{UserID: 1, CostRate: 0.8, Domain: "agent.example.com:8443"}, repo.created[0])
	require.NoError(t, svc.AdminCreate(ctx, AgentCreateInput{UserID: 2, CostRate: 0.8, Domain: "agent.example.com.:443"}))
	require.Equal(t, "agent.example.com", repo.created[1].Domain)
	require.NoError(t, svc.AdminUpdate(ctx, 1, AgentUpdateInput{Domain: text("")}))
	require.Equal(t, "", *repo.updated[0].Domain)
	require.NoError(t, svc.AdminSetCostRate(ctx, 1, &groupID, nil))
	require.Nil(t, repo.rates[0])
}

func TestAgentService_AdminAddLedgerEntry(t *testing.T) {
	ctx := context.Background()
	repo := &agentRepoStub{}
	svc := NewAgentService(repo, nil, nil)
	entry := func(kind string, amount float64, note, requestID string) AgentLedgerInput {
		return AgentLedgerInput{AgentID: 1, Kind: kind, Amount: amount, Note: note, RequestID: requestID}
	}

	for _, tt := range []struct {
		input AgentLedgerInput
		want  error
	}{
		{entry(AgentLedgerMargin, 1, "", "r"), ErrAgentLedgerKindInvalid},
		{entry(AgentLedgerPayoutBalance, 0, "", "r"), ErrAgentLedgerAmountInvalid},
		{entry(AgentLedgerPayoutBalance, -5, "", "r"), ErrAgentLedgerAmountInvalid},
		{entry(AgentLedgerPayoutOffline, math.NaN(), "", "r"), ErrAgentLedgerAmountInvalid},
		{entry(AgentLedgerPayoutOffline, 1, strings.Repeat("字", 501), "r"), ErrAgentLedgerNoteInvalid},
		{entry(AgentLedgerAdjust, 1, "  ", "r"), ErrAgentLedgerNoteInvalid},
		{entry(AgentLedgerPayoutOffline, 1, "", ""), ErrAgentRequestIDInvalid},
		{entry(AgentLedgerPayoutOffline, 1, "", "a b"), ErrAgentRequestIDInvalid},
	} {
		require.ErrorIs(t, svc.AdminAddLedgerEntry(ctx, tt.input), tt.want)
	}
	require.Empty(t, repo.ledger)

	require.NoError(t, svc.AdminAddLedgerEntry(ctx, entry(AgentLedgerPayoutBalance, 12.5, "", "r1")))
	require.NoError(t, svc.AdminAddLedgerEntry(ctx, entry(AgentLedgerAdjust, -3, "补扣", "r2")))
	require.Equal(t, -12.5, repo.ledger[0].Amount, "结算在账本里记为负数")
	require.Equal(t, -3.0, repo.ledger[1].Amount)
}

func TestFillAgentTrend(t *testing.T) {
	start := time.Date(2026, 2, 27, 0, 0, 0, 0, time.UTC)
	trend := fillAgentTrend([]AgentDailyPoint{{Date: "2026-03-01", AgentTotals: AgentTotals{Profit: 5}}}, start, 3)
	require.Equal(t, []AgentDailyPoint{
		{Date: "2026-02-27"},
		{Date: "2026-02-28"},
		{Date: "2026-03-01", AgentTotals: AgentTotals{Profit: 5}},
	}, trend)
}

func TestAgentSettlementService_RetriesAfterErrorAndStops(t *testing.T) {
	repo := &agentRepoStub{settled: make(chan float64), settleErr: errors.New("db down")}
	var reads atomic.Int32
	creditRate := func(context.Context) (float64, error) {
		if reads.Add(1) == 1 {
			return 0, errors.New("config down")
		}
		return 1.5, nil
	}
	svc := NewAgentSettlementService(repo, creditRate, time.Millisecond)
	svc.Start()
	require.InDelta(t, 1.5, <-repo.settled, 1e-9, "读不到充值倍率时跳过这一轮，不能按 0 或 1 入账")
	require.InDelta(t, 1.5, <-repo.settled, 1e-9)

	done := make(chan struct{})
	go func() { svc.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Stop 应取消正在执行的结算并返回")
	}
	svc.Stop()
	(*AgentSettlementService)(nil).Stop()
}
