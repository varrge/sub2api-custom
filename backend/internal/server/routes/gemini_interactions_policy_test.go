package routes

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGeminiInteractionsCanonicalModelIngress(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, multi := range []bool{false, true} {
		for _, composite := range []bool{false, true} {
			for _, scope := range []string{"key", "group"} {
				for _, mode := range []string{"allow", "deny"} {
					for _, model := range []string{"gemini-2.5-pro", "models/gemini-2.5-pro", "models/ gemini-2.5-pro "} {
						t.Run(fmt.Sprintf("multi=%t/composite=%t/%s/%s/%s", multi, composite, scope, mode, model), func(t *testing.T) {
							key := routingKey()
							for _, group := range key.Groups {
								group.Platform = service.PlatformGemini
								if composite {
									group.Platform = service.PlatformComposite
								}
							}
							selectedID := int64(1)
							if multi {
								selectedID = 2
								key.ModelGroupRoutes = service.APIKeyModelGroupRoutes{"gemini-2.5-pro": {2}}
							} else {
								key.MultiGroupEnabled = false
								key.GroupIDs, key.Groups = key.GroupIDs[:1], key.Groups[:1]
							}
							policy := service.GroupModelAllowlist{Enabled: true, Mode: mode, Models: []string{"gemini-2.5-pro"}}
							if scope == "key" {
								key.ModelAllowlist = policy
							} else {
								// Groups support allowlists only; a nonmatching list denies.
								if mode == "deny" {
									policy = service.GroupModelAllowlist{Enabled: true, Models: []string{"gemini-other"}}
								}
								for _, group := range key.Groups {
									group.ModelAllowlist = policy
								}
							}
							cfg := &config.Config{RunMode: config.RunModeStandard}
							keys := service.NewAPIKeyService(&routingAuthRepository{key: key}, nil, nil, nil, nil, nil, cfg)
							probe := &routingProbe{available: map[int64]bool{1: true, 2: true}}
							routing := &apiKeyGroupRouting{keys: keys, prober: probe, cfg: cfg}
							resolver := service.NewCompositeRouteResolver(compositeRouteRepoStub{routes: []service.CompositeModelRoute{{
								GroupID: selectedID, PublicModel: "gemini-2.5-pro", TargetPlatform: service.PlatformGemini,
								UpstreamModel: "gemini-2.5-flash", Enabled: true,
							}}})
							routing.composite = resolver
							forwarded := 0
							router := gin.New()
							router.POST("/v1beta/interactions", routing.wrap(middleware.APIKeyAuthWithSubscriptionGoogle(keys, nil, cfg)),
								middleware.GroupModelAllowlist(), compositeGeminiTargetPlatformMiddleware(resolver), func(c *gin.Context) {
									forwarded++
									selected, _ := middleware.GetAPIKeyFromContext(c)
									require.Equal(t, selectedID, *selected.GroupID)
									if composite {
										upstreamModel, ok := service.ResolvedUpstreamModelFromContext(c.Request.Context())
										require.True(t, ok)
										require.Equal(t, "gemini-2.5-flash", upstreamModel)
									}
									c.Status(http.StatusNoContent)
								})
							req := httptest.NewRequest(http.MethodPost, "/v1beta/interactions", strings.NewReader(fmt.Sprintf(`{"model":%q,"input":"policy sentinel"}`, model)))
							req.Header.Set("Authorization", "Bearer "+key.Key)
							req.Header.Set("Content-Type", "application/json")
							w := httptest.NewRecorder()
							router.ServeHTTP(w, req)
							if mode == "deny" {
								require.Zero(t, forwarded, "disallowed models must never reach forwarding")
								require.Contains(t, []int{400, 403, 404}, w.Code, w.Body.String())
								require.Empty(t, probe.seen)
							} else {
								require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
								require.Equal(t, 1, forwarded)
								if multi {
									require.Equal(t, []int64{2}, probe.seen)
									if composite {
										require.Equal(t, []string{"gemini-2.5-flash"}, probe.models)
									} else {
										require.Equal(t, []string{"gemini-2.5-pro"}, probe.models)
									}
								}
							}
						})
					}
				}
			}
		}
	}
}

func TestGeminiInteractionsMultiGroupSkipsRestrictedGroup(t *testing.T) {
	for _, model := range []string{"gemini-2.5-pro", "models/gemini-2.5-pro"} {
		key := routingKey()
		for _, group := range key.Groups {
			group.Platform = service.PlatformGemini
		}
		key.Groups[0].ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"gemini-other"}}
		key.Groups[1].ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"gemini-2.5-pro"}}
		probe := &routingProbe{available: map[int64]bool{1: true, 2: true}}
		selected, err := (&apiKeyGroupRouting{prober: probe}).resolve(routingContext(http.MethodPost, "/v1beta/interactions", fmt.Sprintf(`{"model":%q,"input":"sentinel"}`, model)), key)
		require.NoError(t, err)
		require.Equal(t, int64(2), *selected.GroupID)
		require.Equal(t, []int64{2}, probe.seen)
		require.Equal(t, []string{"gemini-2.5-pro"}, probe.models)
	}
}

func TestGeminiInteractionsIngressRejectsAmbiguousModelCandidates(t *testing.T) {
	for _, multi := range []bool{false, true} {
		for _, body := range []string{
			`{"model":"models/gemini-2.5-pro","model":"models/gemini-other","input":"sentinel"}`,
			`{"model":"models/gemini-2.5-pro","Model":"models/gemini-other","input":"sentinel"}`,
		} {
			key := routingKey()
			key.MultiGroupEnabled = multi
			for _, group := range key.Groups {
				group.Platform = service.PlatformGemini
			}
			cfg := &config.Config{RunMode: config.RunModeStandard}
			keys := service.NewAPIKeyService(&routingAuthRepository{key: key}, nil, nil, nil, nil, nil, cfg)
			probe := &routingProbe{available: map[int64]bool{1: true, 2: true}}
			routing := &apiKeyGroupRouting{keys: keys, prober: probe, cfg: cfg}
			router := gin.New()
			router.POST("/v1beta/interactions", routing.wrap(middleware.APIKeyAuthWithSubscriptionGoogle(keys, nil, cfg)), middleware.GroupModelAllowlist(), func(c *gin.Context) {
				t.Fatal("ambiguous model must not reach forwarding")
			})
			req := httptest.NewRequest(http.MethodPost, "/v1beta/interactions", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+key.Key)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			require.Empty(t, probe.seen)
		}
	}
}
