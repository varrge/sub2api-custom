package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/groupeval"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type evaluationStoreStub struct {
	items   []groupeval.Config
	reads   int
	saved   *groupeval.Config
	reports int
}

func (s *evaluationStoreStub) List(context.Context) ([]groupeval.Config, error) { return s.items, nil }
func (s *evaluationStoreStub) Get(_ context.Context, id int64) (groupeval.Config, error) {
	s.reads++
	for _, item := range s.items {
		if item.GroupID == id {
			return item, nil
		}
	}
	return groupeval.Config{}, groupeval.ErrNotFound
}

func (s *evaluationStoreStub) Save(_ context.Context, c groupeval.Config) (groupeval.Config, error) {
	s.saved = &c
	return c, nil
}

func (s *evaluationStoreStub) Records(context.Context, int64) ([]groupeval.AuditRecord, error) {
	return []groupeval.AuditRecord{{ID: 31, AuditID: "private-id", PollURL: "private-poll", ReportID: "private-id", ReportURL: "private-link", Cert: json.RawMessage(`{"cert_no":"private-cert"}`)}}, nil
}

func (s *evaluationStoreStub) Report(_ context.Context, group, record int64) (string, string, error) {
	s.reports++
	if group != 1 || record != 31 {
		return "", "", groupeval.ErrNotFound
	}
	return "0123456789abcdef", "abcde123", nil
}

func (*evaluationStoreStub) DefaultBaseURL(context.Context) string { return "https://site.example" }
func (*evaluationStoreStub) RateLimit(context.Context) (groupeval.RateLimitStatus, error) {
	return groupeval.RateLimitStatus{CooldownSeconds: 23}, nil
}

type evaluationClientStub struct {
	calls   int
	id, sig string
}

func (*evaluationClientStub) BaseURL() string { return "https://audit.example" }
func (s *evaluationClientStub) VerifyReport(_ context.Context, id, sig string) (groupeval.VerifyReportResult, error) {
	s.calls++
	s.id, s.sig = id, sig
	return groupeval.VerifyReportResult{Verified: true}, nil
}

type evaluationRunnerStub struct {
	calls int
	last  groupeval.RunRequest
	err   error
}

func (r *evaluationRunnerStub) Start(_ context.Context, _ int64, _ bool, req groupeval.RunRequest) error {
	r.calls++
	r.last = req
	return r.err
}

func (*evaluationRunnerStub) Stop() {}

func evalContext(method, id, body string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, "/group-evaluations/"+id, strings.NewReader(body))
	c.Params = gin.Params{{Key: "group_id", Value: id}, {Key: "record_id", Value: "31"}}
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 42})
	return c, w
}

func evaluationHandlerFixture() (*GroupEvaluationHandler, *evaluationStoreStub, *evaluationClientStub) {
	a := groupeval.DefaultConfig(1, "Allowed")
	a.Enabled, a.GroupPlatform, a.ShowReportLink = true, service.PlatformAnthropic, false
	a.HasAPIKey, a.APIKeyMasked, a.BaseURL = true, "masked-preview", "https://upstream.example"
	a.Summary = groupeval.Summary{LatestReportURL: "private-link", LatestHasCert: true, LatestCertNo: "private-cert"}
	b := groupeval.DefaultConfig(2, "Other group")
	b.Enabled = true
	c := groupeval.DefaultConfig(3, "Disabled")
	d := groupeval.DefaultConfig(4, "Composite group")
	d.Enabled, d.GroupPlatform = true, "composite"
	s := &evaluationStoreStub{items: []groupeval.Config{a, b, c, d}}
	client := &evaluationClientStub{}
	return &GroupEvaluationHandler{store: s, client: client, runner: &evaluationRunnerStub{}, groups: &channelMonitorV2GroupAuthorizerStub{groups: []service.Group{{ID: 1}, {ID: 3}, {ID: 4}}}}, s, client
}

func TestGroupEvaluationScopeAndRedaction(t *testing.T) {
	h, s, client := evaluationHandlerFixture()
	ctx, w := evalContext(http.MethodGet, "2", "")
	h.Get(ctx)
	require.Equal(t, 404, w.Code)
	require.Zero(t, s.reads)
	ctx, w = evalContext(http.MethodGet, "3", "")
	h.Get(ctx)
	require.Equal(t, 404, w.Code)
	for _, read := range []gin.HandlerFunc{h.List, h.Get} {
		ctx, w = evalContext(http.MethodGet, "1", "")
		read(ctx)
		require.Equal(t, 200, w.Code)
		require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
		require.Contains(t, w.Body.String(), "Allowed")
		require.Contains(t, w.Body.String(), "anthropic")
		for _, hidden := range []string{"Other group", "Disabled", "private-id", "private-link", "private-cert", "private-poll", "masked-preview", "base_url", "api_key", "revision", "daily_limit", "used_requests", "rate_limit"} {
			require.NotContains(t, w.Body.String(), hidden)
		}
	}
	ctx, w = evalContext(http.MethodGet, "4", "")
	h.Get(ctx)
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "Composite group")
	require.Contains(t, w.Body.String(), "private-link")
	require.NotContains(t, w.Body.String(), "private-poll")
	for _, read := range []gin.HandlerFunc{h.AdminList, h.AdminGet} {
		ctx, w = evalContext(http.MethodGet, "1", "")
		read(ctx)
		require.Equal(t, 200, w.Code)
		for _, visible := range []string{"masked-preview", "private-link", "private-cert", "https://site.example", "https://audit.example", `"cooldown_seconds":23`} {
			require.Contains(t, w.Body.String(), visible)
		}
		require.NotContains(t, w.Body.String(), "private-poll")
	}
	require.Zero(t, client.calls)
	runner, ok := h.runner.(*evaluationRunnerStub)
	require.True(t, ok)
	require.Zero(t, runner.calls)
}

func TestGroupEvaluationVerifyUsesOwnedReportAndStoredSignature(t *testing.T) {
	h, s, client := evaluationHandlerFixture()
	for _, id := range []string{"1", "2", "3"} {
		ctx, w := evalContext(http.MethodGet, id, "")
		h.Verify(ctx)
		require.Equal(t, 404, w.Code)
	}
	require.Zero(t, s.reports)
	ctx, w := evalContext(http.MethodGet, "4", "")
	h.Verify(ctx)
	require.Equal(t, 404, w.Code)
	require.Zero(t, client.calls)
	ctx, w = evalContext(http.MethodGet, "1", "")
	h.AdminVerify(ctx)
	require.Equal(t, 200, w.Code)
	s.items[0].ShowReportLink = true
	ctx, w = evalContext(http.MethodGet, "1", "")
	ctx.Request.URL.RawQuery = "sig=not-the-cert"
	h.Verify(ctx)
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), `"verified":true`)
	require.Equal(t, "0123456789abcdef", client.id)
	require.Equal(t, "abcde123", client.sig)
	ctx, w = evalContext(http.MethodGet, "1", "")
	ctx.Params[1].Value = "-1"
	h.Verify(ctx)
	require.Equal(t, 400, w.Code)
	require.Equal(t, 2, client.calls)
}

func TestGroupEvaluationSaveDefaultsBoundariesAndWriteOnlyKey(t *testing.T) {
	h, s, _ := evaluationHandlerFixture()
	for _, body := range []string{"null", "{} {}", strings.Repeat(" ", 8200) + "{}", "{\"model\":\"\xff\"}"} {
		ctx, w := evalContext(http.MethodPut, "1", body)
		h.Save(ctx)
		require.Equal(t, 400, w.Code)
		require.Nil(t, s.saved)
	}
	ctx, w := evalContext(http.MethodPut, "1", `{"group_id":5,"api_key":"write-only-value","model":"example"}`)
	h.Save(ctx)
	require.Equal(t, 200, w.Code)
	require.Equal(t, int64(1), s.saved.GroupID)
	require.True(t, s.saved.ShowReportLink)
	require.Equal(t, 360, s.saved.TimeoutSeconds)
	require.NotEmpty(t, s.saved.APIKey)
	require.NotContains(t, w.Body.String(), s.saved.APIKey)
	require.NotContains(t, w.Body.String(), `"api_key":`)
}

func TestGroupEvaluationRunOverridesErrorsAndCooldown(t *testing.T) {
	runner := &evaluationRunnerStub{}
	h := &GroupEvaluationHandler{runner: runner}
	for _, body := range []string{"null", `{"unknown":1}`, "{} {}", strings.Repeat(" ", 1100) + "{}"} {
		ctx, w := evalContext(http.MethodPost, "1", body)
		h.Run(ctx)
		require.Equal(t, 400, w.Code)
	}
	require.Zero(t, runner.calls)
	for _, body := range []string{"", `{"preset":"deep"}`, `{"sections":["iq","vision"]}`} {
		ctx, w := evalContext(http.MethodPost, "1", body)
		h.Run(ctx)
		require.Equal(t, 202, w.Code)
		require.Contains(t, w.Body.String(), `"accepted":true`)
	}
	require.Equal(t, []string{"iq", "vision"}, runner.last.Sections)
	for err, code := range map[error]int{groupeval.ErrDisabled: 403, groupeval.ErrConflict: 409, groupeval.ErrBusy: 409, groupeval.ErrInvalid: 400, groupeval.ErrNotFound: 404, groupeval.ErrBudget: 429, errors.New("internal"): 500} {
		runner.err = err
		ctx, w := evalContext(http.MethodPost, "1", "")
		h.Run(ctx)
		require.Equal(t, code, w.Code)
	}
	runner.err = &groupeval.RateLimitError{RetryAfter: 27, Message: "请在 27 秒后重试"}
	ctx, w := evalContext(http.MethodPost, "1", "")
	h.Run(ctx)
	require.Equal(t, 429, w.Code)
	require.Equal(t, "27", w.Header().Get("Retry-After"))
	require.Contains(t, w.Body.String(), `"retry_after_seconds":"27"`)
	require.Contains(t, w.Body.String(), "27 秒")
}

func TestGroupEvaluationGuardDisabledAndMissingUser(t *testing.T) {
	h, _, _ := evaluationHandlerFixture()
	ctx, w := evalContext(http.MethodGet, "1", "")
	h.Guard(ctx)
	require.Equal(t, 404, w.Code)
	require.True(t, ctx.IsAborted())
	ctx, w = evalContext(http.MethodGet, "1", "")
	ctx.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{})
	h.Get(ctx)
	require.Equal(t, 401, w.Code)
}

func TestGroupEvaluationRequiresDurableEncryptionForNewKeys(t *testing.T) {
	h, s, _ := evaluationHandlerFixture()
	cfg := &config.Config{}
	h.settings = service.NewSettingService(nil, cfg)
	ctx, w := evalContext(http.MethodPut, "1", `{"api_key":"write-only-value"}`)
	h.Save(ctx)
	require.Equal(t, 400, w.Code)
	require.Contains(t, w.Body.String(), "TOTP_ENCRYPTION_KEY")
	require.Nil(t, s.saved)
	ctx, w = evalContext(http.MethodPut, "1", `{"clear_api_key":true}`)
	h.Save(ctx)
	require.Equal(t, 200, w.Code)
	cfg.Totp.EncryptionKeyConfigured = true
	ctx, w = evalContext(http.MethodPut, "1", `{"api_key":"write-only-value"}`)
	h.Save(ctx)
	require.Equal(t, 200, w.Code)
	require.NotContains(t, w.Body.String(), s.saved.APIKey)
}

type groupEvaluationSettings struct{ service.SettingRepository }

func (*groupEvaluationSettings) GetValue(_ context.Context, key string) (string, error) {
	if key != service.SettingKeyAPIBaseURL {
		return "", service.ErrSettingNotFound
	}
	return " https://site.example/v1 ", nil
}

func (*groupEvaluationSettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{service.SettingKeyChannelMonitorEnabled: "false"}, nil
}

func TestGroupEvaluationSiteSettingsAndRestrictedGuard(t *testing.T) {
	t.Setenv("CHANSHUI_API_BASE_URL", "https://audit.example/")
	settings := service.NewSettingService(&groupEvaluationSettings{}, &config.Config{})
	h := NewGroupEvaluationHandler(nil, nil, settings, nil)
	defer h.Stop()
	require.Equal(t, "https://site.example/v1", h.store.DefaultBaseURL(t.Context()))
	require.Equal(t, "https://audit.example", h.client.BaseURL())
	ctx, w := evalContext(http.MethodGet, "1", "")
	h.Guard(ctx)
	require.Equal(t, 404, w.Code)
	require.True(t, ctx.IsAborted())
	ctx, w = evalContext(http.MethodGet, "1", "")
	ctx.Request = ctx.Request.WithContext(adminaccess.WithPrincipal(ctx.Request.Context(), &adminaccess.Principal{}))
	h.Guard(ctx)
	require.Equal(t, 403, w.Code)
	require.True(t, ctx.IsAborted())
	require.ErrorIs(t, h.runner.Start(t.Context(), 1, false, groupeval.RunRequest{}), groupeval.ErrDisabled)
}
