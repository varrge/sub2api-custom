package service

import (
	"context"
	"math"
	"net"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

// ErrAgentRequired 表示当前登录用户不是代理。
var ErrAgentRequired = infraerrors.Forbidden("AGENT_REQUIRED", "this account is not an agent")

var (
	agentDomainPattern    = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(:[1-9][0-9]{0,4})?$`)
	agentRequestIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

const agentDomainMaxLength = 253

// AgentService 提供代理面板和管理后台的代理管理。
type AgentService struct {
	repo             AgentRepository
	affiliateService *AffiliateService
	settingService   *SettingService
	dns              agentDNSResolver
	sites            *agentSiteResolver
}

func NewAgentService(repo AgentRepository, affiliateService *AffiliateService, settingService *SettingService) *AgentService {
	sites := &agentSiteResolver{reader: repo}
	if settingService != nil {
		// 公开设置要按访问的域名换成代理的品牌
		settingService.agentSites = sites
	}
	return &AgentService{
		repo:             repo,
		affiliateService: affiliateService,
		settingService:   settingService,
		dns:              net.DefaultResolver,
		sites:            sites,
	}
}

// ---------- 代理面板：userID 一律来自登录态 ----------

// IsAgent 判断用户是否开通过代理。停用的代理仍可查看历史账单。
func (s *AgentService) IsAgent(ctx context.Context, userID int64) (bool, error) {
	return s.repo.Exists(ctx, userID)
}

func (s *AgentService) requireAgent(ctx context.Context, userID int64) error {
	ok, err := s.repo.Exists(ctx, userID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrAgentRequired
	}
	return nil
}

// requireActiveAgent 用于修改类操作：停用的代理只能看账单，不能再改售价和域名。
func (s *AgentService) requireActiveAgent(ctx context.Context, userID int64) error {
	if err := s.requireAgent(ctx, userID); err != nil {
		return err
	}
	active, err := s.repo.IsActive(ctx, userID)
	if err != nil {
		return err
	}
	if !active {
		return ErrAgentDisabled
	}
	return nil
}

func (s *AgentService) GetOverview(ctx context.Context, userID int64) (*AgentOverview, error) {
	if err := s.requireAgent(ctx, userID); err != nil {
		return nil, err
	}
	agent, err := s.repo.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	overview := &AgentOverview{Agent: *agent}

	today := timezone.Today()
	for _, item := range []struct {
		since  time.Time
		target *AgentTotals
	}{
		{today, &overview.Today},
		{timezone.StartOfMonth(today), &overview.Month},
		{time.Time{}, &overview.Total},
	} {
		if *item.target, err = s.repo.Totals(ctx, userID, item.since); err != nil {
			return nil, err
		}
	}

	trendStart := today.AddDate(0, 0, 1-AgentTrendDays)
	points, err := s.repo.DailyTotals(ctx, userID, trendStart, timezone.Name())
	if err != nil {
		return nil, err
	}
	overview.Trend = fillAgentTrend(points, trendStart, AgentTrendDays)

	if overview.Balance, err = s.repo.Balance(ctx, userID, today); err != nil {
		return nil, err
	}
	rates, err := s.repo.CashRates(ctx, userID)
	if err != nil {
		return nil, err
	}
	// 客户用了多种币种付款时没有单一折算率，只显示平台额度
	if len(rates) == 1 {
		overview.CashRate = &rates[0]
	}
	return overview, nil
}

// fillAgentTrend 补齐没有用量的日期，让走势图横轴连续。
func fillAgentTrend(points []AgentDailyPoint, start time.Time, days int) []AgentDailyPoint {
	byDate := make(map[string]AgentDailyPoint, len(points))
	for _, p := range points {
		byDate[p.Date] = p
	}
	trend := make([]AgentDailyPoint, days)
	for i := range trend {
		date := start.AddDate(0, 0, i).Format("2006-01-02")
		trend[i] = AgentDailyPoint{Date: date, AgentTotals: byDate[date].AgentTotals}
	}
	return trend
}

func (s *AgentService) ListPrices(ctx context.Context, userID int64) ([]AgentGroupPrice, error) {
	if err := s.requireAgent(ctx, userID); err != nil {
		return nil, err
	}
	return s.repo.ListPublicGroupPrices(ctx, userID)
}

func (s *AgentService) ListPlans(ctx context.Context, userID int64) ([]AgentPlanPrice, error) {
	if err := s.requireAgent(ctx, userID); err != nil {
		return nil, err
	}
	return s.repo.ListPlanPrices(ctx, userID)
}

// SetMarkup 设置售价倍率，只影响之后的用量。
// groupID 为 nil 时改默认倍率；markup 为 nil 时让分组恢复使用默认倍率。
func (s *AgentService) SetMarkup(ctx context.Context, userID int64, groupID *int64, markup *float64) error {
	if err := s.requireActiveAgent(ctx, userID); err != nil {
		return err
	}
	if groupID != nil && *groupID <= 0 {
		return ErrAgentGroupInvalid
	}
	if markup == nil {
		if groupID == nil {
			return ErrAgentMarkupInvalid
		}
		return s.repo.SetMarkup(ctx, userID, groupID, nil)
	}
	if math.IsNaN(*markup) || math.IsInf(*markup, 0) {
		return ErrAgentMarkupInvalid
	}
	// 先按库里的 4 位小数取整再校验
	normalized := roundTo(*markup, 4)
	if normalized < agentMarkupMin || normalized > agentMarkupMax {
		return ErrAgentMarkupInvalid
	}
	return s.repo.SetMarkup(ctx, userID, groupID, &normalized)
}

func (s *AgentService) ListCustomers(ctx context.Context, userID int64, page, pageSize int) ([]AgentCustomer, int64, error) {
	if err := s.requireAgent(ctx, userID); err != nil {
		return nil, 0, err
	}
	items, total, err := s.repo.ListCustomers(ctx, userID, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	for i := range items {
		items[i].Email = maskEmail(items[i].Email)
	}
	return items, total, nil
}

func (s *AgentService) ListLedger(ctx context.Context, userID int64, page, pageSize int) ([]AgentLedgerEntry, int64, error) {
	if err := s.requireAgent(ctx, userID); err != nil {
		return nil, 0, err
	}
	items, total, err := s.repo.ListLedger(ctx, userID, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	for i := range items {
		items[i].CustomerEmail = maskEmail(items[i].CustomerEmail)
	}
	return items, total, nil
}

// ---------- 管理后台 ----------

func (s *AgentService) AdminList(ctx context.Context) ([]AgentAdminSummary, error) {
	today := timezone.Today()
	return s.repo.ListAdminSummaries(ctx, today, today.AddDate(0, 0, 1-AgentTrendDays))
}

func (s *AgentService) AdminCreate(ctx context.Context, input AgentCreateInput) error {
	if input.UserID <= 0 {
		return ErrUserNotFound
	}
	domain, err := normalizeAgentDomain(input.Domain)
	if err != nil {
		return err
	}
	input.Domain = domain
	if err := validateAgentFreezeDays(input.FreezeDays); err != nil {
		return err
	}
	if input.CostRate, err = normalizeAgentCostRate(input.CostRate); err != nil {
		return err
	}
	return s.repo.Create(ctx, input)
}

func (s *AgentService) AdminUpdate(ctx context.Context, userID int64, input AgentUpdateInput) error {
	if input.Status != nil && *input.Status != AgentStatusActive && *input.Status != AgentStatusDisabled {
		return ErrAgentStatusInvalid
	}
	if input.Domain != nil {
		domain, err := normalizeAgentDomain(*input.Domain)
		if err != nil {
			return err
		}
		input.Domain = &domain
	}
	if input.FreezeDays != nil {
		if err := validateAgentFreezeDays(*input.FreezeDays); err != nil {
			return err
		}
	}
	return s.repo.Update(ctx, userID, input)
}

// AdminSetCostRate 设置进货折扣，只影响之后的用量和套餐订单。
// groupID 为 nil 时改默认折扣；costRate 为 nil 时让分组恢复使用默认折扣。
func (s *AgentService) AdminSetCostRate(ctx context.Context, userID int64, groupID *int64, costRate *float64) error {
	if groupID != nil && *groupID <= 0 {
		return ErrAgentGroupInvalid
	}
	if costRate == nil {
		if groupID == nil {
			return ErrAgentCostRateInvalid
		}
		return s.repo.SetCostRate(ctx, userID, groupID, nil)
	}
	normalized, err := normalizeAgentCostRate(*costRate)
	if err != nil {
		return err
	}
	return s.repo.SetCostRate(ctx, userID, groupID, &normalized)
}

func (s *AgentService) AdminListGroups(ctx context.Context, userID int64) ([]AgentGroupStats, error) {
	if _, err := s.repo.Get(ctx, userID); err != nil {
		return nil, err
	}
	return s.repo.ListGroupStats(ctx, userID, timezone.Today().AddDate(0, 0, 1-AgentTrendDays))
}

func (s *AgentService) AdminListLedger(ctx context.Context, userID int64, page, pageSize int) ([]AgentLedgerEntry, int64, error) {
	if _, err := s.repo.Get(ctx, userID); err != nil {
		return nil, 0, err
	}
	return s.repo.ListLedger(ctx, userID, page, pageSize)
}

// AdminAddLedgerEntry 登记结算（金额填正数）或调整（可正可负，必须写原因）。
func (s *AgentService) AdminAddLedgerEntry(ctx context.Context, input AgentLedgerInput) error {
	if math.IsNaN(input.Amount) || math.IsInf(input.Amount, 0) {
		return ErrAgentLedgerAmountInvalid
	}
	input.Amount = roundTo(input.Amount, 8)
	input.Note = strings.TrimSpace(input.Note)
	if utf8.RuneCountInString(input.Note) > agentNoteMaxLength {
		return ErrAgentLedgerNoteInvalid
	}
	if len(input.RequestID) > agentRequestIDMaxLen || !agentRequestIDPattern.MatchString(input.RequestID) {
		return ErrAgentRequestIDInvalid
	}

	switch input.Kind {
	case AgentLedgerPayoutBalance, AgentLedgerPayoutOffline:
		if input.Amount <= 0 {
			return ErrAgentLedgerAmountInvalid
		}
		input.Amount = -input.Amount
	case AgentLedgerAdjust:
		if input.Amount == 0 {
			return ErrAgentLedgerAmountInvalid
		}
		if input.Note == "" {
			return ErrAgentLedgerNoteInvalid
		}
	default:
		return ErrAgentLedgerKindInvalid
	}

	input.EntryDate = timezone.Today()
	if err := s.repo.AddLedgerEntry(ctx, input); err != nil {
		return err
	}
	if input.Kind == AgentLedgerPayoutBalance && s.affiliateService != nil {
		s.affiliateService.invalidateAffiliateCaches(ctx, input.AgentID)
	}
	return nil
}

func validateAgentFreezeDays(days int) error {
	if days < 0 || days > agentFreezeDaysMax {
		return ErrAgentFreezeDaysInvalid
	}
	return nil
}

// normalizeAgentCostRate 按库里的 4 位小数取整后再校验，避免 0.00001 被存成 0。
func normalizeAgentCostRate(rate float64) (float64, error) {
	if math.IsNaN(rate) || math.IsInf(rate, 0) {
		return 0, ErrAgentCostRateInvalid
	}
	rate = roundTo(rate, 4)
	if rate <= 0 || rate > 1 {
		return 0, ErrAgentCostRateInvalid
	}
	return rate, nil
}

func normalizeAgentDomain(raw string) (string, error) {
	domain := normalizeHost(raw)
	if domain == "" && strings.TrimSpace(raw) == "" {
		return "", nil
	}
	if len(domain) > agentDomainMaxLength || !agentDomainPattern.MatchString(domain) {
		return "", ErrAgentDomainInvalid
	}
	return domain, nil
}

// normalizeHost 统一 Host 头的写法：小写、去掉末尾的点和默认端口。
// 非默认端口必须保留：代理可能和主站同域名、只靠端口区分，去掉端口会把主站的新用户全归给代理。
func normalizeHost(raw string) string {
	host := strings.ToLower(strings.TrimSpace(raw))
	name, port, err := net.SplitHostPort(host)
	if err != nil {
		return strings.TrimSuffix(host, ".")
	}
	name = strings.TrimSuffix(name, ".")
	if port == "80" || port == "443" {
		return name
	}
	return net.JoinHostPort(name, port)
}
