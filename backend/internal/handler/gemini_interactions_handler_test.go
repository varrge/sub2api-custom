//go:build unit

package handler

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/securityaudit"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGeminiV1BetaInteractions_GroupPolicyControlsUpstream(t *testing.T) {
	for _, model := range []string{"gemini-2.5-pro", "models/gemini-2.5-pro"} {
		for _, allowed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/allowed=%t", model, allowed), func(t *testing.T) {
				env := newCachedBillingEnv(t, 500, 901)
				listed := "gemini-other"
				if allowed {
					listed = "gemini-2.5-pro"
				}
				env.group.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{listed}}
				upstream := &interactionsHandlerUpstream{respBody: `{"id":"fixture-interaction","outputs":[{"type":"text","text":"ok"}],"usage":{"total_input_tokens":1,"total_output_tokens":1}}`}
				env.h.geminiCompatService = service.NewGeminiMessagesCompatService(
					&cachedBillingAccountRepo{accounts: env.accounts}, nil, nil, nil, nil, nil, upstream, nil, &config.Config{})
				router := gin.New()
				router.Use(func(c *gin.Context) {
					c.Set(string(middleware.ContextKeyAPIKey), env.apiKey)
					c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: env.apiKey.UserID, Concurrency: 10})
					c.Next()
				})
				router.POST("/v1beta/interactions", middleware.GroupModelAllowlist(), env.h.GeminiV1BetaInteractions)
				req := httptest.NewRequest(http.MethodPost, "/v1beta/interactions", strings.NewReader(fmt.Sprintf(`{"model":%q,"input":"audit sentinel"}`, model)))
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				if allowed {
					require.Equal(t, http.StatusOK, w.Code, w.Body.String())
					require.Equal(t, []int64{901}, upstream.calledAccounts())
				} else {
					require.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
					require.Empty(t, upstream.calledAccounts())
				}
			})
		}
	}
}

func TestGeminiV1BetaInteractions_AuditBlocksBeforeUpstream(t *testing.T) {
	for _, input := range []string{`"audit sentinel"`, `[{"role":"user","content":[{"type":"text","text":"audit sentinel"}]}]`} {
		env := newCachedBillingEnv(t, 500, 901)
		upstream := &interactionsHandlerUpstream{respBody: `{}`}
		env.h.geminiCompatService = service.NewGeminiMessagesCompatService(
			&cachedBillingAccountRepo{accounts: env.accounts}, nil, nil, nil, nil, nil, upstream, nil, &config.Config{})
		engine := blockingHandlerPromptEngine()
		env.h.securityAuditCoordinator = securityaudit.NewCoordinator(nil, engine)
		w := env.serve(http.MethodPost, "/v1beta/interactions", `{"model":"models/gemini-2.5-pro","input":`+input+`}`, nil, env.h.GeminiV1BetaInteractions)
		require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
		require.Empty(t, upstream.calledAccounts())
		evaluated, enqueued, requests := engine.snapshot()
		require.Equal(t, 1, evaluated)
		require.Zero(t, enqueued)
		require.Len(t, requests, 1)
		require.Equal(t, "gemini", requests[0].Protocol)
		snapshot, err := securityaudit.ExtractPromptSnapshot(requests[0])
		require.NoError(t, err)
		require.Equal(t, "audit sentinel", snapshot.ScanText)
	}
}

type interactionsHandlerUpstream struct {
	service.HTTPUpstream
	mu         sync.Mutex
	accountIDs []int64
	respBody   string
}

func (u *interactionsHandlerUpstream) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	if req.Body != nil {
		_, _ = io.ReadAll(req.Body)
	}
	u.mu.Lock()
	u.accountIDs = append(u.accountIDs, accountID)
	body := u.respBody
	u.mu.Unlock()
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}, nil
}

func (u *interactionsHandlerUpstream) calledAccounts() []int64 {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]int64(nil), u.accountIDs...)
}

func TestGeminiV1BetaInteractions_SkipsCodeAssistOAuthAndBills8K(t *testing.T) {
	env := newCachedBillingEnv(t, 500, 901, 902)
	env.group.AllowImageGeneration = true
	// Account 901 has higher priority (smaller Priority value) but is Code Assist OAuth (with project_id).
	env.accounts[901].Type = service.AccountTypeOAuth
	env.accounts[901].Priority = 0
	env.accounts[901].Credentials = map[string]any{"project_id": "code-assist-proj"}

	// Account 902 is a standard Gemini API Key account.
	env.accounts[902].Type = service.AccountTypeAPIKey
	env.accounts[902].Priority = 1
	env.accounts[902].Credentials = map[string]any{
		"api_key":  "gemini-key-902",
		"base_url": "https://generativelanguage.googleapis.com",
	}

	upstream := &interactionsHandlerUpstream{
		respBody: `{
			"id": "v1_int_sticky_902",
			"object": "interaction",
			"model": "gemini-nano-banana-3",
			"status": "completed",
			"outputs": [
				{"type": "image", "mime_type": "image/svg+xml", "data": "PHN2Zz48L3N2Zz4="},
				{"type": "image", "mime_type": "image/png", "data": "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="}
			],
			"usage": {"total_input_tokens": 40, "total_output_tokens": 2500}
		}`,
	}
	env.h.geminiCompatService = service.NewGeminiMessagesCompatService(
		&cachedBillingAccountRepo{accounts: env.accounts},
		nil, nil, nil, nil, nil, upstream, nil, &config.Config{},
	)

	rec := env.serve(
		http.MethodPost,
		"/v1beta/interactions",
		`{"model":"models/gemini-nano-banana-3","input":"logo","response_format":{"type":"image","image_size":"8K"}}`,
		nil,
		env.h.GeminiV1BetaInteractions,
	)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, []int64{902}, upstream.calledAccounts(), "Code Assist OAuth account must be skipped without upstream call")

	totals := env.waitForUsage(t, 1)
	require.InDelta(t, 0.3402, totals[0], 1e-6, "SVG+PNG preview at 8K should bill 1 image at Nano Banana 3 8K default rate")
	logEntry := env.usage.first()
	require.Equal(t, 1, logEntry.ImageCount)
	require.NotNil(t, logEntry.ImageSize)
	require.Equal(t, service.ImageBillingSize8K, *logEntry.ImageSize)
}

func TestGeminiV1BetaInteractions_OnlyIncompatibleAccountsReturns400(t *testing.T) {
	env := newCachedBillingEnv(t, 500, 901)
	env.group.AllowImageGeneration = true
	env.accounts[901].Type = service.AccountTypeOAuth
	env.accounts[901].Credentials = map[string]any{"project_id": "code-assist-only"}

	upstream := &interactionsHandlerUpstream{respBody: `{}`}
	env.h.geminiCompatService = service.NewGeminiMessagesCompatService(
		&cachedBillingAccountRepo{accounts: env.accounts},
		nil, nil, nil, nil, nil, upstream, nil, &config.Config{},
	)

	rec := env.serve(
		http.MethodPost,
		"/v1beta/interactions",
		`{"model":"gemini-2.5-flash","input":"hello"}`,
		nil,
		env.h.GeminiV1BetaInteractions,
	)

	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "No compatible Gemini accounts available for Interactions API")
	require.Empty(t, upstream.calledAccounts())
}
