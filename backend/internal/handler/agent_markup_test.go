//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const (
	pricedCustomerID = int64(11)
	pricedGroupID    = int64(7)
)

type agentPricingRepoStub struct {
	service.AgentRepository
}

func (agentPricingRepoStub) CustomerMarkups(_ context.Context, customerID int64) (service.AgentMarkups, error) {
	if customerID != pricedCustomerID {
		return service.AgentMarkups{}, nil
	}
	return service.AgentMarkups{Default: 1.2, Groups: map[int64]float64{pricedGroupID: 2}}, nil
}

func (agentPricingRepoStub) DomainMarkups(_ context.Context, domain string) (service.AgentMarkups, error) {
	if domain != "agent.example.com" {
		return service.AgentMarkups{}, nil
	}
	return service.AgentMarkups{Default: 1.5}, nil
}

func (agentPricingRepoStub) DomainInUse(_ context.Context, domain string) (bool, error) {
	return domain == "agent.example.com", nil
}

func (agentPricingRepoStub) ListSites(context.Context) (map[string]service.AgentSite, error) {
	return map[string]service.AgentSite{"agent.example.com": {AgentID: 1, SiteName: "代理站"}}, nil
}

func newAgentPricedKeys() *service.APIKeyService {
	keys := &service.APIKeyService{}
	service.ProvideAgentService(agentPricingRepoStub{}, nil, nil,
		&service.GatewayService{}, &service.OpenAIGatewayService{}, &service.BatchImagePublicService{}, keys, &service.EmailService{})
	return keys
}

func TestCustomerViews_ShowAgentPrice(t *testing.T) {
	ctx := context.Background()
	keys := newAgentPricedKeys()
	group := &service.Group{ID: pricedGroupID, RateMultiplier: 0.75}
	key := &service.APIKey{ID: 1, UserID: pricedCustomerID, Group: group}

	require.Equal(t, 1.5, customerAPIKey(ctx, keys, key).Group.RateMultiplier)
	log := customerUsageLog(ctx, keys, &service.UsageLog{UserID: pricedCustomerID, Group: group, APIKey: key})
	require.Equal(t, 1.5, log.Group.RateMultiplier)
	require.Equal(t, 1.5, log.APIKey.Group.RateMultiplier, "嵌套的 Key 里也不能露出主站价")
	require.Equal(t, 0.75, group.RateMultiplier, "不能改动共享的分组")
	require.Same(t, group, key.Group)

	require.Equal(t, 0.75, customerAPIKey(ctx, keys, &service.APIKey{UserID: 12, Group: group}).Group.RateMultiplier)
	require.Nil(t, customerAPIKey(ctx, keys, nil))
	require.Nil(t, customerUsageLog(ctx, keys, nil))
	require.Nil(t, customerUsageLog(ctx, keys, &service.UsageLog{UserID: pricedCustomerID}).APIKey)
}

func TestKeyBillingInfo_ShowsAgentPrice(t *testing.T) {
	groupID := pricedGroupID
	userRate := 0.5
	key := &service.APIKey{UserID: pricedCustomerID, GroupID: &groupID, Group: &service.Group{ID: groupID, RateMultiplier: 0.75}}
	c, w := newKeyBillingContext(key)
	h := newKeyBillingHandler(&keyBillingUserGroupRateRepo{rate: &userRate})
	h.apiKeyService = newAgentPricedKeys()
	h.KeyBillingInfo(c)

	require.Equal(t, http.StatusOK, w.Code)
	var got keyBillingInfoResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	require.Equal(t, 1.5, got.GroupRateMultiplier)
	require.Equal(t, 1.0, *got.UserRateMultiplier)
	require.Equal(t, 1.0, got.EffectiveRateMultiplier)
	require.Equal(t, 0.75, key.Group.RateMultiplier)
}

type plazaChannelRepoStub struct{ service.ChannelRepository }

// 没有模型的分组不会出现在模型广场，所以两个分组都要挂一个渠道。
func (plazaChannelRepoStub) ListAll(context.Context) ([]service.Channel, error) {
	price := 3e-6
	return []service.Channel{{
		ID: 1, Name: "channel", Status: service.StatusActive, GroupIDs: []int64{pricedGroupID, 9},
		ModelPricing: []service.ChannelModelPricing{{
			Platform: service.PlatformAnthropic, Models: []string{"claude-sonnet"},
			BillingMode: service.BillingModeToken, InputPrice: &price, OutputPrice: &price,
		}},
	}}, nil
}

type plazaGroupRepoStub struct{ service.GroupRepository }

func (plazaGroupRepoStub) ListActive(context.Context) ([]service.Group, error) {
	return []service.Group{
		{ID: pricedGroupID, Name: "standard", Platform: service.PlatformAnthropic, RateMultiplier: 0.8, ImageRateMultiplier: 2},
		{ID: 9, Name: "plan", Platform: service.PlatformAnthropic, RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeSubscription},
	}, nil
}

type agentSiteSettingRepoStub struct{ service.SettingRepository }

func (agentSiteSettingRepoStub) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{
		service.SettingKeyModelPlazaEnabled: "true",
		service.SettingKeyAPIBaseURL:        "https://main.example.com",
		service.SettingKeyCustomEndpoints:   `[{"name":"backup","endpoint":"https://backup.main.example.com","description":""}]`,
	}, nil
}

func TestPublicSettings_AgentDomainHidesMainSite(t *testing.T) {
	gin.SetMode(gin.TestMode)
	settings := service.NewSettingService(agentSiteSettingRepoStub{}, &config.Config{})
	service.NewAgentService(agentPricingRepoStub{}, nil, settings)
	h := NewSettingHandler(settings, "test")
	for host, visible := range map[string]bool{"Agent.example.com": false, "main.example.com": true} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "http://"+host+"/api/v1/settings/public", nil)
		h.GetPublicSettings(c)
		require.Equal(t, http.StatusOK, w.Code)
		var got struct {
			Data dto.PublicSettings `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		require.Equal(t, visible, got.Data.APIBaseURL != "", host)
		require.Equal(t, visible, len(got.Data.CustomEndpoints) > 0, host)
		require.Equal(t, visible, got.Data.SiteName != "代理站", host)
	}
}

func TestModelPlaza_VisitorSeesPriceOfTheSite(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewModelPlazaHandler(
		service.NewModelPlazaService(plazaChannelRepoStub{}, plazaGroupRepoStub{}, nil, nil, nil),
		newAgentPricedKeys(),
		service.NewSettingService(agentSiteSettingRepoStub{}, &config.Config{}),
	)
	for host, want := range map[string][]float64{
		"agent.example.com": {1.2, 3, 1},
		"main.example.com":  {0.8, 2, 1},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "http://"+host+"/api/v1/model-plaza", nil)
		h.Get(c)
		require.Equal(t, http.StatusOK, w.Code)
		var got struct {
			Data modelPlazaResponse `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		rates := map[int64]modelPlazaGroup{}
		for _, g := range got.Data.Groups {
			rates[g.ID] = g
		}
		require.Equal(t, want, []float64{rates[pricedGroupID].RateMultiplier, rates[pricedGroupID].ImageRateMultiplier, rates[9].RateMultiplier}, host)
	}
}

func TestAgentHandler_AllowCertificate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewAgentHandler(service.NewAgentService(agentPricingRepoStub{}, nil, nil))
	for domain, want := range map[string]int{
		"agent.example.com": http.StatusOK, "evil.example.com": http.StatusNotFound, "": http.StatusNotFound,
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/agent-domains/check?domain="+domain, nil)
		h.AllowCertificate(c)
		require.Equal(t, want, w.Code, domain)
	}
}
