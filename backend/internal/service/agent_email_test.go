//go:build unit

package service

import (
	"context"
	"errors"
	"mime"
	"net/mail"
	"strings"
	"testing"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/stretchr/testify/require"
)

const (
	agentEmailCustomer      = int64(11) // 代理站有品牌
	agentEmailPlainCustomer = int64(12) // 代理只绑了域名，没填站名
	agentEmailMainUser      = int64(13)
	agentEmailBrokenUser    = int64(14) // 查询归属时数据库出错
)

type agentEmailRepoStub struct{ AgentRepository }

func (agentEmailRepoStub) ListSites(context.Context) (map[string]AgentSite, error) {
	return map[string]AgentSite{
		"shop.example.com":  {AgentID: 7, Domain: "shop.example.com", SiteName: "代理<站>"},
		"plain.example.com": {AgentID: 8, Domain: "plain.example.com"},
	}, nil
}

func (agentEmailRepoStub) CustomerSite(_ context.Context, customerID int64) (*AgentSite, error) {
	switch customerID {
	case agentEmailCustomer:
		return &AgentSite{AgentID: 7, Domain: "shop.example.com", SiteName: "代理<站>"}, nil
	case agentEmailPlainCustomer:
		return &AgentSite{AgentID: 8, Domain: "plain.example.com"}, nil
	case agentEmailBrokenUser:
		return nil, errors.New("db down")
	}
	return nil, nil
}

type agentEmailFixture struct {
	smtp         *notificationEmailTestSMTPServer
	settings     *notificationEmailMemorySettingRepo
	email        *EmailService
	notification *NotificationEmailService
}

func newAgentEmailFixture(t *testing.T) *agentEmailFixture {
	t.Helper()
	f := &agentEmailFixture{smtp: startNotificationEmailTestSMTPServer(t), settings: newNotificationEmailMemorySettingRepo()}
	values := f.smtp.settings()
	values[SettingKeySMTPFromName] = "Main Mailer"
	values[SettingKeySiteName] = "Main Site"
	values[SettingKeyAPIBaseURL] = "https://main.example.com"
	require.NoError(t, f.settings.SetMultiple(context.Background(), values))
	f.email = NewEmailService(f.settings, &emailCacheStub{})
	f.email.agentSites = &agentSiteResolver{reader: agentEmailRepoStub{}}
	f.notification = NewNotificationEmailService(f.settings, f.email)
	f.email.SetNotificationEmailService(f.notification)
	return f
}

// last 返回最近一封邮件的发件人名称、主题和正文。
func (f *agentEmailFixture) last(t *testing.T) (from, subject, body string) {
	t.Helper()
	message, err := mail.ReadMessage(strings.NewReader(f.smtp.lastMessage()))
	require.NoError(t, err)
	address, err := message.Header.AddressList("From")
	require.NoError(t, err)
	require.Equal(t, "noreply@example.com", address[0].Address, "发件邮箱始终是主站的")
	subject, err = new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	require.NoError(t, err)
	return address[0].Name, subject, f.smtp.lastMessageBody(t)
}

func TestAgentEmail_BalanceLowUsesCustomersSite(t *testing.T) {
	for _, tt := range []struct {
		name           string
		userID         int64
		from, siteName string
		link           string
	}{
		{"代理的客户", agentEmailCustomer, "代理<站>", "代理&lt;站&gt;", "https://shop.example.com/purchase"},
		{"代理没填站名，只换链接", agentEmailPlainCustomer, "Main Mailer", "Main Site", "https://plain.example.com/purchase"},
		{"主站用户", agentEmailMainUser, "Main Mailer", "Main Site", "https://main.example.com/pay"},
		{"查询归属失败按主站发", agentEmailBrokenUser, "Main Mailer", "Main Site", "https://main.example.com/pay"},
	} {
		for _, templated := range []bool{true, false} {
			t.Run(tt.name, func(t *testing.T) {
				f := newAgentEmailFixture(t)
				svc := NewBalanceNotifyService(f.email, f.settings, nil)
				if templated {
					svc.SetNotificationEmailService(f.notification)
				}
				svc.sendBalanceLowEmails(t.Context(), []string{"c@example.com"}, tt.userID, "c", "c@example.com", 1, 5, "https://main.example.com/pay", "1:agent-test")

				from, _, body := f.last(t)
				require.Equal(t, tt.from, from)
				require.Contains(t, body, tt.siteName)
				require.Contains(t, body, tt.link)
				if strings.HasPrefix(tt.link, "https://main.") {
					return
				}
				require.NotContains(t, body, "main.example.com", "充值和退订链接都不能指向主站")
				if templated {
					require.Contains(t, body, strings.TrimSuffix(tt.link, "/purchase")+"/api/v1/settings/email-unsubscribe?token=")
				}
			})
		}
	}
}

func TestAgentEmail_PasswordResetFollowsOwnershipNotHost(t *testing.T) {
	for _, tt := range []struct {
		name, host, site, link string
		userID                 int64
	}{
		{"代理的客户在代理域名上重置", "shop.example.com", "代理<站>", "https://shop.example.com/reset-password", agentEmailCustomer},
		{"代理的客户在主站上重置", "main.example.com", "代理<站>", "https://shop.example.com/reset-password", agentEmailCustomer},
		{"在代理域名上替主站用户重置，凭证不能发到代理域名", "shop.example.com", "Main Site", "https://main.example.com/reset-password", agentEmailMainUser},
		{"在代理域名上替别的代理的客户重置", "shop.example.com", "Main Site", "https://plain.example.com/reset-password", agentEmailPlainCustomer},
		{"查询归属失败用主站链接", "shop.example.com", "Main Site", "https://main.example.com/reset-password", agentEmailBrokenUser},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newAgentEmailFixture(t)
			user := &User{ID: tt.userID, Email: "c@example.com", Status: StatusActive}
			auth := newAuthService(&userRepoStub{user: user, usersByEmail: map[string]*User{user.Email: user}}, map[string]string{
				SettingKeySiteName: "Main Site", SettingKeyEmailVerifyEnabled: "true", SettingKeyPasswordResetEnabled: "true",
			}, nil, nil)
			auth.emailService = f.email
			auth.emailQueueService = &EmailQueueService{emailService: f.email, taskChan: make(chan EmailTask, 1)}

			ctx := WithSignupDomain(context.Background(), tt.host)
			require.NoError(t, auth.RequestPasswordResetAsync(ctx, user.Email, "https://main.example.com/"))
			auth.emailQueueService.processTask(0, <-auth.emailQueueService.taskChan)

			_, subject, body := f.last(t)
			require.Contains(t, subject, tt.site)
			require.Contains(t, body, tt.link+"?email=")
		})
	}
}

func TestAgentEmail_SignupCodeUsesVisitedDomain(t *testing.T) {
	for host, want := range map[string]string{
		"shop.example.com":  "代理<站>",
		"plain.example.com": "Main Site",
		"main.example.com":  "Main Site",
	} {
		f := newAgentEmailFixture(t)
		auth := newAuthService(&userRepoStub{}, map[string]string{
			SettingKeySiteName: "Main Site", SettingKeyRegistrationEnabled: "true",
		}, nil, nil)
		auth.emailService = f.email
		auth.emailQueueService = &EmailQueueService{emailService: f.email, taskChan: make(chan EmailTask, 1)}
		ctx := WithSignupDomain(context.Background(), host)

		_, err := auth.SendVerifyCodeAsync(ctx, "new@example.com")
		require.NoError(t, err)
		auth.emailQueueService.processTask(0, <-auth.emailQueueService.taskChan)
		_, subject, _ := f.last(t)
		require.Contains(t, subject, want, host)

		f.email.notificationEmailService = nil // 模板不可用时走内置邮件
		require.NoError(t, auth.SendVerifyCode(ctx, "new@example.com"))
		_, subject, _ = f.last(t)
		require.Contains(t, subject, want, host)
	}
}

func TestAgentEmail_NotifyVerifyFallbackEscapesSiteName(t *testing.T) {
	f := newAgentEmailFixture(t)
	f.email.notificationEmailService = nil
	users := &UserService{settingRepo: f.settings}
	require.NoError(t, users.sendNotifyVerifyEmail(context.Background(), f.email, agentEmailCustomer, "c@example.com", "123456", "zh"))
	from, subject, body := f.last(t)
	require.Equal(t, "代理<站>", from)
	require.Contains(t, subject, "代理<站>")
	require.Contains(t, body, "代理&lt;站&gt;")
	require.NotContains(t, body, "代理<站>", "站名由代理填写，不能当 HTML 发出去")
}

func TestAgentSite_URLAndPaymentName(t *testing.T) {
	site := &AgentSite{Domain: "main.example.com:8443"}
	require.Equal(t, "https://main.example.com:8443/x", site.url("https://main.example.com/app", "/x"))
	require.Equal(t, "http://main.example.com:8443/x", site.url("http://10.0.0.1:8080", "/x"))
	require.Equal(t, "https://main.example.com:8443/x", site.url("", "/x"))

	for name, want := range map[string]string{
		"小王 AI": "小王 AI", "A&B/C=D": "A B C D", "a-b_c.d·e": "a-b_c.d·e", "🚀 火箭站": "火箭站", "&&&": "",
	} {
		require.Equal(t, want, (&AgentSite{SiteName: name}).paymentName(), name)
	}
}

func TestPaymentSubject_AgentCustomerSeesAgentSiteName(t *testing.T) {
	ctx := context.Background()
	svc := &PaymentService{affiliateService: &AffiliateService{agentRepo: agentEmailRepoStub{}}}
	cfg := &PaymentConfig{ProductNamePrefix: "Main", ProductNameSuffix: "Shop"}
	plan := &dbent.SubscriptionPlan{Name: "月卡", ProductName: "Main 月卡"}

	require.Equal(t, "代理 站 月卡", svc.paymentSubject(ctx, agentEmailCustomer, plan, 0, cfg, nil))
	require.Equal(t, "代理 站 100.00", svc.paymentSubject(ctx, agentEmailCustomer, nil, 100, cfg, nil))
	require.Equal(t, "Main 月卡", plan.ProductName, "不能改到共用的套餐对象")
	for _, userID := range []int64{agentEmailMainUser, agentEmailPlainCustomer, agentEmailBrokenUser} {
		require.Equal(t, "Main Main 月卡 Shop", svc.paymentSubject(ctx, userID, plan, 0, cfg, nil))
	}
	require.Equal(t, "Main Main 月卡 Shop", (&PaymentService{}).paymentSubject(ctx, agentEmailCustomer, plan, 0, cfg, nil))
}
