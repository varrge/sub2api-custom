//go:build unit

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type agentMarkupReaderStub struct {
	markups map[int64]AgentMarkups
	err     error
	calls   int
}

func (r *agentMarkupReaderStub) CustomerMarkups(_ context.Context, customerID int64) (AgentMarkups, error) {
	r.calls++
	return r.markups[customerID], r.err
}

func (r *agentMarkupReaderStub) DomainMarkups(_ context.Context, domain string) (AgentMarkups, error) {
	if domain == "agent.example.com" {
		return AgentMarkups{Default: 1.5}, r.err
	}
	return AgentMarkups{}, r.err
}

const (
	markupCustomerID = int64(601)
	markupGroupID    = int64(7)
)

func newMarkupResolverForTest() *agentMarkupResolver {
	return newAgentMarkupResolver(&agentMarkupReaderStub{markups: map[int64]AgentMarkups{
		markupCustomerID: {Default: 1.5, Groups: map[int64]float64{markupGroupID: 2}},
	}})
}

func TestAgentMarkups_PriceGroup(t *testing.T) {
	markups := AgentMarkups{Default: 1.1, Groups: map[int64]float64{markupGroupID: 2}}
	group := &Group{ID: 1, RateMultiplier: 1.1, ImageRateMultiplier: 0.5, VideoRateMultiplier: 3, ImagePrice1K: nil}

	priced := markups.PriceGroup(group)
	require.Equal(t, 1.21, priced.RateMultiplier, "去掉浮点尾数")
	require.Equal(t, 0.55, priced.ImageRateMultiplier)
	require.Equal(t, 3.3, priced.VideoRateMultiplier)
	require.Equal(t, 1.1, group.RateMultiplier, "不能改动传入的分组，它可能在共享缓存里")

	require.Equal(t, 2.0, markups.PriceGroup(&Group{ID: markupGroupID, RateMultiplier: 1}).RateMultiplier, "分组单独设置优先")
	require.Equal(t, 1.0, markups.PriceGroup(&Group{ID: 1, RateMultiplier: 1, SubscriptionType: SubscriptionTypeSubscription}).RateMultiplier, "订阅分组不加价")
	require.Equal(t, 1.0, AgentMarkups{}.PriceGroup(&Group{ID: 1, RateMultiplier: 1}).RateMultiplier, "普通用户不加价")
	require.Nil(t, markups.PriceGroup(nil))
}

func TestAgentMarkupResolver_CachesAndFallsBack(t *testing.T) {
	ctx := context.Background()
	reader := &agentMarkupReaderStub{markups: map[int64]AgentMarkups{1: {Default: 1.2}}}
	resolver := newAgentMarkupResolver(reader)
	for range 3 {
		require.Equal(t, 1.2, resolver.ForCustomer(ctx, 1).Default)
		require.Zero(t, resolver.ForCustomer(ctx, 2).Default, "不属于代理的用户也要缓存")
	}
	require.Equal(t, 2, reader.calls)

	reader.err = errors.New("db down")
	require.Equal(t, 1.0, resolver.ForCustomer(ctx, 3).For(1, SubscriptionTypeStandard), "查询失败按主站价")
	reader.err = nil
	reader.markups[3] = AgentMarkups{Default: 1.3}
	require.Equal(t, 1.3, resolver.ForCustomer(ctx, 3).Default, "失败结果不缓存")

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	require.Equal(t, 1.2, newAgentMarkupResolver(&ctxAwareMarkupReader{}).ForCustomer(canceled, 1).Default,
		"发起查询的请求已取消时，仍要拿到倍率")

	require.Equal(t, 1.5, resolver.ForHost(ctx, "Agent.Example.com:443").Default)
	require.Zero(t, resolver.ForHost(ctx, "main.example.com").Default)
	var unset *agentMarkupResolver
	require.Zero(t, unset.ForCustomer(ctx, 1).Default)
	require.Zero(t, unset.ForHost(ctx, "agent.example.com").Default)
}

type ctxAwareMarkupReader struct{ agentMarkupReaderStub }

func (*ctxAwareMarkupReader) CustomerMarkups(ctx context.Context, _ int64) (AgentMarkups, error) {
	return AgentMarkups{Default: 1.2}, ctx.Err()
}

// 两条转发链路都要做到：客户多付的正好是倍率，主站成本口径不变，倍率记进用量日志。
func TestAgentMarkup_AppliedToGatewayBilling(t *testing.T) {
	groupID := markupGroupID
	standard := &Group{ID: markupGroupID, RateMultiplier: 0.5, SubscriptionType: SubscriptionTypeStandard}
	other := &Group{ID: 8, RateMultiplier: 0.5, SubscriptionType: SubscriptionTypeStandard}
	otherID := other.ID
	subscribed := &Group{ID: markupGroupID, RateMultiplier: 0.5, SubscriptionType: SubscriptionTypeSubscription}
	images := &Group{ID: 8, RateMultiplier: 0.5, SubscriptionType: SubscriptionTypeStandard, ImageRateIndependent: true, ImageRateMultiplier: 3}

	type bill struct {
		log *UsageLog
		cmd *UsageBillingCommand
	}
	runGateway := func(t *testing.T, resolver *agentMarkupResolver, key *APIKey, userID int64, sub *UserSubscription, imageCount int) bill {
		usageRepo := &openAIRecordUsageLogRepoStub{}
		billingRepo := &openAIRecordUsageBillingRepoStub{result: &UsageBillingApplyResult{Applied: true}}
		svc := newGatewayRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{})
		svc.agentMarkups = resolver
		require.NoError(t, svc.RecordUsage(context.Background(), &RecordUsageInput{
			Result: &ForwardResult{RequestID: "markup", Usage: ClaudeUsage{InputTokens: 1000, OutputTokens: 600},
				Model: "claude-sonnet-4", Duration: time.Second, ImageCount: imageCount},
			APIKey: key, User: &User{ID: userID}, Account: &Account{ID: 701}, Subscription: sub,
		}))
		return bill{usageRepo.lastLog, billingRepo.lastCmd}
	}
	runOpenAI := func(t *testing.T, resolver *agentMarkupResolver, key *APIKey, userID int64, sub *UserSubscription, imageCount int) bill {
		usageRepo := &openAIRecordUsageLogRepoStub{}
		billingRepo := &openAIRecordUsageBillingRepoStub{result: &UsageBillingApplyResult{Applied: true}}
		svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
		svc.agentMarkups = resolver
		require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result: &OpenAIForwardResult{RequestID: "markup", Usage: OpenAIUsage{InputTokens: 1000, OutputTokens: 600},
				Model: "gpt-5.1", Duration: time.Second, ImageCount: imageCount},
			APIKey: key, User: &User{ID: userID}, Account: &Account{ID: 701, Type: AccountTypeAPIKey}, Subscription: sub,
		}))
		return bill{usageRepo.lastLog, billingRepo.lastCmd}
	}

	for name, run := range map[string]func(*testing.T, *agentMarkupResolver, *APIKey, int64, *UserSubscription, int) bill{
		"gateway": runGateway, "openai": runOpenAI,
	} {
		for _, tt := range []struct {
			name   string
			key    *APIKey
			userID int64
			sub    *UserSubscription
			images int
			markup float64
		}{
			{"分组单独倍率", &APIKey{ID: 1, Quota: 100, GroupID: &groupID, Group: standard}, markupCustomerID, nil, 0, 2},
			{"默认倍率", &APIKey{ID: 1, Quota: 100, GroupID: &otherID, Group: other}, markupCustomerID, nil, 0, 1.5},
			{"没有分组用默认倍率", &APIKey{ID: 1, Quota: 100}, markupCustomerID, nil, 0, 1.5},
			{"独立图片倍率也叠加", &APIKey{ID: 1, Quota: 100, GroupID: &otherID, Group: images}, markupCustomerID, nil, 2, 1.5},
			{"订阅计费不叠加", &APIKey{ID: 1, Quota: 100, GroupID: &groupID, Group: subscribed}, markupCustomerID, &UserSubscription{ID: 5}, 0, 1},
			{"不是代理的客户", &APIKey{ID: 1, Quota: 100, GroupID: &groupID, Group: standard}, 602, nil, 0, 1},
		} {
			t.Run(name+"/"+tt.name, func(t *testing.T) {
				base := run(t, nil, tt.key, tt.userID, tt.sub, tt.images)
				got := run(t, newMarkupResolverForTest(), tt.key, tt.userID, tt.sub, tt.images)

				require.Positive(t, base.log.ActualCost)
				require.InDelta(t, base.log.ActualCost*tt.markup, got.log.ActualCost, 1e-12)
				require.InDelta(t, base.log.RateMultiplier*tt.markup, got.log.RateMultiplier, 1e-12, "客户看到的倍率和扣费一致")
				require.InDelta(t, base.cmd.BalanceCost*tt.markup, got.cmd.BalanceCost, 1e-12)
				require.InDelta(t, base.cmd.APIKeyQuotaCost*tt.markup, got.cmd.APIKeyQuotaCost, 1e-12)
				require.InDelta(t, base.cmd.SubscriptionCost, got.cmd.SubscriptionCost, 1e-12)
				require.InDelta(t, base.cmd.AccountQuotaCost, got.cmd.AccountQuotaCost, 1e-12, "账号成本不受影响")
				require.InDelta(t, base.log.TotalCost, got.log.TotalCost, 1e-12, "官方价口径不变")
				require.Nil(t, base.log.AgentMarkup)
				if tt.markup == 1 {
					require.Nil(t, got.log.AgentMarkup)
				} else {
					require.NotNil(t, got.log.AgentMarkup)
					require.InDelta(t, tt.markup, *got.log.AgentMarkup, 1e-12)
				}
			})
		}
	}
}

func TestAgentMarkup_BatchImageFollowsTheJob(t *testing.T) {
	ctx := context.Background()
	submit := func(resolver *agentMarkupResolver) *BatchImageJob {
		svc, repo, _, _, _ := newTestBatchImagePublicService(true)
		svc.GroupRepo = &publicBatchImageGroupRepo{groups: map[int64]*Group{markupGroupID: {
			ID: markupGroupID, Platform: PlatformGemini, RateMultiplier: 0.5, AllowBatchImageGeneration: true,
			BatchImageDiscountMultiplier: 0.5, BatchImageHoldMultiplier: 0.6,
		}}}
		svc.agentMarkups = resolver
		groupID := markupGroupID
		got, err := svc.Submit(ctx, BatchImageOwner{UserID: markupCustomerID, APIKeyID: 22, GroupID: &groupID}, validBatchImageSubmitRequest(), "")
		require.NoError(t, err)
		return repo.jobs[got.ID]
	}
	base, job := submit(nil), submit(newMarkupResolverForTest())
	require.Nil(t, base.AgentMarkup)
	require.NotNil(t, job.AgentMarkup)
	require.InDelta(t, 2, *job.AgentMarkup, 1e-12)
	require.InDelta(t, base.BillableUnitPrice*2, job.BillableUnitPrice, 1e-12)
	require.InDelta(t, *base.HoldAmount*2, *job.HoldAmount, 1e-12, "冻结金额也要跟着加，否则结算会超出冻结")

	settleRepo := newFakeBatchImageRepository()
	settling := testSettlingBatchImageJob("imgbatch_markup")
	settling.ItemCount, settling.SuccessCount, settling.FailCount = 2, 2, 0
	settling.PricingSnapshotVersion = 1
	settling.GroupRateMultiplier, settling.BatchDiscountMultiplier = job.GroupRateMultiplier, job.BatchDiscountMultiplier
	settling.BillableUnitPrice, settling.HoldAmount, settling.AgentMarkup = job.BillableUnitPrice, job.HoldAmount, job.AgentMarkup
	settleRepo.jobs[settling.BatchID] = settling
	usageRepo := &openAIRecordUsageLogRepoStub{}
	settlement := &BatchImageSettlementService{Repo: settleRepo, BillingRepo: &fakeBatchImageBillingRepo{}, UsageLogRepo: usageRepo,
		Pricing: &fakeBatchImagePricingResolver{unitPrice: 0.25}}
	_, err := settlement.Settle(ctx, settling.BatchID)
	require.NoError(t, err)
	require.NotNil(t, usageRepo.lastLog)
	require.InDelta(t, 2*job.BillableUnitPrice, usageRepo.lastLog.ActualCost, 1e-12)
	require.InDelta(t, 2, *usageRepo.lastLog.AgentMarkup, 1e-12)
}

func TestAPIKeyService_CustomerPricesIncludeAgentMarkup(t *testing.T) {
	ctx := context.Background()
	groups := []Group{
		{ID: markupGroupID, RateMultiplier: 0.5, SubscriptionType: SubscriptionTypeStandard, Status: StatusActive},
		{ID: 9, RateMultiplier: 1, SubscriptionType: SubscriptionTypeSubscription, Status: StatusActive},
	}
	svc := &APIKeyService{
		groupRepo:         &agentPriceGroupRepoStub{groups: groups},
		userGroupRateRepo: &agentPriceRateRepoStub{rates: map[int64]float64{markupGroupID: 0.4, 9: 0.8}},
		agentMarkups:      newMarkupResolverForTest(),
	}
	rates, err := svc.GetUserGroupRates(ctx, markupCustomerID)
	require.NoError(t, err)
	require.Equal(t, map[int64]float64{markupGroupID: 0.8, 9: 0.8}, rates)

	rates, err = svc.GetUserGroupRates(ctx, 602)
	require.NoError(t, err)
	require.Equal(t, map[int64]float64{markupGroupID: 0.4, 9: 0.8}, rates)

	var unset *APIKeyService
	require.Equal(t, 1.0, unset.AgentMarkups(ctx, markupCustomerID).For(1, ""))
}

type agentPriceGroupRepoStub struct {
	GroupRepository
	groups []Group
}

func (r *agentPriceGroupRepoStub) ListActive(context.Context) ([]Group, error) { return r.groups, nil }

type agentPriceRateRepoStub struct {
	UserGroupRateRepository
	rates map[int64]float64
}

func (r *agentPriceRateRepoStub) GetByUserID(context.Context, int64) (map[int64]float64, error) {
	return r.rates, nil
}

// 漏接任何一处都不会报错，只会让客户悄悄按主站价扣费，或者收到主站品牌的邮件，所以要专门检查。
func TestProvideAgentService_ConnectsMarkupAndBrand(t *testing.T) {
	gateway, openAI, batch, keys := &GatewayService{}, &OpenAIGatewayService{}, &BatchImagePublicService{}, &APIKeyService{}
	settings := NewSettingService(&paymentFulfillmentSettingRepoStub{}, &config.Config{})
	email := &EmailService{}
	require.NotNil(t, ProvideAgentService(&agentRepoStub{}, nil, settings, gateway, openAI, batch, keys, email))
	require.NotNil(t, settings.agentSites)
	require.Same(t, settings.agentSites, email.agentSites)
	for _, resolver := range []*agentMarkupResolver{gateway.agentMarkups, openAI.agentMarkups, batch.agentMarkups, keys.agentMarkups} {
		require.NotNil(t, resolver)
	}
}
