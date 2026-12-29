package service

import (
	"context"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	AgentStatusActive   = "active"
	AgentStatusDisabled = "disabled"

	AgentLedgerMargin        = "margin"
	AgentLedgerPayoutBalance = "payout_balance"
	AgentLedgerPayoutOffline = "payout_offline"
	AgentLedgerAdjust        = "adjust"

	// AgentTrendDays 是代理面板走势图和主站净利统计的天数。
	AgentTrendDays = 30

	AgentFreezeDaysDefault = 7
	agentFreezeDaysMax     = 365
	agentNoteMaxLength     = 500
	agentRequestIDMaxLen   = 64

	// 倍率下限是主站售价：代理低于主站卖，会直接和主站抢客户。上限只防误填。
	agentMarkupMin = 1
	agentMarkupMax = 10
)

var (
	ErrAgentNotFound              = infraerrors.NotFound("AGENT_NOT_FOUND", "agent not found")
	ErrAgentAlreadyExists         = infraerrors.Conflict("AGENT_ALREADY_EXISTS", "user is already an agent")
	ErrAgentDomainTaken           = infraerrors.Conflict("AGENT_DOMAIN_TAKEN", "domain is already used by another agent")
	ErrAgentDomainInvalid         = infraerrors.BadRequest("AGENT_DOMAIN_INVALID", "invalid agent domain")
	ErrAgentDomainPortUnsupported = infraerrors.BadRequest("AGENT_DOMAIN_PORT_UNSUPPORTED", "a self-service domain cannot include a port")
	ErrAgentStatusInvalid         = infraerrors.BadRequest("AGENT_STATUS_INVALID", "invalid agent status")
	ErrAgentCostRateInvalid       = infraerrors.BadRequest("AGENT_COST_RATE_INVALID", "cost rate must be greater than 0 and at most 1")
	ErrAgentMarkupInvalid         = infraerrors.BadRequest("AGENT_MARKUP_INVALID", "markup must be between 1 and 10")
	ErrAgentDisabled              = infraerrors.Forbidden("AGENT_DISABLED", "this agent has been disabled")
	ErrAgentDomainNotPending      = infraerrors.Conflict("AGENT_DOMAIN_NOT_PENDING", "the domain to verify has changed, please try again")
	ErrAgentDomainTargetInvalid   = infraerrors.BadRequest("AGENT_DOMAIN_TARGET_INVALID", "the DNS target must be an IP address or a domain name")
	ErrAgentDNSUnavailable        = infraerrors.ServiceUnavailable("AGENT_DNS_UNAVAILABLE", "DNS lookup failed, please try again later")
	ErrAgentSiteNameInvalid       = infraerrors.BadRequest("AGENT_SITE_NAME_INVALID", "site name must be at most 50 characters")
	ErrAgentSiteNameRequired      = infraerrors.BadRequest("AGENT_SITE_NAME_REQUIRED", "a site name is required to use your own branding")
	ErrAgentSiteLogoInvalid       = infraerrors.BadRequest("AGENT_SITE_LOGO_INVALID", "logo must be a PNG, JPG, GIF, WebP, SVG or ICO image of at most 100 KB")
	ErrAgentAnnouncementInvalid   = infraerrors.BadRequest("AGENT_ANNOUNCEMENT_INVALID", "announcement needs a title of at most 100 characters and a body of at most 5000 characters")
	ErrAgentContactInfoInvalid    = infraerrors.BadRequest("AGENT_CONTACT_INFO_INVALID", "contact info must be a single line of at most 200 characters")
	ErrAgentDocURLInvalid         = infraerrors.BadRequest("AGENT_DOC_URL_INVALID", "the documentation link must be an http(s) URL of at most 500 characters")
	ErrAgentBrandReviewStale      = infraerrors.Conflict("AGENT_BRAND_REVIEW_STALE", "this submission has been changed or already reviewed")
	ErrAgentRejectReasonInvalid   = infraerrors.BadRequest("AGENT_REJECT_REASON_INVALID", "a reason of at most 500 characters is required")
	ErrAgentGroupInvalid          = infraerrors.BadRequest("AGENT_GROUP_INVALID", "group does not exist or does not support this setting")
	ErrAgentFreezeDaysInvalid     = infraerrors.BadRequest("AGENT_FREEZE_DAYS_INVALID", "freeze days must be between 0 and 365")
	ErrAgentLedgerKindInvalid     = infraerrors.BadRequest("AGENT_LEDGER_KIND_INVALID", "invalid ledger entry kind")
	ErrAgentLedgerAmountInvalid   = infraerrors.BadRequest("AGENT_LEDGER_AMOUNT_INVALID", "invalid ledger entry amount")
	ErrAgentLedgerNoteInvalid     = infraerrors.BadRequest("AGENT_LEDGER_NOTE_INVALID", "note is required for adjustments and must be at most 500 characters")
	ErrAgentRequestIDInvalid      = infraerrors.BadRequest("AGENT_REQUEST_ID_INVALID", "invalid request id")
	ErrAgentPayoutExceeds         = infraerrors.BadRequest("AGENT_PAYOUT_EXCEEDS_AVAILABLE", "payout exceeds the available amount")
	ErrAgentLedgerDuplicate       = infraerrors.Conflict("AGENT_LEDGER_DUPLICATE", "this ledger entry has already been recorded")
)

// Agent 是代理的身份和当前配置。
type Agent struct {
	UserID          int64     `json:"user_id"`
	Status          string    `json:"status"`
	Domain          string    `json:"domain"`
	FreezeDays      int       `json:"freeze_days"`
	DefaultCostRate float64   `json:"default_cost_rate"`
	Markup          float64   `json:"markup"` // 默认售价倍率
	AffCode         string    `json:"aff_code"`
	CustomerCount   int64     `json:"customer_count"`
	CreatedAt       time.Time `json:"created_at"`
}

// AgentTotals 是一段时间内的销售汇总，含按量用量和订阅套餐，金额单位为平台额度。
// 退款的套餐从卖出那天的数字里扣掉。
type AgentTotals struct {
	Requests   int64   `json:"requests"` // 只统计按量计费的请求
	Revenue    float64 `json:"revenue"`
	Cost       float64 `json:"cost"`
	Profit     float64 `json:"profit"`
	PlanProfit float64 `json:"plan_profit"` // Profit 里来自套餐的部分
}

type AgentDailyPoint struct {
	Date string `json:"date"`
	AgentTotals
}

// AgentBalance 是代理账本的余额构成：Credited + Adjusted - PaidOut = Available + Frozen。
type AgentBalance struct {
	Credited  float64 `json:"credited"`  // 累计已入账毛利（已扣退款冲回）
	Adjusted  float64 `json:"adjusted"`  // 人工调整合计
	Available float64 `json:"available"` // 过了冻结期、可以结算
	Frozen    float64 `json:"frozen"`    // 仍在冻结期
	PaidOut   float64 `json:"paid_out"`  // 已结算
}

// AgentCashRate 把平台额度折算成客户实际付的钱。
type AgentCashRate struct {
	Currency  string  `json:"currency"`
	PerCredit float64 `json:"per_credit"`
}

type AgentOverview struct {
	Agent
	Today    AgentTotals       `json:"today"`
	Month    AgentTotals       `json:"month"`
	Total    AgentTotals       `json:"total"`
	Trend    []AgentDailyPoint `json:"trend"`
	Balance  AgentBalance      `json:"balance"`
	CashRate *AgentCashRate    `json:"cash_rate"`
}

// AgentGroupPrice 是某个分组对代理的价格。CostRate 和 Markup 是当前生效的进货折扣和售价倍率。
type AgentGroupPrice struct {
	GroupID        int64    `json:"group_id"`
	Name           string   `json:"name"`
	Platform       string   `json:"platform"`
	RateMultiplier float64  `json:"rate_multiplier"`
	CostRate       float64  `json:"cost_rate"`
	Markup         float64  `json:"markup"`
	CustomMarkup   *float64 `json:"custom_markup"`
}

// AgentPlanPrice 是在售的订阅套餐或月卡，代理赚 Price × (1 - CostRate)，币种同套餐标价。
type AgentPlanPrice struct {
	PlanID       int64   `json:"plan_id"`
	PlanType     string  `json:"plan_type"`
	Name         string  `json:"name"`
	GroupName    string  `json:"group_name"`
	Price        float64 `json:"price"`
	Currency     string  `json:"currency"`
	ValidityDays int     `json:"validity_days"`
	ValidityUnit string  `json:"validity_unit"`
	CostRate     float64 `json:"cost_rate"`
}

// AgentGroupStats 只给管理后台用，包含主站真实成本。
type AgentGroupStats struct {
	AgentGroupPrice
	Subscription   bool     `json:"subscription"` // 套餐分组：销售额来自套餐订单，不叠加代理倍率
	CustomCostRate *float64 `json:"custom_cost_rate"`
	Revenue        float64  `json:"revenue"`
	BaseRevenue    float64  `json:"base_revenue"` // 按主站售价计，不含代理加价
	Cost           float64  `json:"cost"`
	AccountCost    float64  `json:"account_cost"`
}

type AgentCustomer struct {
	UserID   int64     `json:"user_id"`
	Email    string    `json:"email"`
	Username string    `json:"username"`
	JoinedAt time.Time `json:"joined_at"`
	Credited float64   `json:"credited"`
	AgentTotals
}

type AgentLedgerEntry struct {
	ID            int64     `json:"id"`
	Kind          string    `json:"kind"`
	Amount        float64   `json:"amount"`
	EntryDate     string    `json:"entry_date"`
	CustomerID    *int64    `json:"customer_id"`
	CustomerEmail string    `json:"customer_email"`
	OrderID       *int64    `json:"order_id"` // 套餐订单
	Note          string    `json:"note"`
	CreatedAt     time.Time `json:"created_at"`
}

// AgentAdminSummary 是管理后台代理列表的一行，Recent 为最近 AgentTrendDays 天。
type AgentAdminSummary struct {
	Agent
	Email             string       `json:"email"`
	Username          string       `json:"username"`
	Total             AgentTotals  `json:"total"`
	Recent            AgentTotals  `json:"recent"`
	RecentAccountCost float64      `json:"recent_account_cost"`
	Balance           AgentBalance `json:"balance"`
}

type AgentCreateInput struct {
	UserID     int64
	Domain     string
	FreezeDays int
	CostRate   float64
}

// AgentUpdateInput 中为 nil 的字段保持不变。
type AgentUpdateInput struct {
	Status     *string
	Domain     *string
	FreezeDays *int
}

type AgentLedgerInput struct {
	AgentID   int64
	Kind      string
	Amount    float64 // 有符号：结算为负，调整可正可负
	Note      string
	RequestID string
	EntryDate time.Time
}

// AgentSettleResult 描述一次汇总入账。Ran 为 false 表示其他实例正在执行。
type AgentSettleResult struct {
	Ran           bool
	UsageRows     int64
	LedgerEntries int64
}

type AgentRepository interface {
	AgentMarkupReader
	agentSiteReader

	// Settle 在一个事务里重算近期小时汇总、登记新的套餐订单，并把应结毛利与已入账毛利的差额记入账本。
	// creditRate 是客户每实付 1 元折合的平台额度，用来把套餐金额换算成账本单位。
	Settle(ctx context.Context, today time.Time, creditRate float64) (AgentSettleResult, error)

	Get(ctx context.Context, userID int64) (*Agent, error)
	Exists(ctx context.Context, userID int64) (bool, error)
	IsActive(ctx context.Context, userID int64) (bool, error)
	FindActiveByDomain(ctx context.Context, domain string) (int64, error)
	IsInvitedByAgent(ctx context.Context, customerID int64) (bool, error)

	Create(ctx context.Context, input AgentCreateInput) error
	Update(ctx context.Context, userID int64, input AgentUpdateInput) error
	SetCostRate(ctx context.Context, userID int64, groupID *int64, costRate *float64) error
	SetMarkup(ctx context.Context, userID int64, groupID *int64, markup *float64) error

	DomainBinding(ctx context.Context, userID int64) (AgentDomainBinding, error)
	DomainInUse(ctx context.Context, domain string) (bool, error)
	SetPendingDomain(ctx context.Context, userID int64, domain, newToken string) error
	// ActivateDomain 让通过验证的待绑定域名生效；待绑定域名已经不是 domain 时返回 ErrAgentDomainNotPending。
	ActivateDomain(ctx context.Context, userID int64, domain string) error

	// Brand 返回已生效的品牌，代理还没有时返回零值。
	Brand(ctx context.Context, userID int64) (AgentBrand, error)
	// SetBrand 让品牌立即生效，并丢弃还没审核的提交。
	SetBrand(ctx context.Context, userID int64, brand AgentBrand) error
	// BrandSubmission 返回待审核或被驳回的提交，没有时返回 nil。
	BrandSubmission(ctx context.Context, userID int64) (*AgentBrandSubmission, error)
	// SubmitBrand 提交审核，覆盖上一份提交并换新编号。
	SubmitBrand(ctx context.Context, userID int64, brand AgentBrand) error
	ListBrandReviews(ctx context.Context) ([]AgentBrandReview, error)
	// ApproveBrand 和 RejectBrand 在提交已被替换或处理过时返回 ErrAgentBrandReviewStale。
	ApproveBrand(ctx context.Context, submissionID int64) error
	RejectBrand(ctx context.Context, submissionID int64, reason string) error
	// SiteAnnouncement 返回代理当前的公告和 userID 的已读状态，没有公告时返回 nil。
	SiteAnnouncement(ctx context.Context, agentID, userID int64) (*UserAnnouncement, error)
	// MarkSiteAnnouncementRead 在公告已经换成新版本时返回 ErrAnnouncementNotFound。
	MarkSiteAnnouncementRead(ctx context.Context, agentID, userID, announcementID int64) error

	Totals(ctx context.Context, userID int64, since time.Time) (AgentTotals, error)
	DailyTotals(ctx context.Context, userID int64, since time.Time, tz string) ([]AgentDailyPoint, error)
	Balance(ctx context.Context, userID int64, today time.Time) (AgentBalance, error)
	CashRates(ctx context.Context, userID int64) ([]AgentCashRate, error)
	ListPublicGroupPrices(ctx context.Context, userID int64) ([]AgentGroupPrice, error)
	ListPlanPrices(ctx context.Context, userID int64) ([]AgentPlanPrice, error)
	ListCustomers(ctx context.Context, userID int64, page, pageSize int) ([]AgentCustomer, int64, error)
	ListLedger(ctx context.Context, userID int64, page, pageSize int) ([]AgentLedgerEntry, int64, error)

	ListAdminSummaries(ctx context.Context, today, recentSince time.Time) ([]AgentAdminSummary, error)
	ListGroupStats(ctx context.Context, userID int64, since time.Time) ([]AgentGroupStats, error)
	// AddLedgerEntry 追加结算或调整。结算不能超过可结算金额；转平台余额时在同一事务里加余额。
	AddLedgerEntry(ctx context.Context, input AgentLedgerInput) error
}
