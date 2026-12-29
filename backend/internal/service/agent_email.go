package service

import (
	"context"
	"net/url"
	"strings"
	"unicode"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"go.uber.org/zap"
)

type emailSiteContextKey struct{}

// withEmailSite 让用 ctx 发出的邮件显示代理站的站名和发件人名称，链接指向代理域名。
func withEmailSite(ctx context.Context, site *AgentSite) context.Context {
	if site == nil {
		return ctx
	}
	return context.WithValue(ctx, emailSiteContextKey{}, site)
}

func emailSiteFromContext(ctx context.Context) *AgentSite {
	site, _ := ctx.Value(emailSiteContextKey{}).(*AgentSite)
	return site
}

// withCustomerSite 按收件客户的归属决定邮件用哪个站的品牌，查询失败时按主站发。
//
// 带链接的邮件只能用这个，不能按访问的域名判断：代理控制着自己域名的 DNS，
// 如果他在自己的域名上替别人点"忘记密码"，重置凭证就会随链接发到他手里。
func (s *EmailService) withCustomerSite(ctx context.Context, userID int64) context.Context {
	if s == nil || userID <= 0 || emailSiteFromContext(ctx) != nil {
		return ctx
	}
	site, err := s.agentSites.ForCustomer(ctx, userID)
	if err != nil {
		logger.L().Warn("agent.customer_site_load_failed", zap.Int64("user_id", userID), zap.Error(err))
	}
	return withEmailSite(ctx, site)
}

// withSignupSite 用于注册验证码：这时还没有用户，只能按访问的域名判断，邮件里也没有链接。
func (s *EmailService) withSignupSite(ctx context.Context) context.Context {
	if s == nil {
		return ctx
	}
	return withEmailSite(ctx, s.agentSites.ForHost(ctx, signupDomainFromContext(ctx)))
}

// emailSiteName 返回邮件里显示的站名。
func emailSiteName(ctx context.Context, settingRepo SettingRepository) string {
	if site := emailSiteFromContext(ctx); site != nil && site.SiteName != "" {
		return site.SiteName
	}
	if settingRepo == nil {
		return defaultSiteName
	}
	name, err := settingRepo.GetValue(ctx, SettingKeySiteName)
	if name = strings.TrimSpace(name); err != nil || name == "" {
		return defaultSiteName
	}
	return name
}

// url 返回代理站上 path 的完整地址，协议跟 mainURL 一致，主站没配置地址时用 https。
func (site *AgentSite) url(mainURL, path string) string {
	scheme := "https"
	if main, err := url.Parse(mainURL); err == nil && main.Scheme == "http" {
		scheme = main.Scheme
	}
	return scheme + "://" + site.Domain + path
}

// paymentName 返回能放进支付商品名的站名：支付宝等渠道不接受 / = & 这类符号。
func (site *AgentSite) paymentName() string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || strings.ContainsRune("-_.·", r) {
			return r
		}
		return ' '
	}, site.SiteName)
	return strings.Join(strings.Fields(name), " ")
}
