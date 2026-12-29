package service

import (
	"context"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	gocache "github.com/patrickmn/go-cache"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
)

// agentMarkupCacheTTL 也是代理改倍率后的最长生效延迟。
const agentMarkupCacheTTL = 30 * time.Second

const agentMarkupLoadTimeout = 5 * time.Second

// AgentMarkups 是某个客户要叠加的代理售价倍率。零值表示不属于任何代理，按主站售价。
type AgentMarkups struct {
	Default float64
	Groups  map[int64]float64
}

// For 返回分组的倍率。订阅分组按套餐收费，不叠加。
func (m AgentMarkups) For(groupID int64, subscriptionType string) float64 {
	if m.Default == 0 || subscriptionType == SubscriptionTypeSubscription {
		return 1
	}
	if markup, ok := m.Groups[groupID]; ok {
		return markup
	}
	return m.Default
}

func (m AgentMarkups) forGroup(group *Group) float64 {
	if group == nil {
		return m.For(0, "")
	}
	return m.For(group.ID, group.SubscriptionType)
}

// PriceGroup 返回按客户售价改写倍率的分组，让客户看到的价格和扣费一致，也不暴露主站原价。
// 传入的分组可能来自共享缓存，所以改的是副本。
func (m AgentMarkups) PriceGroup(g *Group) *Group {
	if g == nil {
		return nil
	}
	priced := *g
	priced.RateMultiplier = m.PriceRate(g.RateMultiplier, g.ID, g.SubscriptionType)
	priced.TemporaryRateMultiplier = m.PriceRate(g.TemporaryRateMultiplier, g.ID, g.SubscriptionType)
	priced.ImageRateMultiplier = m.PriceRate(g.ImageRateMultiplier, g.ID, g.SubscriptionType)
	priced.VideoRateMultiplier = m.PriceRate(g.VideoRateMultiplier, g.ID, g.SubscriptionType)
	return &priced
}

// PriceRate 把主站倍率换算成客户看到的倍率。只用于展示，所以去掉浮点尾数（1.2100000000000002）。
func (m AgentMarkups) PriceRate(rate float64, groupID int64, subscriptionType string) float64 {
	markup := m.For(groupID, subscriptionType)
	if markup == 1 {
		return rate
	}
	return roundTo(rate*markup, 6)
}

// AgentMarkupReader 读取当前生效的代理倍率；不属于任何正常状态的代理时返回零值。
type AgentMarkupReader interface {
	CustomerMarkups(ctx context.Context, customerID int64) (AgentMarkups, error)
	DomainMarkups(ctx context.Context, domain string) (AgentMarkups, error)
}

// agentMarkupResolver 给计费和价格展示提供倍率，按客户缓存。
type agentMarkupResolver struct {
	reader AgentMarkupReader
	cache  *gocache.Cache
	sf     singleflight.Group
}

func newAgentMarkupResolver(reader AgentMarkupReader) *agentMarkupResolver {
	return &agentMarkupResolver{reader: reader, cache: gocache.New(agentMarkupCacheTTL, time.Minute)}
}

// ForCustomer 查询失败时按主站售价处理：宁可少加价，也不能让客户的扣费失败。
func (r *agentMarkupResolver) ForCustomer(ctx context.Context, customerID int64) AgentMarkups {
	if r == nil || customerID <= 0 {
		return AgentMarkups{}
	}
	// 其他实例可能还缓存着企业转换前的个人倍率，优先信任本次鉴权身份。
	if user, _ := ctx.Value(enterprisePricingKey{}).(*User); user.IsEnterprise() && user.ID == customerID {
		return AgentMarkups{}
	}
	key := strconv.FormatInt(customerID, 10)
	if cached, ok := r.cache.Get(key); ok {
		if markups, ok := cached.(AgentMarkups); ok {
			return markups
		}
	}
	value, err, _ := r.sf.Do(key, func() (any, error) {
		// 结果会分给同时等待的其他请求，不能因为第一个请求被取消就让计费拿不到倍率
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), agentMarkupLoadTimeout)
		defer cancel()
		markups, err := r.reader.CustomerMarkups(loadCtx, customerID)
		if err != nil {
			return nil, err
		}
		r.cache.SetDefault(key, markups)
		return markups, nil
	})
	if err != nil {
		logger.L().Warn("agent.markup_lookup_failed", zap.Int64("customer_id", customerID), zap.Error(err))
		return AgentMarkups{}
	}
	markups, _ := value.(AgentMarkups)
	return markups
}

func (r *agentMarkupResolver) invalidateCustomer(customerID int64) {
	if r != nil {
		r.cache.Delete(strconv.FormatInt(customerID, 10))
	}
}

// ForHost 按访问的域名找代理。Host 头由访客控制，所以不缓存，避免缓存被随意撑大。
func (r *agentMarkupResolver) ForHost(ctx context.Context, host string) AgentMarkups {
	domain := normalizeHost(host)
	if r == nil || domain == "" {
		return AgentMarkups{}
	}
	markups, err := r.reader.DomainMarkups(ctx, domain)
	if err != nil {
		logger.L().Warn("agent.domain_markup_lookup_failed", zap.String("domain", domain), zap.Error(err))
		return AgentMarkups{}
	}
	return markups
}

// applyToUsage 在费用算定之后叠加倍率，扣费和用量日志一起改。
// 放在这里而不是并进分组倍率，是因为分组倍率还参与选账号和利润控制，那些要按主站售价算。
func (r *agentMarkupResolver) applyToUsage(ctx context.Context, user *User, group *Group, cost *CostBreakdown, usageLog *UsageLog) {
	// 异步计费任务不会继承鉴权上下文，使用扣费时携带的用户快照判断企业身份。
	if r == nil || cost == nil || usageLog.BillingType != BillingTypeBalance || user.IsEnterprise() {
		return
	}
	markup := r.ForCustomer(ctx, usageLog.UserID).forGroup(group)
	if markup == 1 {
		return
	}
	cost.ActualCost *= markup
	usageLog.ActualCost = cost.ActualCost
	usageLog.RateMultiplier *= markup
	usageLog.AgentMarkup = &markup
}
