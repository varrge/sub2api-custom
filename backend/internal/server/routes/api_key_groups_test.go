package routes

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type routingProbe struct {
	seen        []int64
	models      []string
	available   map[int64]bool
	globalErr   error
	groupErrors map[int64]error
	probe       func(*service.APIKey, service.APIKeyGroupRequest) (bool, bool, error)
}

func (p *routingProbe) ProbeAPIKeyGroup(_ context.Context, k *service.APIKey, req service.APIKeyGroupRequest, _ *gin.Context, _ []byte) (bool, bool, error) {
	p.seen = append(p.seen, *k.GroupID)
	p.models = append(p.models, req.Model)
	if p.probe != nil {
		return p.probe(k, req)
	}
	if p.globalErr != nil {
		return false, true, p.globalErr
	}
	return p.available[*k.GroupID], false, p.groupErrors[*k.GroupID]
}

type routingSubscriptions struct {
	errors map[int64]error
	debt   error
}

func (s *routingSubscriptions) CheckAccountDebt(context.Context, int64) error { return s.debt }
func (s *routingSubscriptions) GetActiveSubscription(_ context.Context, user, group int64) (*service.UserSubscription, error) {
	if err := s.errors[group]; err != nil {
		return nil, err
	}
	return &service.UserSubscription{UserID: user, GroupID: group, ExpiresAt: time.Now().Add(time.Hour)}, nil
}
func (s *routingSubscriptions) ValidateAndCheckLimits(*service.UserSubscription, *service.Group) (bool, error) {
	return false, nil
}
func (s *routingSubscriptions) EnsureWindowMaintenance(_ context.Context, su *service.UserSubscription) (*service.UserSubscription, error) {
	return su, nil
}

type routingKeys struct {
	key       *service.APIKey
	available []service.Group
}

func (r *routingKeys) GetByKey(context.Context, string) (*service.APIKey, error) { return r.key, nil }
func (r *routingKeys) GetAvailableGroups(context.Context, int64) ([]service.Group, error) {
	return r.available, nil
}

func routingKey() *service.APIKey {
	g1 := &service.Group{ID: 1, Name: "first", Platform: service.PlatformOpenAI, Status: service.StatusActive}
	g2 := &service.Group{ID: 2, Name: "second", Platform: service.PlatformOpenAI, Status: service.StatusActive}
	return &service.APIKey{ID: 8, UserID: 9, Key: "test-key", Status: service.StatusActive, GroupID: &g1.ID, Group: g1, GroupIDs: []int64{1, 2}, Groups: []*service.Group{g1, g2}, MultiGroupEnabled: true, User: &service.User{ID: 9, Status: service.StatusActive, Balance: 10}}
}
func routingContext(method, path, body string) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(method, path, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return c
}

func TestMultiGroupRoutingSkipsUnavailableAndPreservesConfiguration(t *testing.T) {
	key := routingKey()
	p := &routingProbe{available: map[int64]bool{2: true}}
	r := &apiKeyGroupRouting{prober: p, cfg: &config.Config{}}
	body := `{"model":"private-alias","input":"hello"}`
	c := routingContext(http.MethodPost, "/v1/responses", body)
	selected, err := r.resolve(c, key)
	require.NoError(t, err)
	require.Equal(t, int64(2), *selected.GroupID)
	require.Equal(t, []int64{1, 2}, p.seen)
	require.Equal(t, []string{"private-alias", "private-alias"}, p.models)
	require.Equal(t, int64(1), *key.GroupID)
	require.NotSame(t, key.User, selected.User)
	actual, err := io.ReadAll(c.Request.Body)
	require.NoError(t, err)
	require.Equal(t, body, string(actual))
}
func TestMultiGroupRoutingSkipsExpiredEntitlementAndRevokedGroup(t *testing.T) {
	key := routingKey()
	key.Groups[0].SubscriptionType = service.SubscriptionTypeSubscription
	p := &routingProbe{available: map[int64]bool{1: true, 2: true}}
	r := &apiKeyGroupRouting{prober: p, subscriptions: &routingSubscriptions{errors: map[int64]error{1: service.ErrSubscriptionNotFound}}}
	selected, err := r.resolve(routingContext("POST", "/v1/responses", `{"model":"gpt-test"}`), key)
	require.NoError(t, err)
	require.Equal(t, int64(2), *selected.GroupID)
	require.Equal(t, []int64{2}, p.seen)
	key.Groups[0].SubscriptionType = service.SubscriptionTypeStandard
	key.Groups[0].IsExclusive = true
	p.seen = nil
	selected, err = r.resolve(routingContext("POST", "/v1/responses", `{"model":"gpt-test"}`), key)
	require.NoError(t, err)
	require.Equal(t, int64(2), *selected.GroupID)
}
func TestMultiGroupRoutingDoesNotSwitchPinnedOrGlobalLimitedRequest(t *testing.T) {
	key := routingKey()
	p := &routingProbe{available: map[int64]bool{2: true}}
	r := &apiKeyGroupRouting{prober: p}
	c := routingContext("POST", "/v1/responses", `{"model":"x"}`)
	c.Set("api_key_pinned_group_id", int64(1))
	_, err := r.resolve(c, key)
	require.ErrorContains(t, err, "No selected group")
	require.Equal(t, []int64{1}, p.seen)
	p.seen = nil
	p.globalErr = service.ErrAPIKeyRateLimit1dExceeded
	_, err = r.resolve(routingContext("POST", "/v1/responses", `{"model":"x"}`), key)
	require.Error(t, err)
	var limitErr *middleware.APIKeyGroupResolutionError
	require.ErrorAs(t, err, &limitErr)
	require.Equal(t, "api_key_1d_quota_exceeded", limitErr.Code)
	require.Equal(t, http.StatusTooManyRequests, limitErr.Status)
	require.Contains(t, limitErr.Message, "消费额度已用完")
	require.Equal(t, []int64{1}, p.seen)
	p.seen = nil
	key.Quota = 1
	key.QuotaUsed = 1
	_, err = r.resolve(routingContext("POST", "/v1/responses", `{"model":"x"}`), key)
	require.Error(t, err)
	require.Empty(t, p.seen)
}
func TestMultiGroupRoutingAccountDebtCannotBeBypassed(t *testing.T) {
	p := &routingProbe{available: map[int64]bool{2: true}}
	r := &apiKeyGroupRouting{prober: p, subscriptions: &routingSubscriptions{debt: service.ErrAccountUsageDebt}}
	_, err := r.resolve(routingContext("POST", "/v1/responses", `{"model":"x"}`), routingKey())
	require.Error(t, err)
	require.Empty(t, p.seen)
}
func TestMultiGroupRoutingCatalogKeepsTemporarilyExhaustedSubscriptions(t *testing.T) {
	key := routingKey()
	key.Groups[0].SubscriptionType = service.SubscriptionTypeSubscription
	key.Quota = 1
	key.QuotaUsed = 1
	r := &apiKeyGroupRouting{keys: &routingKeys{available: []service.Group{*key.Groups[0], *key.Groups[1]}}, subscriptions: &routingSubscriptions{errors: map[int64]error{1: errors.New("exhausted")}}}
	c := routingContext("GET", "/v1/models", "")
	selected, err := r.resolve(c, key)
	require.NoError(t, err)
	require.Len(t, selected.Groups, 2)
	require.True(t, middleware.SkipAPIKeyGroupEnforcement(c))
}
func TestMultiGroupRoutingEndpointAndStickySingleGroup(t *testing.T) {
	key := routingKey()
	key.Groups[0].Platform = service.PlatformAnthropic
	p := &routingProbe{available: map[int64]bool{1: true, 2: true}}
	r := &apiKeyGroupRouting{prober: p}
	selected, err := r.resolve(routingContext("POST", "/v1/embeddings", `{"model":"alias"}`), key)
	require.NoError(t, err)
	require.Equal(t, int64(2), *selected.GroupID)
	require.Equal(t, []int64{2}, p.seen)
	key.GroupIDs = []int64{1}
	key.Groups = key.Groups[:1]
	p.seen = nil
	_, err = r.resolve(routingContext("POST", "/v1/embeddings", `{"model":"alias"}`), key)
	require.Error(t, err)
	require.Empty(t, p.seen)
}
func TestMultiGroupRoutingLegacyKeyRetainsBehavior(t *testing.T) {
	key := routingKey()
	key.MultiGroupEnabled = false
	key.GroupIDs = []int64{1}
	key.Groups = key.Groups[:1]
	r := &apiKeyGroupRouting{}
	selected, err := r.resolve(routingContext("POST", "/v1/responses", `{"model":"x"}`), key)
	require.NoError(t, err)
	require.Same(t, key, selected)
}

func TestMultiGroupWebSocketDefersQueryHintAndClearsOldRoute(t *testing.T) {
	key := routingKey()
	p := &routingProbe{available: map[int64]bool{2: true}}
	r := &apiKeyGroupRouting{keys: &routingKeys{key: key}, prober: p}
	c := routingContext("GET", "/v1/responses?model=query-hint", "")
	r.wrap(func(*gin.Context) {})(c)
	handshake, err := r.resolve(c, key)
	require.NoError(t, err)
	require.True(t, middleware.APIKeyGroupSelectionDeferred(c))
	require.Empty(t, p.seen)
	c.Request = c.Request.WithContext(service.WithCompositeRouteDecision(c.Request.Context(), service.CompositeRouteDecision{Matched: true, TargetPlatform: service.PlatformGrok, UpstreamModel: "old-mapping", PublicModel: "old"}))
	selected, err := middleware.ResolveDeferredAPIKeyGroup(c, handshake, []byte(`{"type":"response.create","model":"frame-model"}`))
	require.NoError(t, err)
	require.Equal(t, int64(2), *selected.GroupID)
	require.Equal(t, []string{"frame-model", "frame-model"}, p.models)
	_, hasMapping := service.ResolvedUpstreamModelFromContext(c.Request.Context())
	require.False(t, hasMapping)
	require.False(t, middleware.APIKeyGroupSelectionDeferred(c))
}

func TestMultiGroupCompositePoolChoosesFirstCapableGroup(t *testing.T) {
	const (
		openai    = service.PlatformOpenAI
		grok      = service.PlatformGrok
		anthropic = service.PlatformAnthropic
		gemini    = service.PlatformGemini
	)
	for _, tc := range []struct {
		name, method, path   string
		candidates           []string
		healthy              string
		wantGroups           []int64
		wantProbes, wantPool []string
		wantTarget           string
		generic              bool
	}{
		{"HTTP second pool platform", "POST", "/v1/responses", []string{openai, grok}, openai, []int64{1, 1}, []string{grok, openai}, []string{grok, openai}, "", false},
		{"WS second pool platform", "GET", "/v1/responses", []string{anthropic, openai, grok}, openai, []int64{1, 1}, []string{grok, openai}, []string{grok, openai}, "", false},
		{"WS only Grok compatible", "GET", "/v1/responses", []string{gemini, grok}, grok, []int64{1}, []string{grok}, nil, grok, false},
		{"WS no compatible platform", "GET", "/v1/responses", []string{anthropic, gemini}, gemini, []int64{2}, []string{openai}, nil, "", false},
		{"HTTP mixed pool", "POST", "/v1/chat/completions", []string{anthropic, openai}, openai, []int64{1, 1}, []string{anthropic, openai}, []string{anthropic, openai}, "", true},
		{"exhausted pool", "POST", "/v1/responses", []string{grok, openai}, "", []int64{1, 1, 2}, []string{grok, openai, openai}, nil, "", false},
		{"compact compatible subset", "POST", "/v1/responses/compact", []string{anthropic, openai}, openai, []int64{1}, []string{openai}, []string{openai}, "", false},
		{"input tokens without compatible platform", "POST", "/v1/responses/input_tokens", []string{anthropic, gemini}, gemini, []int64{2}, []string{openai}, nil, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := routingKey()
			key.Groups[0].Platform = service.PlatformComposite
			resolver := service.NewCompositeRouteResolver(nil)
			resolver.SetModelOwnershipResolver(func(_ context.Context, groupID int64, model string) (service.CompositeModelOwnership, error) {
				require.Equal(t, int64(1), groupID)
				require.Equal(t, "shared-model", model)
				return service.CompositeModelOwnership{Matched: true, CandidatePlatforms: tc.candidates, RequiredClaimStrength: service.CompositeClaimExplicit}, nil
			})
			var probed []string
			probe := &routingProbe{probe: func(k *service.APIKey, req service.APIKeyGroupRequest) (bool, bool, error) {
				probed = append(probed, req.Platform)
				require.Equal(t, tc.generic && *k.GroupID == 1, req.GenericCompositePool)
				require.Equal(t, tc.method == http.MethodGet, req.WebSocket)
				return *k.GroupID == 2 || req.Platform == tc.healthy, false, nil
			}}
			r := &apiKeyGroupRouting{keys: &routingKeys{key: key}, prober: probe, composite: resolver}
			body := `{"model":"shared-model"}`
			if tc.method == http.MethodGet {
				body = ""
			}
			c := routingContext(tc.method, tc.path, body)
			// Session re-resolution can start with a previous group's pool and denials.
			ctx := service.WithCompositeCandidatePlatforms(c.Request.Context(), []string{gemini})
			c.Request = c.Request.WithContext(service.WithCompositePoolDeniedPlatforms(ctx, []string{grok}))
			r.wrap(func(*gin.Context) {})(c)
			selected, err := r.resolve(c, key)
			require.NoError(t, err)
			if tc.method == http.MethodGet {
				require.Empty(t, probe.seen)
				selected, err = middleware.ResolveDeferredAPIKeyGroup(c, selected, []byte(`{"type":"response.create","model":"shared-model"}`))
				require.NoError(t, err)
			}
			require.Equal(t, tc.wantGroups, probe.seen)
			require.Equal(t, tc.wantProbes, probed)
			require.Equal(t, tc.wantGroups[len(tc.wantGroups)-1], *selected.GroupID)
			require.Equal(t, tc.wantPool, service.CompositeCandidatePlatformsFromContext(c.Request.Context()))
			require.Empty(t, service.CompositePoolDeniedPlatformsFromContext(c.Request.Context()))
			target, _ := service.ResolvedTargetPlatformFromContext(c.Request.Context())
			require.Equal(t, tc.wantTarget, target)
		})
	}
}

func TestMultiGroupCompositePoolAggregatesCapacityBeforeModelNotFound(t *testing.T) {
	unsupported := &service.APIKeyGroupModelUnavailableError{Diagnosis: service.ModelAvailabilityDiagnosis{HasAccountsInPool: true}}
	for _, tc := range []struct {
		name, code string
		secondErr  error
	}{
		{"unsupported on both", "model_not_found", unsupported},
		{"capacity on second", "NO_AVAILABLE_GROUP", nil},
		{"group rate limit on second", infraerrors.Reason(service.ErrGroupRPMExceeded), service.ErrGroupRPMExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := routingKey()
			key.GroupIDs, key.Groups = key.GroupIDs[:1], key.Groups[:1]
			key.Group.Platform = service.PlatformComposite
			resolver := service.NewCompositeRouteResolver(nil)
			resolver.SetModelOwnershipResolver(func(context.Context, int64, string) (service.CompositeModelOwnership, error) {
				return service.CompositeModelOwnership{CandidatePlatforms: []string{service.PlatformOpenAI, service.PlatformGrok}}, nil
			})
			probe := &routingProbe{probe: func(_ *service.APIKey, req service.APIKeyGroupRequest) (bool, bool, error) {
				if req.Platform == service.PlatformGrok {
					return false, false, unsupported
				}
				return false, false, tc.secondErr
			}}
			r := &apiKeyGroupRouting{composite: resolver, prober: probe}
			_, err := r.resolve(routingContext(http.MethodPost, "/v1/responses", `{"model":"shared-alias"}`), key)
			var resolutionErr *middleware.APIKeyGroupResolutionError
			require.ErrorAs(t, err, &resolutionErr)
			require.Equal(t, tc.code, resolutionErr.Code)
			require.Equal(t, []int64{1, 1}, probe.seen)
		})
	}
}

func TestPinnedRevalidationRefreshesLegacyKeyAndNeverSchedules(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*service.APIKey)
	}{
		{"expired key", func(k *service.APIKey) { past := time.Now().Add(-time.Minute); k.ExpiresAt = &past }},
		{"exhausted shared quota", func(k *service.APIKey) { k.Quota = 1; k.QuotaUsed = 1 }},
		{"disabled group", func(k *service.APIKey) { k.Group.Status = service.StatusDisabled }},
		{"revoked group", func(k *service.APIKey) { k.Group.IsExclusive = true }},
		{"moved key", func(k *service.APIKey) { k.GroupIDs = []int64{2}; k.GroupID = &k.Groups[1].ID; k.Group = k.Groups[1] }},
	} {
		t.Run(test.name, func(t *testing.T) {
			original := routingKey()
			original.MultiGroupEnabled = false
			original.GroupIDs = []int64{1}
			fresh := routingKey()
			fresh.MultiGroupEnabled = false
			fresh.GroupIDs = []int64{1}
			test.change(fresh)
			p := &routingProbe{}
			r := &apiKeyGroupRouting{keys: &routingKeys{key: fresh}, prober: p}
			_, err := r.revalidatePinned(routingContext("GET", "/v1/responses", ""), original)
			require.Error(t, err)
			require.Empty(t, p.seen)
		})
	}
}
func TestPinnedRevalidationUsesFreshEntitlementAndPolicy(t *testing.T) {
	original := routingKey().ForGroup(routingKey().Groups[1])
	fresh := routingKey()
	original.Group.SubscriptionType = service.SubscriptionTypeSubscription
	fresh.Groups[1].SubscriptionType = service.SubscriptionTypeSubscription
	fresh.User.Concurrency = 7
	p := &routingProbe{}
	subscriptions := &routingSubscriptions{}
	r := &apiKeyGroupRouting{keys: &routingKeys{key: fresh}, prober: p, subscriptions: subscriptions}
	c := routingContext("GET", "/v1/responses", "")
	resolved, err := r.revalidatePinned(c, original)
	require.NoError(t, err)
	require.Equal(t, int64(2), *resolved.GroupID)
	require.Equal(t, 7, resolved.User.Concurrency)
	subscription, ok := middleware.GetSubscriptionFromContext(c)
	require.True(t, ok)
	require.Equal(t, int64(2), subscription.GroupID)
	require.Empty(t, p.seen)
	subscriptions.errors = map[int64]error{2: service.ErrSubscriptionNotFound}
	_, err = r.revalidatePinned(c, original)
	require.Error(t, err)
	require.Empty(t, p.seen)
}

type routingAuthRepository struct {
	service.APIKeyRepository
	key *service.APIKey
}

func (r *routingAuthRepository) GetByKeyForAuth(_ context.Context, credential string) (*service.APIKey, error) {
	if r.key == nil || credential != r.key.Key {
		return nil, service.ErrAPIKeyNotFound
	}
	return r.key, nil
}
func (r *routingAuthRepository) UpdateLastUsed(context.Context, int64, time.Time) error { return nil }

func TestMultiGroupAuthenticationSelectsAfterUserChecksForBothProtocols(t *testing.T) {
	for _, google := range []bool{false, true} {
		t.Run(map[bool]string{false: "OpenAI", true: "Google"}[google], func(t *testing.T) {
			key := routingKey()
			path := "/v1/responses"
			if google {
				path = "/v1beta/models/gemini-test:generateContent"
				for _, g := range key.Groups {
					g.Platform = service.PlatformGemini
				}
			}
			repo := &routingAuthRepository{key: key}
			cfg := &config.Config{RunMode: config.RunModeStandard}
			keys := service.NewAPIKeyService(repo, nil, nil, nil, nil, nil, cfg)
			p := &routingProbe{available: map[int64]bool{2: true}}
			routing := &apiKeyGroupRouting{keys: keys, prober: p, cfg: cfg}
			auth := gin.HandlerFunc(middleware.NewAPIKeyAuthMiddleware(keys, nil, cfg))
			if google {
				auth = middleware.APIKeyAuthWithSubscriptionGoogle(keys, nil, cfg)
			}
			router := gin.New()
			router.POST(path, routing.wrap(auth), func(c *gin.Context) {
				selected, ok := middleware.GetAPIKeyFromContext(c)
				require.True(t, ok)
				c.JSON(200, gin.H{"group": *selected.GroupID})
			})
			request := func(credential string) *httptest.ResponseRecorder {
				req := httptest.NewRequest("POST", path, strings.NewReader(`{"model":"gpt-test"}`))
				req.Header.Set("Authorization", "Bearer "+credential)
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				return w
			}
			w := request("invalid-key")
			require.Equal(t, 401, w.Code)
			require.Empty(t, p.seen)
			w = request(key.Key)
			require.Equal(t, 200, w.Code, w.Body.String())
			require.JSONEq(t, `{"group":2}`, w.Body.String())
			require.Equal(t, []int64{1, 2}, p.seen)
			require.Equal(t, int64(1), *key.GroupID)
			p.seen = nil
			key.User.Status = service.StatusDisabled
			w = request(key.Key)
			require.Equal(t, 401, w.Code)
			require.Empty(t, p.seen)
		})
	}
}

func TestWebSocketHandshakeRechecksCredentialBeforeFirstFrame(t *testing.T) {
	for _, mutate := range []func(*service.APIKey){
		func(k *service.APIKey) { k.Status = service.StatusDisabled },
		func(k *service.APIKey) { k.User.Status = service.StatusDisabled },
		func(k *service.APIKey) { k.GroupID = nil; k.Group = nil; k.GroupIDs = []int64{}; k.Groups = nil },
	} {
		key := routingKey()
		fresh := routingKey()
		p := &routingProbe{available: map[int64]bool{1: true}}
		r := &apiKeyGroupRouting{keys: &routingKeys{key: fresh}, prober: p}
		c := routingContext("GET", "/v1/responses?model=x", "")
		r.wrap(func(*gin.Context) {})(c)
		handshake, err := r.resolve(c, key)
		require.NoError(t, err)
		mutate(fresh)
		_, err = middleware.ResolveDeferredAPIKeyGroup(c, handshake, []byte(`{"model":"x"}`))
		require.Error(t, err)
		require.Empty(t, p.seen)
	}
}
func TestUngroupedWebSocketRetainsSystemAssignmentCheck(t *testing.T) {
	key := routingKey()
	key.GroupID = nil
	key.Group = nil
	key.GroupIDs = []int64{}
	key.Groups = nil
	c := routingContext("GET", "/v1/responses", "")
	_, err := (&apiKeyGroupRouting{}).resolve(c, key)
	require.NoError(t, err)
	require.False(t, middleware.SkipAPIKeyGroupEnforcement(c))
}

func TestMultiGroupSimpleModeKeepsExistingBillingBypass(t *testing.T) {
	key := routingKey()
	key.Quota = 1
	key.QuotaUsed = 1
	key.User.Balance = 0
	key.Status = service.StatusAPIKeyQuotaExhausted
	p := &routingProbe{available: map[int64]bool{2: true}}
	r := &apiKeyGroupRouting{keys: &routingKeys{key: key}, prober: p, cfg: &config.Config{RunMode: config.RunModeSimple}}
	c := routingContext("POST", "/v1/responses", `{"model":"x"}`)
	selected, err := r.resolve(c, key)
	require.NoError(t, err)
	require.Equal(t, int64(2), *selected.GroupID)
	_, err = r.revalidatePinned(c, selected)
	require.NoError(t, err)
	key.User.Status = service.StatusDisabled
	_, err = r.revalidatePinned(c, selected)
	require.Error(t, err)
}

func TestMultiGroupRoutingHonorsEachGroupsModelAllowlist(t *testing.T) {
	key := routingKey()
	key.Groups[0].ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"other-model"}}
	p := &routingProbe{available: map[int64]bool{1: true, 2: true}}
	r := &apiKeyGroupRouting{prober: p}
	selected, err := r.resolve(routingContext("POST", "/v1/responses", `{"model":"gpt-test"}`), key)
	require.NoError(t, err)
	require.Equal(t, int64(2), *selected.GroupID)
	require.Equal(t, []int64{2}, p.seen)
}
func TestMultiGroupRoutingRejectsAmbiguousRequestFieldsBeforeProbe(t *testing.T) {
	for _, body := range []string{"\xef\xbb\xbf" + `{"model":"gpt-test","model":"other-model"}`, "{\"model\":\"gpt-test\",\"model\":\"other-model\",\"input\":\"line\nline\"}", `{"model":"gpt-test","Model":"other-model"}`, `{"model":"gpt-test","model":"gpt-test"}`, `{"model":"gpt-test","model":null}`, `{"model":"gpt-test","service_tier":"default","service_tier":"priority"}`, `{"model":"gpt-test","reasoning":{"effort":"low","effort":"high"}}`} {
		key := routingKey()
		p := &routingProbe{available: map[int64]bool{1: true, 2: true}}
		r := &apiKeyGroupRouting{prober: p}
		c := routingContext("POST", "/v1/responses", body)
		selected, err := r.resolve(c, key)
		require.ErrorContains(t, err, "specified more than once")
		require.Nil(t, selected)
		require.Empty(t, p.seen)
		reason, marked := middleware.GetIngressRejectReason(c)
		require.True(t, marked)
		require.Equal(t, middleware.IngressRejectConflictingRequestFields, reason)
	}
}

func TestMultiGroupModelRetrievalUsesCatalogAuthority(t *testing.T) {
	key := routingKey()
	r := &apiKeyGroupRouting{keys: &routingKeys{available: []service.Group{*key.Groups[1]}}}
	c := routingContext("GET", "/v1/models/gpt-test", "")
	selected, err := r.resolve(c, key)
	require.NoError(t, err)
	require.Equal(t, int64(2), *selected.GroupID)
	require.True(t, middleware.SkipAPIKeyGroupEnforcement(c))
}

func TestMultiGroupRoutingRejectionKeepsRequestedModelForErrorLog(t *testing.T) {
	key := routingKey()
	probe := &routingProbe{available: map[int64]bool{}}
	router := &apiKeyGroupRouting{prober: probe}
	c := routingContext(http.MethodPost, "/v1/responses", `{"model":"gpt-5.4","stream":true,"input":"hello"}`)
	_, err := router.resolve(c, key)
	require.ErrorContains(t, err, "No selected group can serve this request")
	require.Equal(t, []string{"gpt-5.4", "gpt-5.4"}, probe.models)
	require.Equal(t, "gpt-5.4", c.GetString("ops_model"), "early routing rejection must retain the requested model used by the error logger")
	require.True(t, c.GetBool("ops_stream"))
}

type routingOpsRepository struct {
	service.OpsRepository
	entries chan *service.OpsInsertErrorLogInput
}

func (r *routingOpsRepository) InsertErrorLog(_ context.Context, entry *service.OpsInsertErrorLogInput) (int64, error) {
	r.entries <- entry
	return 1, nil
}

func (r *routingOpsRepository) BatchInsertErrorLogs(_ context.Context, entries []*service.OpsInsertErrorLogInput) (int64, error) {
	for _, entry := range entries {
		r.entries <- entry
	}
	return int64(len(entries)), nil
}

func TestMultiGroupRoutingRejectionPersistsRequestedModel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, path, body, model string
		stream                  bool
	}{
		{"responses streaming", "/v1/responses", `{"model":"gpt-5.4","stream":true}`, "gpt-5.4", true},
		{"responses nonstreaming", "/v1/responses", `{"model":"gpt-5.4"}`, "gpt-5.4", false},
		{"missing model remains empty", "/v1/responses", `{}`, "", false},
		{"gemini streaming", "/v1beta/models/gemini-test:streamGenerateContent", `{}`, "gemini-test", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := routingKey()
			if strings.Contains(tc.path, "/v1beta/") {
				for _, group := range key.Groups {
					group.Platform = service.PlatformGemini
				}
			}
			cfg := &config.Config{RunMode: config.RunModeStandard}
			keys := service.NewAPIKeyService(&routingAuthRepository{key: key}, nil, nil, nil, nil, nil, cfg)
			probe := &routingProbe{available: map[int64]bool{}}
			routing := &apiKeyGroupRouting{keys: keys, prober: probe, cfg: cfg}
			repo := &routingOpsRepository{entries: make(chan *service.OpsInsertErrorLogInput, 1)}
			ops := service.NewOpsService(repo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			router := gin.New()
			router.Use(handler.OpsErrorLoggerMiddleware(ops))
			path := tc.path
			if strings.Contains(path, "/v1beta/") {
				path = "/v1beta/models/*modelAction"
			}
			router.POST(path, routing.wrap(gin.HandlerFunc(middleware.NewAPIKeyAuthMiddleware(keys, nil, cfg))), func(c *gin.Context) {
				t.Error("rejected request must not reach forwarding handler")
			})
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+key.Key)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)
			require.Equal(t, http.StatusServiceUnavailable, recorder.Code)
			require.Contains(t, recorder.Body.String(), "No selected group can serve this request")
			require.Equal(t, []string{tc.model, tc.model}, probe.models)
			select {
			case entry := <-repo.entries:
				require.Equal(t, tc.model, entry.Model)
				require.Equal(t, tc.model, entry.RequestedModel)
				require.Equal(t, tc.stream, entry.Stream)
				require.Empty(t, entry.UpstreamModel, "no upstream has been selected")
			case <-time.After(5 * time.Second):
				t.Fatal("routing rejection was not persisted to error logs")
			}
		})
	}
}

func TestMultiGroupWebSocketRejectionRecordsFirstFrameModel(t *testing.T) {
	key := routingKey()
	probe := &routingProbe{available: map[int64]bool{}}
	routing := &apiKeyGroupRouting{prober: probe}
	c := routingContext(http.MethodGet, "/v1/responses?model=query-hint", "")
	routing.wrap(func(*gin.Context) {})(c)
	handshake, err := routing.resolve(c, key)
	require.NoError(t, err)
	require.Empty(t, c.GetString("ops_model"), "handshake hint is not an authoritative model")
	_, err = middleware.ResolveDeferredAPIKeyGroup(c, handshake, []byte(`{"type":"response.create","model":"frame-model"}`))
	require.ErrorContains(t, err, "No selected group can serve this request")
	require.Equal(t, "frame-model", c.GetString("ops_model"))
	require.True(t, c.GetBool("ops_stream"))
}

func TestAPIKeyModelLimitEnforcedBeforeGroupSelection(t *testing.T) {
	for _, multi := range []bool{false, true} {
		for _, google := range []bool{false, true} {
			key := routingKey()
			key.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"allowed"}}
			if !multi {
				key.MultiGroupEnabled = false
				key.GroupIDs = []int64{1}
				key.Groups = key.Groups[:1]
			}
			cfg := &config.Config{RunMode: config.RunModeStandard}
			keys := service.NewAPIKeyService(&routingAuthRepository{key: key}, nil, nil, nil, nil, nil, cfg)
			probe := &routingProbe{available: map[int64]bool{1: true}}
			routing := &apiKeyGroupRouting{keys: keys, prober: probe, cfg: cfg}
			auth := gin.HandlerFunc(middleware.NewAPIKeyAuthMiddleware(keys, nil, cfg))
			if google {
				auth = middleware.APIKeyAuthWithSubscriptionGoogle(keys, nil, cfg)
			}
			router := gin.New()
			router.POST("/v1/responses", routing.wrap(auth), func(c *gin.Context) { c.Status(200) })
			request := func(model string) *httptest.ResponseRecorder {
				req := httptest.NewRequest("POST", "/v1/responses", strings.NewReader(`{"model":"`+model+`"}`))
				req.Header.Set("Authorization", "Bearer "+key.Key)
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				return w
			}
			w := request("denied")
			require.Equal(t, 404, w.Code, w.Body.String())
			require.Empty(t, probe.seen, "key restriction must reject before probing or switching groups")
			w = request("allowed")
			require.Equal(t, 200, w.Code, w.Body.String())
		}
	}
}

func TestAPIKeyModelLimitDeferredSelectionUsesFreshKey(t *testing.T) {
	key := routingKey()
	fresh := routingKey()
	fresh.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"allowed"}}
	probe := &routingProbe{available: map[int64]bool{1: true}}
	routing := &apiKeyGroupRouting{keys: &routingKeys{key: fresh}, prober: probe}
	c := routingContext("GET", "/v1/responses", "")
	routing.wrap(func(*gin.Context) {})(c)
	handshake, err := routing.resolve(c, key)
	require.NoError(t, err)
	_, err = middleware.ResolveDeferredAPIKeyGroup(c, handshake, []byte(`{"model":"denied"}`))
	require.ErrorContains(t, err, "not allowed for this API key")
	require.Empty(t, probe.seen)
}

func TestMultiGroupWebSocketDefersKeyModelPolicyUntilFirstFrame(t *testing.T) {
	for _, mode := range []string{"allow", "deny"} {
		for _, model := range []string{"allowed", "denied"} {
			t.Run(mode+"/"+model, func(t *testing.T) {
				key := routingKey()
				models := []string{"allowed"}
				if mode == "deny" {
					models = []string{"denied"}
				}
				key.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Mode: mode, Models: models}
				probe := &routingProbe{available: map[int64]bool{1: true}}
				routing := &apiKeyGroupRouting{keys: &routingKeys{key: key}, prober: probe}
				c := routingContext("GET", "/v1/responses?model=denied", "")
				routing.wrap(func(*gin.Context) {})(c)
				handshake, err := routing.resolve(c, key)
				require.NoError(t, err, "the handshake has no authoritative model yet")
				require.True(t, middleware.APIKeyGroupSelectionDeferred(c))
				require.Empty(t, probe.seen)
				selected, err := middleware.ResolveDeferredAPIKeyGroup(c, handshake, []byte(`{"type":"response.create","model":"`+model+`"}`))
				if model == "denied" {
					require.ErrorContains(t, err, "not allowed for this API key")
					require.Empty(t, probe.seen)
				} else {
					require.NoError(t, err)
					require.Equal(t, int64(1), *selected.GroupID)
					require.Equal(t, []string{"allowed"}, probe.models)
				}
			})
		}
	}
}

func TestMultiGroupRoutingSystemOneProtocolIsolation(t *testing.T) {
	for _, composite := range []bool{false, true} {
		t.Run(fmt.Sprintf("composite=%t", composite), func(t *testing.T) {
			key := routingKey()
			key.Groups[1].Platform = service.PlatformTypeSafe
			if composite {
				key.Groups[1].Platform = service.PlatformComposite
			}
			p := &routingProbe{available: map[int64]bool{1: true, 2: true}}
			r := &apiKeyGroupRouting{prober: p, composite: service.NewCompositeRouteResolver(compositeRouteRepoStub{})}
			body := `{"model":"jev-latest","state":"hello","questions":{"safe":{"type":"noul"}}}`
			selected, err := r.resolve(routingContext(http.MethodPost, "/v1/systemone", body), key)
			require.NoError(t, err)
			require.Equal(t, int64(2), *selected.GroupID)
			require.Equal(t, []int64{2}, p.seen, "incompatible first group must not be probed")
			require.Equal(t, int64(1), *key.GroupID, "shared key configuration stays unchanged")

			p.seen = nil
			key.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"gpt-test"}}
			_, err = r.resolve(routingContext(http.MethodPost, "/v1/systemone", body), key)
			require.ErrorContains(t, err, "not allowed for this API key")
			require.Empty(t, p.seen)
		})
	}
	for _, path := range []string{"/v1/responses", "/v1/chat/completions", "/v1/messages"} {
		key := routingKey()
		key.Groups[0].Platform = service.PlatformTypeSafe
		p := &routingProbe{available: map[int64]bool{1: true, 2: true}}
		r := &apiKeyGroupRouting{prober: p}
		selected, err := r.resolve(routingContext(http.MethodPost, path, `{"model":"gpt-test"}`), key)
		require.NoError(t, err)
		require.Equal(t, int64(2), *selected.GroupID)
		require.Equal(t, []int64{2}, p.seen)
	}
}

func TestPinnedRevalidationRejectsChangedProtocolOrBillingType(t *testing.T) {
	for _, mutate := range []func(*service.Group){
		func(g *service.Group) { g.Platform = service.PlatformCline },
		func(g *service.Group) { g.SubscriptionType = service.SubscriptionTypeSubscription },
	} {
		original := routingKey().ForGroup(routingKey().Groups[1])
		fresh := routingKey()
		mutate(fresh.Groups[1])
		p := &routingProbe{}
		r := &apiKeyGroupRouting{keys: &routingKeys{key: fresh}, prober: p}
		_, err := r.revalidatePinned(routingContext("GET", "/v1/responses", ""), original)
		require.ErrorContains(t, err, "start a new session")
		require.Empty(t, p.seen)
	}
}

func TestMultiGroupRoutingPreservesGroupRateLimitAndFallback(t *testing.T) {
	for _, fallback := range []bool{false, true} {
		t.Run(fmt.Sprint(fallback), func(t *testing.T) {
			key := routingKey()
			probe := &routingProbe{available: map[int64]bool{2: fallback}, groupErrors: map[int64]error{1: service.ErrGroupRPMExceeded}}
			router := &apiKeyGroupRouting{prober: probe}
			selected, err := router.resolve(routingContext("POST", "/responses", `{"model":"deepseek-v4.1-flash"}`), key)
			require.Equal(t, []int64{1, 2}, probe.seen)
			if fallback {
				require.NoError(t, err)
				require.Equal(t, int64(2), *selected.GroupID)
			} else {
				require.Nil(t, selected)
				var routingErr *middleware.APIKeyGroupResolutionError
				require.ErrorAs(t, err, &routingErr)
				require.Equal(t, 429, routingErr.Status)
				require.Equal(t, "GROUP_RPM_EXCEEDED", routingErr.Code)
			}
		})
	}
}

func TestMultiGroupRPMRejectionIsLoggedAsBusinessLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	key := routingKey()
	cfg := &config.Config{RunMode: config.RunModeStandard}
	keys := service.NewAPIKeyService(&routingAuthRepository{key: key}, nil, nil, nil, nil, nil, cfg)
	probe := &routingProbe{groupErrors: map[int64]error{2: service.ErrGroupRPMExceeded}}
	routing := &apiKeyGroupRouting{keys: keys, prober: probe, cfg: cfg}
	repo := &routingOpsRepository{entries: make(chan *service.OpsInsertErrorLogInput, 1)}
	ops := service.NewOpsService(repo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	router := gin.New()
	router.Use(handler.OpsErrorLoggerMiddleware(ops))
	router.POST("/responses", routing.wrap(gin.HandlerFunc(middleware.NewAPIKeyAuthMiddleware(keys, nil, cfg))), func(c *gin.Context) { t.Error("limited request reached forwarding handler") })
	req := httptest.NewRequest(http.MethodPost, "/responses", strings.NewReader(`{"model":"deepseek-v4.1-flash"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key.Key)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	require.Equal(t, http.StatusTooManyRequests, recorder.Code)
	require.Contains(t, recorder.Body.String(), "GROUP_RPM_EXCEEDED")
	select {
	case entry := <-repo.entries:
		require.True(t, entry.IsBusinessLimited)
		require.Equal(t, "deepseek-v4.1-flash", entry.Model)
		require.Empty(t, entry.UpstreamModel)
	case <-time.After(5 * time.Second):
		t.Fatal("missing ops log")
	}
}

func TestMultiGroupRoutingGeminiCacheCreation(t *testing.T) {
	for _, firstPlatform := range []string{service.PlatformAntigravity, service.PlatformComposite, service.PlatformGemini} {
		t.Run(firstPlatform, func(t *testing.T) {
			key := routingKey()
			key.Groups[0].Platform = firstPlatform
			key.Groups[1].Platform = service.PlatformGemini
			if firstPlatform == service.PlatformGemini {
				key.Groups[0].ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"another-model"}}
			}
			probe := &routingProbe{available: map[int64]bool{1: true, 2: true}}
			r := &apiKeyGroupRouting{prober: probe}
			selected, err := r.resolve(routingContext("POST", "/v1beta/cachedContents", `{"model":"models/gemini-2.5-pro","ttl":"3600s"}`), key)
			require.NoError(t, err)
			require.Equal(t, int64(2), *selected.GroupID)
			require.Equal(t, []int64{2}, probe.seen)
			require.Equal(t, []string{"gemini-2.5-pro"}, probe.models)
		})
	}
}

func TestMultiGroupRoutingGeminiCacheRejectsDisabledModelBeforeProbe(t *testing.T) {
	for _, globalAllowlist := range []bool{false, true} {
		key := routingKey()
		for _, group := range key.Groups {
			group.Platform = service.PlatformGemini
		}
		key.ModelAllowlist = service.GroupModelAllowlist{Enabled: globalAllowlist, Models: []string{"gemini-2.5-pro"}}
		key.ModelGroupRoutes = service.APIKeyModelGroupRoutes{"gemini-2.5-pro": {}}
		probe := &routingProbe{available: map[int64]bool{1: true, 2: true}}
		selected, err := (&apiKeyGroupRouting{prober: probe}).resolve(routingContext("POST", "/v1beta/cachedContents", `{"model":"models/gemini-2.5-pro"}`), key)
		require.Error(t, err)
		require.Nil(t, selected)
		require.Empty(t, probe.seen)
	}
}

func TestMultiGroupRoutingGeminiCacheListingUsesBoundGroupsWithoutAdmission(t *testing.T) {
	key := routingKey()
	key.Groups[0].Platform = service.PlatformAntigravity
	key.Groups[1].Platform = service.PlatformGemini
	key.Groups[1].SubscriptionType = service.SubscriptionTypeSubscription
	key.User.Balance = 0
	key.Status = service.StatusAPIKeyQuotaExhausted
	probe := &routingProbe{}
	r := &apiKeyGroupRouting{prober: probe, subscriptions: &routingSubscriptions{debt: service.ErrAccountUsageDebt}}
	c := routingContext("GET", "/v1beta/cachedContents", "")
	selected, err := r.resolve(c, key)
	require.NoError(t, err)
	require.Equal(t, int64(2), *selected.GroupID)
	require.Len(t, selected.Groups, 1)
	require.Empty(t, probe.seen)
	require.True(t, middleware.SkipAPIKeyGroupEnforcement(c))
	require.Len(t, key.Groups, 2)
}

func TestGeminiCacheModelPrefixPermissionAtGoogleIngress(t *testing.T) {
	for _, multi := range []bool{false, true} {
		key := routingKey()
		for _, group := range key.Groups {
			group.Platform = service.PlatformGemini
		}
		if !multi {
			key.MultiGroupEnabled = false
			key.GroupIDs = []int64{1}
			key.Groups = key.Groups[:1]
		}
		key.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Mode: "deny", Models: []string{"gemini-2.5-pro"}}
		cfg := &config.Config{RunMode: config.RunModeStandard}
		keys := service.NewAPIKeyService(&routingAuthRepository{key: key}, nil, nil, nil, nil, nil, cfg)
		probe := &routingProbe{available: map[int64]bool{1: true, 2: true}}
		routing := &apiKeyGroupRouting{keys: keys, prober: probe, cfg: cfg}
		router := gin.New()
		router.POST("/v1beta/cachedContents", routing.wrap(middleware.APIKeyAuthWithSubscriptionGoogle(keys, nil, cfg)), middleware.GroupModelAllowlist(), func(c *gin.Context) { c.Status(200) })
		for _, body := range []string{`{"model":"models/gemini-2.5-pro"}`, `{"model":"models/allowed","Model":"models/other"}`} {
			req := httptest.NewRequest("POST", "/v1beta/cachedContents", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+key.Key)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			require.Contains(t, []int{400, 404}, w.Code, w.Body.String())
			require.Empty(t, probe.seen)
		}
	}
}

type routingGeminiCacheRepo struct {
	service.GeminiCachedContentRepository
	record *service.GeminiCachedContent
}

func (r routingGeminiCacheRepo) GetForOwner(_ context.Context, keyID int64, publicID string) (*service.GeminiCachedContent, error) {
	if r.record.APIKeyID != keyID || r.record.PublicID != publicID {
		return nil, service.ErrGeminiCachedContentNotFound
	}
	return r.record, nil
}

func TestGeminiCacheIngressRestoresOriginalGroupAndHistoryAuthority(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodDelete, http.MethodPatch, http.MethodPost} {
		t.Run(method, func(t *testing.T) {
			key := routingKey()
			for _, g := range key.Groups {
				g.Platform = service.PlatformGemini
			}
			record := &service.GeminiCachedContent{PublicID: "owned", APIKeyID: key.ID, GroupID: 2, AccountID: 99, Model: "mapped-model", ChannelUsage: service.ChannelUsageFields{OriginalModel: "public-alias"}, ExpireTime: time.Now().Add(time.Hour)}
			historical := method == http.MethodGet || method == http.MethodDelete
			if historical {
				key.User.Balance = 0
				key.Status = service.StatusAPIKeyQuotaExhausted
				key.GroupIDs = []int64{1}
				key.Groups = key.Groups[:1]
				key.ModelGroupRoutes = service.APIKeyModelGroupRoutes{"public-alias": {}}
			}
			cfg := &config.Config{RunMode: config.RunModeStandard}
			keys := service.NewAPIKeyService(&routingAuthRepository{key: key}, nil, nil, nil, nil, nil, cfg)
			cache := service.NewGeminiCachedContentService(routingGeminiCacheRepo{record: record}, nil, cfg)
			h := handler.ProvideGatewayHandler(nil, nil, nil, nil, nil, nil, nil, nil, keys, nil, nil, nil, nil, cfg, nil, nil, cache, nil)
			probe := &routingProbe{available: map[int64]bool{1: true, 2: true}}
			routing := &apiKeyGroupRouting{keys: keys, prober: probe, cfg: cfg, handlers: &handler.Handlers{Gateway: h}}
			router := gin.New()
			router.Use(routing.wrap(middleware.APIKeyAuthWithSubscriptionGoogle(keys, nil, cfg)), middleware.GroupModelAllowlist(), middleware.RequireGroupAssignment(nil, middleware.GoogleErrorWriter))
			endpoint := "/v1beta/cachedContents/:cacheID"
			path := "/v1beta/cachedContents/owned"
			body := `{"ttl":"7200s"}`
			if method == http.MethodPost {
				endpoint, path = "/v1beta/models/*modelAction", "/v1beta/models/public-alias:generateContent"
				body = `{"cachedContent":"cachedContents/owned"}`
			}
			router.Handle(method, endpoint, func(c *gin.Context) {
				selected, _ := middleware.GetAPIKeyFromContext(c)
				require.Equal(t, int64(2), *selected.GroupID)
				if method == http.MethodGet {
					h.GeminiCachedContentsGet(c)
				} else {
					c.Status(200)
				}
			})
			req := httptest.NewRequest(method, path, strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+key.Key)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			require.Equal(t, 200, w.Code, w.Body.String())
			if historical {
				require.Empty(t, probe.seen)
			} else {
				require.Equal(t, []int64{2}, probe.seen)
				require.Equal(t, []string{"public-alias"}, probe.models)
			}
			require.Equal(t, int64(1), *key.GroupID)
		})
	}
}

func TestMultiGroupRoutingAggregatesPermanentModelRejections(t *testing.T) {
	retired := &service.APIKeyGroupModelUnavailableError{Diagnosis: service.ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasRetiredSubscriptionModel: true}}
	unsupported := &service.APIKeyGroupModelUnavailableError{Diagnosis: service.ModelAvailabilityDiagnosis{HasAccountsInPool: true}}
	for _, tc := range []struct {
		name            string
		secondError     error
		secondAvailable bool
		wantStatus      int
	}{
		{"all retired", retired, false, 404},
		{"retired and unsupported", unsupported, false, 404},
		{"later available", nil, true, 200},
		{"later temporarily unavailable", nil, false, 503},
		{"later group rpm", service.ErrGroupRPMExceeded, false, 429},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := &routingProbe{available: map[int64]bool{2: tc.secondAvailable}, groupErrors: map[int64]error{1: retired, 2: tc.secondError}}
			router := &apiKeyGroupRouting{prober: probe}
			c := routingContext(http.MethodPost, "/v1/responses", `{"model":"public-alias"}`)
			selected, err := router.resolve(c, routingKey())
			require.Equal(t, []int64{1, 2}, probe.seen)
			if tc.wantStatus == 200 {
				require.NoError(t, err)
				require.Equal(t, int64(2), *selected.GroupID)
			} else {
				var routingErr *middleware.APIKeyGroupResolutionError
				require.ErrorAs(t, err, &routingErr)
				require.Equal(t, tc.wantStatus, routingErr.Status)
			}
			require.Equal(t, tc.wantStatus == 404, c.GetBool(service.OpsClientBusinessLimitedKey))
			if tc.wantStatus == 404 {
				var routingErr *middleware.APIKeyGroupResolutionError
				require.ErrorAs(t, err, &routingErr)
				require.Equal(t, "model_not_found", routingErr.Code)
				reason, marked := middleware.GetIngressRejectReason(c)
				require.True(t, marked)
				require.Equal(t, middleware.IngressRejectModelNotAllowed, reason)
				require.ErrorContains(t, err, `Model "public-alias" targets GPT-5.5`)
				require.ErrorContains(t, err, "October 14, 2026")
				require.ErrorContains(t, err, "API-key upstream")
			}
		})
	}
}

func TestMultiGroupRoutingNormalizesJSONBOMBeforeProbe(t *testing.T) {
	key := routingKey()
	p := &routingProbe{available: map[int64]bool{1: true}}
	r := &apiKeyGroupRouting{prober: p}
	body := `{"model":"gpt-test","input":"hello"}`
	c := routingContext(http.MethodPost, "/v1/responses", "\xef\xbb\xbf"+body)
	selected, err := r.resolve(c, key)
	require.NoError(t, err)
	require.Equal(t, int64(1), *selected.GroupID)
	require.Equal(t, []string{"gpt-test"}, p.models)
	actual, err := io.ReadAll(c.Request.Body)
	require.NoError(t, err)
	require.Equal(t, body, string(actual))
}
