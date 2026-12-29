//go:build unit

package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type agentBrandRepoStub struct {
	agentRepoStub
	sites   map[string]AgentSite
	siteErr error
	loads   int

	live      AgentBrand
	saved     []AgentBrand
	submitted []AgentBrand
	rejected  []string
}

func (r *agentBrandRepoStub) ListSites(context.Context) (map[string]AgentSite, error) {
	r.loads++
	return r.sites, r.siteErr
}

func (r *agentBrandRepoStub) SetBrand(_ context.Context, _ int64, brand AgentBrand) error {
	r.saved = append(r.saved, brand)
	return nil
}

func (r *agentBrandRepoStub) SubmitBrand(_ context.Context, _ int64, brand AgentBrand) error {
	r.submitted = append(r.submitted, brand)
	return nil
}

func (r *agentBrandRepoStub) Brand(context.Context, int64) (AgentBrand, error) { return r.live, nil }

func (r *agentBrandRepoStub) RejectBrand(_ context.Context, _ int64, reason string) error {
	r.rejected = append(r.rejected, reason)
	return nil
}

func agentLogo(imageType string, size int) string {
	return "data:image/" + imageType + ";base64," + base64.StdEncoding.EncodeToString(make([]byte, size))
}

func TestAgentService_SetBrand(t *testing.T) {
	logo := agentLogo("png", 100)
	for _, tt := range []struct {
		name  string
		brand AgentBrand
		want  error
	}{
		{"只填站名", AgentBrand{SiteName: "代理站"}, nil},
		{"站名 50 个字", AgentBrand{SiteName: strings.Repeat("站", 50)}, nil},
		{"站名 51 个字", AgentBrand{SiteName: strings.Repeat("站", 51)}, ErrAgentSiteNameInvalid},
		{"站名带换行", AgentBrand{SiteName: "a\nb"}, ErrAgentSiteNameInvalid},
		{"只有 Logo 没有站名", AgentBrand{SiteLogo: logo}, ErrAgentSiteNameRequired},
		{"只有公告没有站名", AgentBrand{AnnouncementTitle: "t", AnnouncementContent: "c"}, ErrAgentSiteNameRequired},
		{"Logo 正好 100 KB", AgentBrand{SiteName: "s", SiteLogo: agentLogo("webp", 100*1024)}, nil},
		{"Logo 超过 100 KB", AgentBrand{SiteName: "s", SiteLogo: agentLogo("png", 100*1024+1)}, ErrAgentSiteLogoInvalid},
		{"SVG Logo", AgentBrand{SiteName: "s", SiteLogo: agentLogo("svg+xml", 100)}, nil},
		{"Logo 是外部链接", AgentBrand{SiteName: "s", SiteLogo: "https://evil.example.com/a.png"}, ErrAgentSiteLogoInvalid},
		{"Logo 不是图片", AgentBrand{SiteName: "s", SiteLogo: "data:text/html;base64,PGI+"}, ErrAgentSiteLogoInvalid},
		{"Logo 内容不是 base64", AgentBrand{SiteName: "s", SiteLogo: `data:image/png;base64,"><script>`}, ErrAgentSiteLogoInvalid},
		{"Logo 是空文件", AgentBrand{SiteName: "s", SiteLogo: agentLogo("png", 0)}, ErrAgentSiteLogoInvalid},
		{"联系方式和文档", AgentBrand{SiteName: "s", ContactInfo: "微信 abc", DocURL: "https://docs.example.com/a?b=1"}, nil},
		{"只有联系方式没有站名", AgentBrand{ContactInfo: "微信 abc"}, ErrAgentSiteNameRequired},
		{"联系方式过长", AgentBrand{SiteName: "s", ContactInfo: strings.Repeat("字", 201)}, ErrAgentContactInfoInvalid},
		{"联系方式带换行", AgentBrand{SiteName: "s", ContactInfo: "a\nb"}, ErrAgentContactInfoInvalid},
		{"文档链接不是网址", AgentBrand{SiteName: "s", DocURL: "docs"}, ErrAgentDocURLInvalid},
		{"文档链接是脚本", AgentBrand{SiteName: "s", DocURL: "javascript:alert(1)"}, ErrAgentDocURLInvalid},
		{"文档链接过长", AgentBrand{SiteName: "s", DocURL: "https://a.com/" + strings.Repeat("a", 500)}, ErrAgentDocURLInvalid},
		{"公告只有标题", AgentBrand{SiteName: "s", AnnouncementTitle: "t"}, ErrAgentAnnouncementInvalid},
		{"公告只有内容", AgentBrand{SiteName: "s", AnnouncementContent: "c"}, ErrAgentAnnouncementInvalid},
		{"公告标题过长", AgentBrand{SiteName: "s", AnnouncementTitle: strings.Repeat("题", 101), AnnouncementContent: "c"}, ErrAgentAnnouncementInvalid},
		{"公告内容过长", AgentBrand{SiteName: "s", AnnouncementTitle: "t", AnnouncementContent: strings.Repeat("字", 5001)}, ErrAgentAnnouncementInvalid},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &agentBrandRepoStub{agentRepoStub: agentRepoStub{agentID: 7, active: true}}
			err := NewAgentService(repo, nil, nil).SetBrand(context.Background(), 7, tt.brand)
			if tt.want != nil {
				require.ErrorIs(t, err, tt.want)
				require.Empty(t, repo.submitted)
				return
			}
			require.NoError(t, err)
			require.Equal(t, []AgentBrand{tt.brand}, repo.submitted)
			require.Empty(t, repo.saved, "没审核不能生效")
		})
	}

	repo := &agentBrandRepoStub{agentRepoStub: agentRepoStub{agentID: 7, active: true}}
	svc := NewAgentService(repo, nil, nil)
	require.NoError(t, svc.SetBrand(context.Background(), 7, AgentBrand{SiteName: " 站 ", AnnouncementTitle: " t ", AnnouncementContent: "\nc\n", ContactInfo: " q ", DocURL: " https://d.com "}))
	repo.live = AgentBrand{SiteName: "站", AnnouncementTitle: "t", AnnouncementContent: "c", ContactInfo: "q", DocURL: "https://d.com"}
	require.Equal(t, []AgentBrand{repo.live}, repo.submitted)

	require.NoError(t, svc.SetBrand(context.Background(), 7, repo.live), "改回已生效的内容等于撤回提交")
	require.NoError(t, svc.SetBrand(context.Background(), 7, AgentBrand{}), "跟随主站不用审核")
	require.Equal(t, []AgentBrand{repo.live, {}}, repo.saved)
	require.Len(t, repo.submitted, 1)

	require.ErrorIs(t, svc.SetBrand(context.Background(), 8, AgentBrand{SiteName: "s"}), ErrAgentRequired)
	repo.active = false
	require.ErrorIs(t, svc.SetBrand(context.Background(), 7, AgentBrand{SiteName: "s"}), ErrAgentDisabled)
	require.ErrorIs(t, svc.SetBrand(context.Background(), 7, AgentBrand{}), ErrAgentDisabled)
	require.Len(t, repo.submitted, 1)
	require.Len(t, repo.saved, 2)
}

func TestAgentService_RejectBrandNeedsReason(t *testing.T) {
	repo := &agentBrandRepoStub{}
	svc := NewAgentService(repo, nil, nil)
	for _, reason := range []string{"", " \n", strings.Repeat("字", 501)} {
		require.ErrorIs(t, svc.AdminRejectBrand(context.Background(), 1, reason), ErrAgentRejectReasonInvalid)
	}
	require.NoError(t, svc.AdminRejectBrand(context.Background(), 1, " 站名冒充主站 "))
	require.Equal(t, []string{"站名冒充主站"}, repo.rejected)
}

func TestAgentSiteResolver_CachesAndSurvivesFailures(t *testing.T) {
	ctx := context.Background()
	repo := &agentBrandRepoStub{sites: map[string]AgentSite{"shop.example.com": {AgentID: 7}, "main.example.com:8443": {AgentID: 8}}}
	r := &agentSiteResolver{reader: repo}
	for host, want := range map[string]int64{
		"shop.example.com": 7, "SHOP.example.com:443": 7, "main.example.com:8443": 8,
		"main.example.com": 0, "evil.example.com": 0, "": 0,
	} {
		site := r.ForHost(ctx, host)
		if want == 0 {
			require.Nil(t, site, host)
			continue
		}
		require.NotNil(t, site, host)
		require.Equal(t, want, site.AgentID, host)
	}
	require.Equal(t, 1, repo.loads, "不管访问什么域名，缓存期内只查一次库")

	repo.siteErr = errors.New("db down")
	r.expiresAt = time.Time{}
	require.NotNil(t, r.ForHost(ctx, "shop.example.com"), "数据库出错时沿用上一次的结果")
	r.ForHost(ctx, "shop.example.com")
	require.Equal(t, 2, repo.loads, "出错后也要等下一轮，不能每次打开页面都重试")
	require.Nil(t, (*agentSiteResolver)(nil).ForHost(ctx, "shop.example.com"))
}

func TestSettingService_AgentDomainShowsAgentBrand(t *testing.T) {
	ctx := context.Background()
	settingRepo := &settingRepoStub{values: map[string]string{
		SettingKeySiteName:        "Main Site",
		SettingKeySiteLogo:        "data:image/png;base64,bWFpbg==",
		SettingKeySiteSubtitle:    "Main subtitle",
		SettingKeyHomeContent:     "<h1>Main home</h1>",
		SettingKeyAPIBaseURL:      "https://main.example.com",
		SettingKeyCustomEndpoints: `[{"name":"backup","endpoint":"https://backup.main.example.com"}]`,
		SettingKeyContactInfo:     "main wechat",
		SettingKeyDocURL:          "https://docs.main.example.com",
		SettingKeySidebarGroups:   `{"groups":[{"id":"shop","label":"Main sidebar","visibility":"user","items":["/keys"]}]}`,
		SettingKeyCustomMenuItems: `[{"id":"a","label":"Main shop","url":"https://shop.main.example.com","visibility":"user"}]`,

		SettingKeyPurchaseSubscriptionEnabled: "true",
		SettingKeyPurchaseSubscriptionURL:     "https://buy.main.example.com",
		SettingKeyBalanceLowNotifyRechargeURL: "https://main.example.com/pay",
	}}
	settings := NewSettingService(settingRepo, &config.Config{})
	NewAgentService(&agentBrandRepoStub{sites: map[string]AgentSite{
		"shop.example.com":  {AgentID: 7, SiteName: "代理站", SiteLogo: "data:image/png;base64,c2hvcA==", ContactInfo: "agent wechat", DocURL: "https://docs.shop.example.com"},
		"bare.example.com":  {AgentID: 9, SiteName: "只有站名"},
		"plain.example.com": {AgentID: 8},
	}}, nil, settings)

	type view struct{ name, logo, subtitle, home, api, endpoints, contact, doc, menu, buy, recharge string }
	mainLogo := settingRepo.values[SettingKeySiteLogo]
	mainMenu := settingRepo.values[SettingKeyCustomMenuItems]
	for host, want := range map[string]view{
		"main.example.com": {"Main Site", mainLogo, "Main subtitle", "<h1>Main home</h1>", "https://main.example.com", settingRepo.values[SettingKeyCustomEndpoints],
			"main wechat", "https://docs.main.example.com", mainMenu, "https://buy.main.example.com", "https://main.example.com/pay"},
		"plain.example.com": {"Main Site", mainLogo, "Main subtitle", "<h1>Main home</h1>", "", "",
			"main wechat", "https://docs.main.example.com", mainMenu, "https://buy.main.example.com", "https://main.example.com/pay"},
		"shop.example.com": {name: "代理站", logo: "data:image/png;base64,c2hvcA==", contact: "agent wechat", doc: "https://docs.shop.example.com"},
		"bare.example.com": {name: "只有站名"},
	} {
		public, err := settings.GetPublicSettings(ctx)
		require.NoError(t, err)
		settings.ApplyHostSettings(ctx, host, public)
		require.Equal(t, want, view{public.SiteName, public.SiteLogo, public.SiteSubtitle, public.HomeContent, public.APIBaseURL, public.CustomEndpoints,
			public.ContactInfo, public.DocURL, public.CustomMenuItems, public.PurchaseSubscriptionURL, public.BalanceLowNotifyRechargeURL}, host)
		require.Equal(t, want.buy != "", public.PurchaseSubscriptionEnabled, host)
		require.Equal(t, want.buy != "", len(public.SidebarGroups.Groups) > 0, host)
		require.Equal(t, want.buy == "", settings.IsBrandedHost(ctx, host), host)

		injected, err := settings.GetHostSettingsForInjection(ctx, host)
		require.NoError(t, err)
		if host == "main.example.com" {
			require.Nil(t, injected, "主站继续用原来的页面缓存")
			continue
		}
		payload, err := json.Marshal(injected)
		require.NoError(t, err)
		require.NotContains(t, string(payload), `"api_base_url":"https`, "页面源码里也不能带主站接口地址")
		require.NotContains(t, string(payload), "backup.main.example.com")
		if want.name != "Main Site" {
			require.NotContains(t, string(payload), "main.example.com", "有品牌的代理站源码里不能有任何主站链接")
			require.NotContains(t, string(payload), "main wechat")
			require.NotContains(t, string(payload), "Main sidebar")
		}
		require.Equal(t, want.name, injected.(*PublicSettingsInjectionPayload).SiteName, host)
	}
}
