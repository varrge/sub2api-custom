//go:build unit

package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// 首轮经跨族池委派到 OpenAI 后，续链仍需交由 OpenAI handler 钉住归属账号。
func TestCompositeCrossFamilyPoolContinuationPinsOwner(t *testing.T) {
	upstream := &captureUpstream{}
	deepseek := newPoolPolicyAccountWithMapping(4301, service.PlatformDeepseek, 0, map[string]any{"xpool-model": "deepseek-chat"})
	deepseek.Credentials["api_protocol"] = service.APIProtocolResponses
	anthropic := newPoolPolicyAccountWithMapping(4302, service.PlatformAnthropic, 5, map[string]any{"xpool-model": "claude-sonnet-4-5"})
	router, _ := newCompositePoolPolicyTestRouter(t, poolPolicyRouterInput{
		group:    newPoolPolicyGroup(nil),
		accounts: []service.Account{deepseek, anthropic},
		upstream: upstream,
	})

	first := postPoolPolicyRequest(t, router, "/v1/responses",
		`{"model":"xpool-model","input":"hi","prompt_cache_key":"sess-x-a","stream":false}`)
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	responseID := gjson.GetBytes(first.Body.Bytes(), "id").String()
	require.True(t, strings.HasPrefix(responseID, "resp_"), "got %q", responseID)
	captured := upstream.capturedSnapshot()
	require.Len(t, captured, 1)
	require.Equal(t, "deepseek-pool-fake.test", captured[0].host)

	before := len(upstream.capturedSnapshot())
	second := postPoolPolicyRequest(t, router, "/v1/responses",
		`{"model":"xpool-model","input":"continue","prompt_cache_key":"sess-x-b","previous_response_id":"`+responseID+`","stream":false}`)
	require.Equal(t, http.StatusOK, second.Code, second.Body.String())
	after := upstream.capturedSnapshot()[before:]
	require.NotEmpty(t, after)
	for _, record := range after {
		require.Equal(t, "deepseek-pool-fake.test", record.host, "continuation must stay on the owning account")
	}
}

func TestGeminiResponsesContinuationViaRegisteredRoutes(t *testing.T) {
	upstream := &captureUpstream{}
	group := newPoolPolicyGroup(nil)
	otherGroup := &service.Group{ID: group.ID + 1, Status: service.StatusActive, Platform: service.PlatformOpenAI}
	key := func(credential string, id, userID int64, groups ...*service.Group) *service.APIKey {
		k := &service.APIKey{
			ID: id, Key: credential, UserID: userID, Status: service.StatusActive,
			User:  &service.User{ID: userID, Status: service.StatusActive, Balance: 100, Concurrency: 1},
			Group: groups[0], GroupID: &groups[0].ID, Groups: groups, MultiGroupEnabled: len(groups) > 1,
		}
		for _, g := range groups {
			k.GroupIDs = append(k.GroupIDs, g.ID)
		}
		return k
	}
	authRepo := &routingAuthRepository{key: key("owner", 51, 71, group)}
	gemini := newPoolPolicyAccountWithMapping(4324, service.PlatformGemini, 5, map[string]any{
		"gemini-only": "gemini-2.5-flash", "shared-model": "gemini-2.5-flash",
	})
	openai := newPoolPolicyAccountWithMapping(4325, service.PlatformOpenAI, 0, map[string]any{"shared-model": "gpt-5.4"})
	openai.GroupIDs = append(openai.GroupIDs, otherGroup.ID)
	openai.AccountGroups = append(openai.AccountGroups, service.AccountGroup{AccountID: openai.ID, GroupID: otherGroup.ID})
	mixed := newPoolPolicyAccountWithMapping(4326, service.PlatformAntigravity, 0, map[string]any{"shared-model": "gemini-2.5-flash", "ag-only": "gemini-2.5-pro"})
	mixed.Extra = map[string]any{"mixed_scheduling": true}
	router, openAIGateway := newCompositePoolPolicyTestRouter(t, poolPolicyRouterInput{
		group: group, accounts: []service.Account{openai, gemini, mixed}, authRepo: authRepo, upstream: upstream,
	})
	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+authRepo.key.Key)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	first := post(`{"model":"gemini-only","input":"first question"}`)
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	id := gjson.GetBytes(first.Body.Bytes(), "id").String()
	require.True(t, service.IsGeminiResponsesID(id), id)
	continuation := `{"model":"shared-model","input":"next question","previous_response_id":"` + id + `"}`

	// A second key of the same user defaults to a different group. The history
	// must select its original group and adapter, despite the OpenAI priority.
	authRepo.key = key("another-owner-key", 52, 71, otherGroup, group)
	second := post(continuation)
	require.Equal(t, http.StatusOK, second.Code, second.Body.String())
	requests := upstream.capturedSnapshot()
	require.Len(t, requests, 2)
	require.Equal(t, gemini.ID, requests[1].accountID)
	body := gjson.GetBytes(requests[1].body, "contents")
	require.Equal(t, "first question", body.Get("0.parts.0.text").String())
	require.Equal(t, "blue answer", body.Get("1.parts.0.text").String())
	require.Equal(t, "next question", body.Get("2.parts.0.text").String())

	compact := post(`{"model":"shared-model","input":[{"type":"compaction_trigger"}],"previous_response_id":"` + id + `"}`)
	require.Equal(t, http.StatusBadRequest, compact.Code, compact.Body.String())
	authRepo.key = key("different-tenant", 53, 72, group)
	require.Equal(t, http.StatusNotFound, post(continuation).Code)
	authRepo.key = key("removed-group", 54, 71, otherGroup)
	require.Equal(t, http.StatusForbidden, post(continuation).Code)
	authRepo.key = key("disabled-group", 55, 71, otherGroup, group)
	group.Status = service.StatusDisabled
	require.Equal(t, http.StatusForbidden, post(continuation).Code)
	group.Status = service.StatusActive

	authRepo.key = key("openai-owner", 56, 71, group)
	require.NoError(t, openAIGateway.BindOpenAIHTTPResponseOwner(context.Background(), group.ID, "resp_openai_owned", 71, 56))
	blocked := post(`{"model":"gemini-only","input":"next","previous_response_id":"resp_openai_owned"}`)
	require.Equal(t, http.StatusBadRequest, blocked.Code, blocked.Body.String())
	require.Len(t, upstream.capturedSnapshot(), 2)

	group.Platform = service.PlatformGemini
	authRepo.key = key("gemini-group", 57, 71, group)
	blocked = post(`{"model":"gemini-only","input":"next","previous_response_id":"resp_openai_owned"}`)
	require.Equal(t, http.StatusForbidden, blocked.Code, blocked.Body.String())
	require.Len(t, upstream.capturedSnapshot(), 2)
	replayed := post(continuation)
	require.Equal(t, http.StatusOK, replayed.Code, replayed.Body.String())
	require.Len(t, upstream.capturedSnapshot(), 3)
	authRepo.key = key("mixed-account-only", 58, 71, otherGroup, group)
	blocked = post(`{"model":"ag-only","input":"next","previous_response_id":"` + id + `"}`)
	require.GreaterOrEqual(t, blocked.Code, http.StatusBadRequest, blocked.Body.String())
	require.Len(t, upstream.capturedSnapshot(), 3)
}

// 续链请求里优先级更高的 Anthropic 账号绝不能收到带 previous_response_id 的请求。
func TestCompositeCrossFamilyPoolContinuationNeverReachesNonOpenAIAccount(t *testing.T) {
	upstream := &captureUpstream{}
	deepseek := newPoolPolicyAccountWithMapping(4311, service.PlatformDeepseek, 5, map[string]any{
		"ds-only":     "deepseek-chat",
		"xpool-model": "deepseek-chat",
	})
	deepseek.Credentials["api_protocol"] = service.APIProtocolResponses
	anthropic := newPoolPolicyAccountWithMapping(4312, service.PlatformAnthropic, 0, map[string]any{"xpool-model": "claude-sonnet-4-5"})
	router, _ := newCompositePoolPolicyTestRouter(t, poolPolicyRouterInput{
		group:    newPoolPolicyGroup(nil),
		accounts: []service.Account{deepseek, anthropic},
		upstream: upstream,
	})

	first := postPoolPolicyRequest(t, router, "/v1/responses",
		`{"model":"ds-only","input":"hi","prompt_cache_key":"sess-y-a","stream":false}`)
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	responseID := gjson.GetBytes(first.Body.Bytes(), "id").String()
	require.True(t, strings.HasPrefix(responseID, "resp_"), "got %q", responseID)

	before := len(upstream.capturedSnapshot())
	second := postPoolPolicyRequest(t, router, "/v1/responses",
		`{"model":"xpool-model","input":"continue","prompt_cache_key":"sess-y-b","previous_response_id":"`+responseID+`","stream":false}`)
	require.Equal(t, http.StatusOK, second.Code, second.Body.String())
	for _, record := range upstream.capturedSnapshot()[before:] {
		require.Equal(t, "deepseek-pool-fake.test", record.host)
	}
}

// 候选池没有 OpenAI 兼容族时续链无法继续：入口明确拒绝，不转发任何请求。
func TestCompositePoolContinuationWithoutOpenAICompatibleCandidateRejected(t *testing.T) {
	upstream := &captureUpstream{}
	router, _ := newCompositePoolPolicyTestRouter(t, poolPolicyRouterInput{
		group: newPoolPolicyGroup(nil),
		accounts: []service.Account{
			newPoolPolicyAccountWithMapping(4321, service.PlatformAnthropic, 0, map[string]any{"np-model": "claude-sonnet-4-5"}),
			newPoolPolicyAccountWithMapping(4322, service.PlatformGemini, 1, map[string]any{"np-model": "gemini-3.1-pro"}),
		},
		upstream: upstream,
	})

	w := postPoolPolicyRequest(t, router, "/v1/responses",
		`{"model":"np-model","input":"continue","previous_response_id":"resp_abc","stream":false}`)
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "previous_response_id")
	require.Empty(t, upstream.capturedSnapshot())
}

// 跨族账号池访问 /v1/responses/compact：候选池收窄到 OpenAI 兼容族交由 OpenAI handler
// 处理，优先级更高的 Anthropic 账号不会收到 compact 请求；无兼容族候选时入口明确拒绝。
func TestCompositeCrossFamilyPoolCompactNarrowsToOpenAICompatible(t *testing.T) {
	upstream := &captureUpstream{}
	openai := newPoolPolicyAccountWithMapping(4331, service.PlatformOpenAI, 5, map[string]any{"compact-model": "gpt-5.4"})
	anthropic := newPoolPolicyAccountWithMapping(4332, service.PlatformAnthropic, 0, map[string]any{"compact-model": "claude-sonnet-4-5"})
	router, _ := newCompositePoolPolicyTestRouter(t, poolPolicyRouterInput{
		group:    newPoolPolicyGroup(nil),
		accounts: []service.Account{openai, anthropic},
		upstream: upstream,
	})

	w := postPoolPolicyRequest(t, router, "/v1/responses/compact",
		`{"model":"compact-model","input":"compact this"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	captured := upstream.capturedSnapshot()
	require.Len(t, captured, 1)
	require.Equal(t, "openai-pool-fake.test", captured[0].host)
	require.True(t, strings.HasSuffix(captured[0].path, "/responses/compact"), "path=%q", captured[0].path)

	upstreamNone := &captureUpstream{}
	routerNone, _ := newCompositePoolPolicyTestRouter(t, poolPolicyRouterInput{
		group: newPoolPolicyGroup(nil),
		accounts: []service.Account{
			newPoolPolicyAccountWithMapping(4333, service.PlatformAnthropic, 0, map[string]any{"np-compact": "claude-sonnet-4-5"}),
			newPoolPolicyAccountWithMapping(4334, service.PlatformGemini, 1, map[string]any{"np-compact": "gemini-3.1-pro"}),
		},
		upstream: upstreamNone,
	})
	wNone := postPoolPolicyRequest(t, routerNone, "/v1/responses/compact",
		`{"model":"np-compact","input":"compact this"}`)
	require.Equal(t, http.StatusBadRequest, wNone.Code, wNone.Body.String())
	require.Contains(t, wNone.Body.String(), "/responses/compact")
	require.Empty(t, upstreamNone.capturedSnapshot())
}
