package monthcard_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/monthcard"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// Reconcile a real top-up, card issuance, balance spillover and refund against
// the same wallet, usage log and agent ledger. Only the payment provider is local.
func TestAgentMonthCardPaymentReconciliation(t *testing.T) {
	db, client := paymentFlowDB(t)
	ctx := t.Context()
	agents := repository.NewAgentRepository(client)
	affiliates := repository.NewAffiliateRepository(client, db)
	affiliate := service.ProvideAffiliateService(affiliates, nil, nil, nil, agents)
	users := repository.NewUserRepository(client, db)
	redeem := service.NewRedeemService(repository.NewRedeemCodeRepository(client), users, nil, nil, nil, client, nil, affiliate)
	svc := service.NewPaymentService(client, payment.NewRegistry(), payment.NewDefaultLoadBalancer(client, nil), redeem, nil, nil, users, nil, affiliate)
	store := monthcard.NewStore(db)
	svc.SetMonthCardStore(store)
	owner, err := client.User.Create().SetEmail("agent@example.test").SetPasswordHash("test").Save(ctx)
	require.NoError(t, err)
	require.NoError(t, agents.Create(ctx, service.AgentCreateInput{UserID: owner.ID, CostRate: 0.8}))
	customer, err := client.User.Create().SetEmail("buyer@example.test").SetPasswordHash("test").Save(ctx)
	require.NoError(t, err)
	bound, err := affiliates.BindInviter(ctx, customer.ID, owner.ID)
	require.NoError(t, err)
	require.True(t, bound)
	group, err := client.Group.Create().SetName("Test card").SetPlatform("openai").SetSubscriptionType("subscription").Save(ctx)
	require.NoError(t, err)
	key, err := client.APIKey.Create().SetUserID(customer.ID).SetName("test").SetKey("local-test").SetGroupID(group.ID).Save(ctx)
	require.NoError(t, err)
	account, err := client.Account.Create().SetName("local").SetPlatform("openai").SetType("apikey").SetCredentials(map[string]any{}).Save(ctx)
	require.NoError(t, err)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("act") != "refund" || r.FormValue("money") != "198.00" {
			t.Errorf("unexpected refund request %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":1,"msg":"refund successful"}`))
	}))
	t.Cleanup(gateway.Close)
	cfg, err := json.Marshal(map[string]string{"pid": "1001", "pkey": "local-test", "apiBase": gateway.URL,
		"notifyUrl": "https://merchant.test/notify", "returnUrl": "https://merchant.test/return"})
	require.NoError(t, err)
	inst, err := client.PaymentProviderInstance.Create().SetProviderKey(payment.TypeEasyPay).SetName("test").
		SetConfig(string(cfg)).SetSupportedTypes(payment.TypeWxpay).SetRefundEnabled(true).Save(ctx)
	require.NoError(t, err)
	id := strconv.FormatInt(inst.ID, 10)
	newPaid := func(kind string, amount, paid float64, purchase *monthcard.Purchase) int64 {
		t.Helper()
		snapshot := map[string]any{"schema_version": 1, "provider_instance_id": id, "provider_key": payment.TypeEasyPay,
			"merchant_id": "1001", "account_type": "personal"}
		order := client.PaymentOrder.Create().SetUserID(customer.ID).SetUserEmail(customer.Email).SetUserName("buyer").
			SetOrderType(kind).SetAmount(amount).SetPayAmount(paid).SetRechargeCode("test-" + kind).
			SetOutTradeNo("sub2_" + kind).SetPaymentTradeNo("trade_" + kind).SetPaymentType(payment.TypeWxpay).
			SetProviderInstanceID(id).SetProviderKey(payment.TypeEasyPay).SetStatus(service.OrderStatusPaid).
			SetPaidAt(time.Now()).SetExpiresAt(time.Now().Add(time.Hour)).SetClientIP("127.0.0.1").SetSrcHost("example.test")
		if purchase != nil {
			snapshot["month_card_purchase"] = purchase
			order.SetSubscriptionGroupID(group.ID).SetSubscriptionDays(30)
		} else {
			snapshot["recharge_bonus_mode"] = "bonus"
			order.SetBonusAmount(amount - paid)
		}
		o, err := order.SetProviderSnapshot(snapshot).Save(ctx)
		require.NoError(t, err)
		return o.ID
	}
	require.NoError(t, svc.ExecuteBalanceFulfillment(ctx, newPaid(payment.OrderTypeBalance, 120, 100, nil)))
	checkWallet(t, db, customer.ID, 120, 20, 0)
	product := monthcard.Product{GroupID: group.ID, Name: "Solo card", PriceCNY: 198, BaseQuotaUSD: 24,
		Tiers: []monthcard.Tier{{Members: 2, QuotaUSD: 28}}, MaxMembers: 2, RecruitmentHours: 48, ForSale: true}
	require.NoError(t, store.SaveProduct(ctx, &product))
	purchase, err := store.PreparePurchase(ctx, customer.ID, product.ID, "solo", "")
	require.NoError(t, err)
	cardID := newPaid(payment.OrderTypeMonthCard, 198, 198, purchase)
	require.NoError(t, svc.ExecuteMonthCardFulfillment(ctx, cardID))
	at := time.Now()
	snap, err := store.Admit(ctx, customer.ID, group.ID, at)
	require.NoError(t, err)
	// Weekly cap is 6. The rest uses 100 of principal, then 20 of bonus.
	result, err := billingApply(db, snap, "spill", key.ID, 126)
	require.NoError(t, err)
	require.Equal(t, 120.0, result.MonthCardSettlement.BalanceCost)
	checkWallet(t, db, customer.ID, 0, 0, 0)
	_, err = repository.NewUsageLogRepository(client, db).Create(ctx, &service.UsageLog{
		UserID: customer.ID, APIKeyID: key.ID, GroupID: &group.ID, AccountID: account.ID, RequestID: "spill", Model: "test",
		TotalCost: 63, ActualCost: 126, BillingType: service.BillingTypeSubscription, CreatedAt: at})
	require.NoError(t, err)
	check := func(revenue, credited float64) {
		t.Helper()
		_, err := agents.Settle(ctx, at, 1)
		require.NoError(t, err)
		totals, err := agents.Totals(ctx, owner.ID, time.Time{})
		require.NoError(t, err)
		require.Equal(t, revenue, totals.Revenue)
		balance, err := agents.Balance(ctx, owner.ID, at)
		require.NoError(t, err)
		require.InDelta(t, credited, balance.Credited, 1e-8)
	}
	check(318, 59.6) // Card 198 × 20% plus paid balance 100 × 20%.
	plan, early, err := svc.PrepareRefund(ctx, cardID, 198, "test", false, true)
	require.NoError(t, err)
	require.Nil(t, early)
	refund, err := svc.ExecuteRefund(ctx, plan)
	require.NoError(t, err)
	require.True(t, refund.Success)
	check(120, 20)
	check(120, 20)
}
