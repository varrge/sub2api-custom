package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// RegisterUserRoutes 注册用户相关路由（需要认证）
func RegisterUserRoutes(
	v1 *gin.RouterGroup,
	h *handler.Handlers,
	jwtAuth middleware.JWTAuthMiddleware,
	auditLog middleware.AuditLogMiddleware,
	settingService *service.SettingService,
	panelRateLimiter *middleware.PanelRateLimiter,
	stepUp ...middleware.StepUpAuthMiddleware,
) {
	adminSensitive := adminSensitiveAction(stepUp)
	// 反向代理申请证书前来询问，没有登录态；内网来源不计入限流
	v1.GET("/agent-domains/check", panelRateLimiter.PublicIP(), h.Agent.AllowCertificate)

	authenticated := v1.Group("")
	authenticated.Use(gin.HandlerFunc(jwtAuth))
	authenticated.Use(middleware.BackendModeUserGuard(settingService))
	// 面板全局按用户限流：防止单个账号高频刷接口打爆数据库
	authenticated.Use(panelRateLimiter.Global())
	// 用户管理面变更类操作入审计（含 TOTP 启用/禁用、step-up 验证、密码修改等安全事件）
	authenticated.Use(gin.HandlerFunc(auditLog))
	if h.GroupEvaluation != nil {
		evaluations := authenticated.Group("/group-evaluations", h.GroupEvaluation.Guard, panelRateLimiter.Heavy())
		evaluations.GET("", h.GroupEvaluation.List)
		evaluations.GET("/:group_id", h.GroupEvaluation.Get)
		evaluations.GET("/:group_id/records/:record_id/verify", h.GroupEvaluation.Verify)
	}
	if h.Tutorial != nil {
		authenticated.GET("/tutorial", h.Tutorial.Get)
	}
	if h.Voting != nil {
		authenticated.GET("/voting/polls", h.Voting.List)
		authenticated.GET("/voting/polls/:id", h.Voting.Get)
		authenticated.POST("/voting/polls/:id/votes", panelRateLimiter.Heavy(), h.Voting.Vote)
	}
	{
		// 用户接口
		user := authenticated.Group("/user")
		{
			user.GET("/profile", h.User.GetProfile)
			user.GET("/privileges", h.User.GetPrivileges)
			if h.MCPOAuth != nil {
				user.GET("/mcp/config", h.MCPOAuth.ConnectionConfig)
				user.GET("/mcp/grants", h.MCPOAuth.ListGrants)
				user.DELETE("/mcp/grants/:id", h.MCPOAuth.RevokeGrant)
				user.GET("/mcp/authorize", h.MCPOAuth.Preview)
				user.POST("/mcp/authorize", h.MCPOAuth.Decide)
			}
			user.PUT("/password", adminSensitive, h.User.ChangePassword)
			user.PUT("", h.User.UpdateProfile)
			user.GET("/aff", h.User.GetAffiliate)
			user.POST("/aff/transfer", h.User.TransferAffiliateQuota)
			user.POST("/account-bindings/email/send-code", h.User.SendEmailBindingCode)
			user.POST("/account-bindings/email", adminSensitive, h.User.BindEmailIdentity)
			user.DELETE("/account-bindings/:provider", adminSensitive, h.User.UnbindIdentity)
			user.POST("/auth-identities/bind/start", adminSensitive, h.User.StartIdentityBinding)
			user.GET("/api-keys/:id/usage/daily", panelRateLimiter.Heavy(), h.Usage.GetMyAPIKeyDailyUsage)
			user.GET("/platform-quotas", h.User.GetMyPlatformQuotas)
			user.GET("/shared-credit", h.User.GetSharedCredit)

			// 通知邮箱管理
			notifyEmail := user.Group("/notify-email")
			{
				notifyEmail.POST("/send-code", h.User.SendNotifyEmailCode)
				notifyEmail.POST("/verify", h.User.VerifyNotifyEmail)
				notifyEmail.PUT("/toggle", h.User.ToggleNotifyEmail)
				notifyEmail.DELETE("", h.User.RemoveNotifyEmail)
			}

			// TOTP 双因素认证
			totp := user.Group("/totp")
			{
				totp.GET("/status", h.Totp.GetStatus)
				totp.GET("/verification-method", h.Totp.GetVerificationMethod)
				totp.POST("/send-code", h.Totp.SendVerifyCode)
				totp.POST("/setup", h.Totp.InitiateSetup)
				totp.POST("/enable", h.Totp.Enable)
				totp.POST("/disable", adminSensitive, h.Totp.Disable)
				// 敏感操作二次验证：授予当前会话一段时间的 step-up 权限
				totp.POST("/step-up", h.Totp.StepUp)
			}

			passkeys := user.Group("/passkeys")
			{
				passkeys.GET("", h.Passkey.List)
				passkeys.POST("/register/begin", adminSensitive, h.Passkey.BeginRegistration)
				passkeys.POST("/register/finish", adminSensitive, h.Passkey.FinishRegistration)
				passkeys.PATCH("/:id", h.Passkey.Rename)
				passkeys.DELETE("/:id", adminSensitive, h.Passkey.Delete)
			}
		}

		// API Key管理
		keys := authenticated.Group("/keys")
		{
			keys.GET("", h.APIKey.List)
			keys.GET("/model-access", h.APIKey.ModelAccess)
			keys.PUT("/model-access", h.APIKey.UpdateModelAccess)
			keys.GET("/:id", h.APIKey.GetByID)
			keys.POST("", h.APIKey.Create)
			keys.POST("/model-options", h.APIKey.ModelOptions(h.Gateway, false))
			keys.PUT("/:id", h.APIKey.Update)
			keys.DELETE("/:id", h.APIKey.Delete)
		}

		// 用户可用分组（非管理员接口）
		groups := authenticated.Group("/groups")
		{
			groups.GET("/available", h.APIKey.GetAvailableGroups)
			groups.GET("/rates", h.APIKey.GetUserGroupRates)
			groups.GET("/enterprise-rates", h.APIKey.GetEnterpriseGroupRates)
		}

		// 用户可用渠道（非管理员接口）
		channels := authenticated.Group("/channels")
		{
			channels.GET("/available", h.AvailableChannel.List)
		}

		authenticated.GET("/activities/leaderboard/config", h.ActivityLeaderboard.Config)
		authenticated.GET("/activities/leaderboard", panelRateLimiter.Heavy(), h.ActivityLeaderboard.Get)
		if h.ActivityCampaigns != nil {
			authenticated.GET("/activities/campaigns/:id", h.ActivityCampaigns.Get)
			authenticated.POST("/activities/campaigns/:id/checkin", panelRateLimiter.Heavy(), h.ActivityCampaigns.Checkin)
			authenticated.POST("/activities/campaigns/:id/quiz", panelRateLimiter.Heavy(), h.ActivityCampaigns.Quiz)
			authenticated.POST("/activities/campaigns/:id/rewards/:task/claim", panelRateLimiter.Heavy(), h.ActivityCampaigns.Claim)
			authenticated.POST("/activities/campaigns/:id/treasure/visit", h.ActivityCampaigns.TreasureVisit)
			authenticated.POST("/activities/campaigns/:id/treasure/find", panelRateLimiter.Heavy(), h.ActivityCampaigns.TreasureFind)
		}
		if h.Shake != nil {
			// The sidebar only reads the campaign window under the panel's global limit.
			authenticated.GET("/activities/box/entry", h.Shake.Entry)
			authenticated.GET("/activities/box/bootstrap", panelRateLimiter.Heavy(), h.Shake.Bootstrap)
			authenticated.POST("/activities/box/draws", panelRateLimiter.Heavy(), h.Shake.Draw)
			authenticated.POST("/activities/box/draws/recover", panelRateLimiter.Heavy(), h.Shake.Recover)
		}
		authenticated.GET("/activities/double-festival/leaderboard", panelRateLimiter.Heavy(), h.ActivityLeaderboard.Get)

		// 使用记录（聚合统计属重查询，叠加更严格的按用户限流）
		usage := authenticated.Group("/usage")
		usage.Use(panelRateLimiter.Heavy())
		{
			usage.GET("", h.Usage.List)
			usage.GET("/monthly-export", h.Usage.MonthlyExport)
			usage.GET("/errors", h.Usage.ListErrors)
			usage.GET("/errors/:id", h.Usage.GetErrorDetail)
			usage.GET("/:id", h.Usage.GetByID)
			usage.GET("/stats", h.Usage.Stats)
			// User dashboard endpoints
			usage.GET("/dashboard/stats", h.Usage.DashboardStats)
			usage.GET("/dashboard/trend", h.Usage.DashboardTrend)
			usage.GET("/dashboard/models", h.Usage.DashboardModels)
			usage.GET("/dashboard/snapshot-v2", h.Usage.DashboardSnapshotV2)
			usage.POST("/dashboard/api-keys-usage", h.Usage.DashboardAPIKeysUsage)
		}

		// 二级代理面板（聚合统计属重查询，叠加更严格的按用户限流）
		agent := authenticated.Group("/agent")
		agent.Use(panelRateLimiter.Heavy())
		{
			agent.GET("/overview", h.Agent.GetOverview)
			agent.GET("/prices", h.Agent.ListPrices)
			agent.GET("/plans", h.Agent.ListPlans)
			agent.GET("/customers", h.Agent.ListCustomers)
			agent.GET("/ledger", h.Agent.ListLedger)
			agent.PUT("/markup", h.Agent.SetMarkup)
			agent.GET("/domain", h.Agent.GetDomain)
			agent.PUT("/domain", h.Agent.RequestDomain)
			agent.POST("/domain/check", h.Agent.CheckDomain)
			agent.GET("/brand", h.Agent.GetBrand)
			agent.PUT("/brand", h.Agent.SetBrand)
		}

		// 公告（用户可见）
		announcements := authenticated.Group("/announcements")
		{
			announcements.GET("", h.Announcement.List)
			announcements.POST("/:id/read", h.Announcement.MarkRead)
		}

		registerSupportTicketUserRoutes(authenticated, h, settingService)
		registerInvitationUserRoutes(authenticated, h.Invitation)

		// 卡密兑换
		redeem := authenticated.Group("/redeem")
		{
			redeem.POST("", h.Redeem.Redeem)
			redeem.GET("/history", h.Redeem.GetHistory)
		}

		// 用户订阅
		subscriptions := authenticated.Group("/subscriptions")
		{
			subscriptions.GET("", h.Subscription.List)
			subscriptions.GET("/active", h.Subscription.GetActive)
			subscriptions.GET("/progress", h.Subscription.GetProgress)
			subscriptions.GET("/summary", h.Subscription.GetSummary)
		}

		// 渠道监控（用户只读）
		monitors := authenticated.Group("/channel-monitors")
		{
			monitors.GET("", h.ChannelMonitor.List)
			monitors.GET("/:id/status", h.ChannelMonitor.GetStatus)
		}

		// V2 passive views require feature on + mode=v2.
		monitorV2 := authenticated.Group("/channel-monitor-v2")
		monitorV2.Use(panelRateLimiter.Heavy())
		monitorV2.Use(channelMonitorModeV2Guard(settingService))
		{
			monitorV2.GET("/dimensions", h.ChannelMonitorV2.Dimensions)
			monitorV2.GET("/snapshot", h.ChannelMonitorV2.Snapshot)
			monitorV2.GET("/models", h.ChannelMonitorV2.Models)
			monitorV2.GET("/matrix", h.ChannelMonitorV2.Matrix)
			monitorV2.GET("/errors", h.ChannelMonitorV2.Errors)
			monitorV2.GET("/users", h.ChannelMonitorV2.Users)
		}
	}
}

func registerSupportTicketUserRoutes(authenticated *gin.RouterGroup, h *handler.Handlers, settingService *service.SettingService) {
	// Native support tickets are opt-in and fail closed on any setting error.
	tickets := authenticated.Group("/tickets")
	tickets.Use(supportTicketFeatureGuard(settingService))
	{
		tickets.GET("", h.SupportTicket.ListUser)
		tickets.POST("", h.SupportTicket.CreateUser)
		tickets.GET("/unread-count", h.SupportTicket.UnreadCountUser)
		tickets.GET("/:id", h.SupportTicket.GetUser)
		tickets.POST("/:id/replies", h.SupportTicket.ReplyUser)
		tickets.POST("/:id/read", h.SupportTicket.MarkReadUser)
		tickets.GET("/:id/attachments/:attachment_id", h.SupportTicket.AttachmentUser)
	}
}

func supportTicketFeatureGuard(settingService *service.SettingService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if settingService != nil && settingService.IsSupportTicketEnabled(c.Request.Context()) {
			c.Next()
			return
		}
		response.ErrorFrom(c, service.ErrSupportTicketFeatureDisabled)
		c.Abort()
	}
}
