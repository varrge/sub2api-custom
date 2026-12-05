//go:build unit

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	middleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type moderationSessionCache struct {
	service.SessionLimitCache
	registered, released []string
}

func (s *moderationSessionCache) RegisterSession(_ context.Context, _ int64, session string, _ int, _ time.Duration) (bool, error) {
	s.registered = append(s.registered, session)
	return true, nil
}
func (s *moderationSessionCache) UnregisterSession(_ context.Context, _ int64, session string) error {
	s.released = append(s.released, session)
	return nil
}

func TestGatewayMessagesDeferredModerationReleasesSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	modSvc, coord := newDeferredModerationTestSuite(t, nil)
	groupID := int64(7)
	group := &service.Group{ID: groupID, Hydrated: true, Platform: service.PlatformAnthropic, Status: service.StatusActive, RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeStandard}
	account := &service.Account{ID: 202, Platform: service.PlatformAnthropic, Type: service.AccountTypeOAuth, Status: service.StatusActive, Schedulable: true, Concurrency: 1, Credentials: map[string]any{"access_token": "test-only"}, Extra: map[string]any{"max_sessions": 1}, AccountGroups: []service.AccountGroup{{AccountID: 202, GroupID: groupID}}}
	sessions := &moderationSessionCache{}
	cfg := &config.Config{RunMode: config.RunModeSimple}
	snapshot := service.NewSchedulerSnapshotService(&fakeSchedulerCache{accounts: []*service.Account{account}}, nil, nil, nil, nil)
	upstream := &stickyWritebackUpstream{}
	gw := service.NewGatewayService(nil, &fakeGroupRepo{group: group}, nil, nil, nil, nil, nil, nil, cfg, snapshot, nil, service.NewBillingService(cfg, nil), nil, nil, nil, upstream, &service.DeferredService{}, nil, sessions, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	billingCache := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(billingCache.Stop)
	h := &GatewayHandler{gatewayService: gw, billingCacheService: billingCache, cfg: cfg, maxAccountSwitches: 1, concurrencyHelper: NewConcurrencyHelper(service.NewConcurrencyService(&fakeConcurrencyCache{}), SSEPingFormatClaude, 0), contentModerationService: modSvc, securityAuditCoordinator: coord}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{"model":"claude-sonnet-4.5","max_tokens":16,"messages":[{"role":"user","content":"risky-secret"}]}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{ID: 11, UserID: 99, GroupID: &groupID, Group: group, User: &service.User{ID: 99, Balance: 100}})
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 99})
	h.Messages(c)
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Empty(t, upstream.seen, "blocked request must never reach model upstream")
	require.Len(t, sessions.registered, 1, "test must exercise the real scheduler registration")
	require.NotEmpty(t, sessions.registered[0])
	require.Equal(t, sessions.registered, sessions.released, "blocked request must immediately release its session slot")
}
