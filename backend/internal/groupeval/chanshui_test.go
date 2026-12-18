package groupeval

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const acceptedAudit = `{
  "id": "audit-1",
  "report_id": "0123456789abcdef",
  "report_url": "/history?id=0123456789abcdef",
  "status": "queued",
  "sections": [
    "iq"
  ],
  "skipped": [
    {
      "id": "thinking"
    }
  ],
  "poll_url": "/api/v1/audits/audit-1",
  "expires_at": 1798804800
}`
const completeAudit = `{
  "id": "audit-1",
  "status": "partial",
  "model": "test-model",
  "report_id": "0123456789abcdef",
  "report_url": "/history?id=0123456789abcdef",
  "created_at": "2026-12-13T12:00:00Z",
  "expires_at": 1798804800,
  "cert": {
    "cert_no": "CS-EXAMPLE",
    "sig": "abcde123"
  },
  "probes": [
    {
      "id": "iq",
      "status": "done"
    }
  ],
  "verdict": {
    "total": {
      "mode": "ability",
      "score": 0,
      "max": 100
    },
    "capability": {
      "score": 67,
      "max": 100
    },
    "token_inflation": {
      "status": "normal",
      "input_inflation_pct": 6.4,
      "output_inflation_pct": 8.1
    }
  }
}`

// Use httptest's in-memory network so no test requires permission to bind a port.
func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewTestServer(t, handler)
	transport := server.Client().Transport
	client := NewClient(server.URL + "/")
	client.http.Transport = transport
	return client
}

func testRequest() CreateAuditRequest {
	return CreateAuditRequest{Model: "test-model", APIKey: uuid.NewString(), BaseURL: "https://upstream.example/v1", Protocol: "auto", Timeout: 360}
}

func TestChanshuiContract(t *testing.T) {
	ctx := t.Context()
	req := testRequest()
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.Header.Get("Authorization"))
		assert.Empty(t, r.Header.Get("X-API-Key"))
		assert.NotContains(t, r.URL.String(), req.APIKey)
		switch r.URL.Path {
		case auditsPath:
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
			var payload map[string]any
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
			assert.True(t, payload["api_key"] == req.APIKey)
			delete(payload, "api_key")
			assert.Equal(t, map[string]any{"base_url": req.BaseURL, "model": req.Model, "protocol": "auto", "timeout": float64(360), "preset": "fast"}, payload)
			w.WriteHeader(202)
			_, _ = io.WriteString(w, acceptedAudit)
		case auditsPath + "/audit-1":
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Empty(t, r.URL.RawQuery)
			assert.Zero(t, r.ContentLength)
			_, _ = io.WriteString(w, completeAudit)
		case "/api/reports/0123456789abcdef/verify":
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "sig=abcde123", r.URL.RawQuery)
			_, _ = io.WriteString(w, `{"verified":true,"tampered":false,"superseded":true,"issuer":"example","cert_no":"CS-EXAMPLE","report_id":"0123456789abcdef","model":"test-model","score":41,"original_score":96,"mode":"channel","scoring_version":"b","original_scoring_version":"a","rescored_at":"2026-12-15T02:00:00Z","issued_at":"2026-12-13T12:00:00Z","expires_at":1798804800,"sig":"abcde123","verify_url":"/history?id=0123456789abcdef"}`)
		default:
			t.Error("unexpected HTTP path")
			w.WriteHeader(404)
		}
	})
	created, err := client.CreateAudit(ctx, req)
	require.NoError(t, err)
	require.Equal(t, client.BaseURL()+"/history?id=0123456789abcdef", created.ReportURL)
	require.JSONEq(t, `[{"id":"thinking"}]`, string(created.Skipped))
	poll, err := client.PollAudit(ctx, created.PollURL)
	require.NoError(t, err)
	require.Equal(t, "partial", poll.Status)
	require.Equal(t, created.ReportURL, poll.ReportURL)
	require.Equal(t, 2026, poll.CreatedAt.Year())
	result, err := client.VerifyReport(ctx, poll.ReportID, "abcde123")
	require.NoError(t, err)
	require.True(t, result.Verified)
	require.True(t, result.Superseded)
	require.False(t, result.Tampered)
	require.Equal(t, 41., *result.Score)
	require.Equal(t, 96., *result.OriginalScore)
	require.Equal(t, "a", result.OriginalScoringVersion)
	require.Equal(t, poll.ReportURL, result.VerifyURL)
}

func TestChanshuiSelectionAndFlags(t *testing.T) {
	req := testRequest()
	req.Preset = "deep"
	req.ClaudeDeep, req.ForceCache, req.Pelican, req.Conversation, req.IQVisionOnly = true, true, true, true, true
	for _, sections := range [][]string{nil, {"all"}, {"iq", "vision"}} {
		req.Sections = sections
		b, err := req.payload()
		require.NoError(t, err)
		var body map[string]any
		require.NoError(t, json.Unmarshal(b, &body))
		delete(body, "api_key")
		for _, key := range []string{"claude_deep", "force_cache"} {
			require.NotContains(t, body, key)
		}
		for _, key := range []string{"pelican", "conversation", "iq_vision_only"} {
			require.Equal(t, true, body[key])
		}
		switch len(sections) {
		case 0:
			require.Equal(t, "deep", body["preset"])
			require.NotContains(t, body, "sections")
		case 1:
			require.Equal(t, "all", body["sections"])
			require.NotContains(t, body, "preset")
		case 2:
			require.Equal(t, []any{"iq", "vision"}, body["sections"])
			require.NotContains(t, body, "preset")
		}
	}
	req.Model = "ClAuDe-example"
	req.Sections = []string{"thinking"}
	b, err := req.payload()
	require.NoError(t, err)
	require.Contains(t, string(b), `"claude_deep":true`)
	require.Contains(t, string(b), `"force_cache":true`)
}

func TestChanshuiLocalValidation(t *testing.T) {
	client := testClient(t, func(http.ResponseWriter, *http.Request) { t.Error("invalid request was sent") })
	for _, mutate := range []func(*CreateAuditRequest){
		func(r *CreateAuditRequest) { r.Model = "" },
		func(r *CreateAuditRequest) { r.Model = "\xff" },
		func(r *CreateAuditRequest) { r.Model = "a\n" },
		func(r *CreateAuditRequest) { r.Model = "a\x00" },
		func(r *CreateAuditRequest) { r.BaseURL = "ftp://invalid" },
		func(r *CreateAuditRequest) { r.APIKey = "" },
		func(r *CreateAuditRequest) { r.Protocol = "invalid" },
		func(r *CreateAuditRequest) { r.Preset = "invalid" },
		func(r *CreateAuditRequest) { r.Timeout = 9 },
		func(r *CreateAuditRequest) { r.Timeout = 601 },
		func(r *CreateAuditRequest) { r.Sections = []string{"all", "chat"} },
		func(r *CreateAuditRequest) { r.Sections = []string{"thinking"} },
		func(r *CreateAuditRequest) { r.Sections = []string{"unsupported"} },
		func(r *CreateAuditRequest) { r.Sections = []string{"thinking", "thinking"} },
	} {
		req := testRequest()
		mutate(&req)
		_, err := client.CreateAudit(t.Context(), req)
		require.ErrorIs(t, err, ErrInvalid)
	}
	for _, path := range []string{"", "/api/v1/audits/", "//host/api/v1/audits/id", "https://host/api/v1/audits/id", auditsPath + "/../other", auditsPath + "/%2e%2e", auditsPath + "/id?redirect=other", auditsPath + "/a\\b", auditsPath + "/a%2fb"} {
		_, err := client.PollAudit(t.Context(), path)
		require.ErrorIs(t, err, ErrInvalid)
	}
	for _, id := range []string{"abcd", "0123456789abcdef/other", strings.Repeat("0", 65), "xyz3456789abcdef"} {
		_, err := client.VerifyReport(t.Context(), id, "")
		require.ErrorIs(t, err, ErrInvalid)
	}
	for _, sig := range []string{"abc", "abcde123#", strings.Repeat("0", 65)} {
		_, err := client.VerifyReport(t.Context(), "0123456789abcdef", sig)
		require.ErrorIs(t, err, ErrInvalid)
	}
}

func TestChanshuiHTTPFailuresAndRetryAfter(t *testing.T) {
	for i, tc := range []struct {
		code   int
		header string
		want   int
	}{{429, "0", 1}, {429, "12", 12}, {503, "9999", 600}, {503, "", 60}, {429, "bad", 60}, {400, "", 0}, {500, "", 0}, {307, "", 0}, {308, "", 0}} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			req := testRequest()
			var calls atomic.Int32
			client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Retry-After", tc.header)
				w.Header().Set("Location", "/forbidden")
				w.WriteHeader(tc.code)
				_, _ = io.WriteString(w, req.APIKey)
			})
			_, err := client.CreateAudit(t.Context(), req)
			require.Error(t, err)
			require.Equal(t, int32(1), calls.Load())
			require.NotContains(t, err.Error(), req.APIKey)
			if tc.want != 0 {
				var rate *RateLimitError
				require.ErrorAs(t, err, &rate)
				require.ErrorIs(t, err, ErrRateLimited)
				require.Equal(t, tc.want, rate.RetryAfter)
				require.Equal(t, tc.code, rate.StatusCode)
			}
		})
	}
	for _, code := range []int{404, 410, 409} {
		client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Empty(t, r.URL.RawQuery)
			w.WriteHeader(code)
			_, _ = io.WriteString(w, `{"status":"queued","error":"do not reflect"}`)
		})
		if code != 409 {
			_, err := client.PollAudit(t.Context(), auditsPath+"/x")
			require.ErrorIs(t, err, ErrNotFound)
		}
		result, err := client.VerifyReport(t.Context(), "0123456789abcdef", "")
		require.NoError(t, err)
		require.False(t, result.Verified)
		require.NotEmpty(t, result.Error)
		require.NotContains(t, result.Error, "do not reflect")
		if code == 409 {
			require.Equal(t, "queued", result.Status)
		}
	}
}

func TestChanshuiUntrustedResponses(t *testing.T) {
	req := testRequest()
	for _, body := range []string{
		strings.Replace(acceptedAudit, "/history?", "https://elsewhere.example/history?", 1),
		strings.Replace(acceptedAudit, "/history?", "//elsewhere.example/history?", 1),
		strings.Replace(acceptedAudit, "/api/v1/audits/audit-1", "/api/v1/audits/../id", 1),
		strings.Replace(acceptedAudit, "thinking", req.APIKey, 1),
		strings.Replace(acceptedAudit, "thinking", strings.ReplaceAll(req.APIKey, "-", `\u002d`), 1),
		strings.Replace(acceptedAudit, "queued", "unexpected", 1), "{", "null",
	} {
		client := testClient(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(202); _, _ = io.WriteString(w, body) })
		_, err := client.CreateAudit(t.Context(), req)
		require.ErrorIs(t, err, errResponse)
		require.NotContains(t, err.Error(), req.APIKey)
	}
	for _, body := range []string{
		completeAudit + strings.Repeat(" ", maxResponseBytes),
		`{"status":"done","probes":{}}`,
		`{"status":"running","verdict":[]}`,
		`{"status":"done","report_url":"javascript:bad"}`,
		`{"status":"done","cert":[]}`,
		`{"status":"done","cert":{"verify_url":"https://elsewhere.example/history"}}`,
		`{"status":"done","verdict":{"api_key":"hidden"}}`,
	} {
		client := testClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) })
		_, err := client.PollAudit(t.Context(), auditsPath+"/x")
		require.ErrorIs(t, err, errResponse)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	client := testClient(t, func(http.ResponseWriter, *http.Request) { t.Error("cancelled request dispatched") })
	_, err := client.CreateAudit(ctx, req)
	require.ErrorIs(t, err, context.Canceled)
}

func TestChanshuiBaseURL(t *testing.T) {
	t.Setenv("CHANSHUI_API_BASE_URL", "")
	require.Equal(t, defaultChanshuiBase, NewClient("").BaseURL())
	t.Setenv("CHANSHUI_API_BASE_URL", "https://audit.example/")
	require.Equal(t, "https://audit.example", NewClient("").BaseURL())
	client := NewClient("http://service.example/")
	require.Equal(t, "http://service.example", client.BaseURL())
	u, err := client.reportURL("http://service.example/history?id=1")
	require.NoError(t, err)
	require.Equal(t, "http://service.example/history?id=1", u)
	for _, raw := range []string{"https://service.example/history", "http://a@service.example/history", "//external.example", "/\\external.example", "relative"} {
		_, err = client.reportURL(raw)
		require.Error(t, err)
	}
	require.Empty(t, NewClient("http://user@audit.example").BaseURL())
}

func TestChanshuiRejectsMismatchedReports(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"verified":true,"report_id":"cccccccccccccccc"}`)
	})
	verified, err := client.VerifyReport(t.Context(), "0123456789abcdef", "")
	require.ErrorIs(t, err, errResponse)
	require.False(t, verified.Verified)
	record := AuditRecord{ReportID: "0123456789abcdef"}
	require.ErrorIs(t, record.applyPoll(AuditPollResponse{ReportID: "cccccccccccccccc", Verdict: json.RawMessage(`{}`)}), errResponse)
	require.Equal(t, "0123456789abcdef", record.ReportID)
}

func TestChanshuiAcceptsNullOptionalJSONFieldsAndNewSections(t *testing.T) {
	req := testRequest()
	req.IQVisionOnly = true
	req.Sections = []string{"tokenizer", "identity_signals", "iq", "vision"}
	payload, err := req.payload()
	require.NoError(t, err)
	require.Contains(t, string(payload), `"tokenizer"`)
	require.Contains(t, string(payload), `"identity_signals"`)

	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case auditsPath:
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{
				"id":"b6c1d0e29f4a4780a1b2c3d4e5f60718",
				"report_id":"b6c1d0e29f4a4780a1b2c3d4e5f60718",
				"status":"queued",
				"sections":["iq","vision"],
				"skipped":null,
				"poll_url":"/api/v1/audits/b6c1d0e29f4a4780a1b2c3d4e5f60718",
				"report_url":"/history?id=b6c1d0e29f4a4780a1b2c3d4e5f60718",
				"expires_at":1798804800
			}`)
		case auditsPath + "/b6c1d0e29f4a4780a1b2c3d4e5f60718":
			_, _ = io.WriteString(w, `{
				"id":"b6c1d0e29f4a4780a1b2c3d4e5f60718",
				"report_id":"b6c1d0e29f4a4780a1b2c3d4e5f60718",
				"report_url":"/history?id=b6c1d0e29f4a4780a1b2c3d4e5f60718",
				"status":"running",
				"model":"gpt-6.3-astra",
				"created_at":"2026-12-18T08:02:18Z",
				"expires_at":1798804800,
				"probes":null,
				"verdict":null,
				"cert": null
			}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	created, err := client.CreateAudit(t.Context(), req)
	require.NoError(t, err)
	require.JSONEq(t, `[]`, string(created.Skipped))

	poll, err := client.PollAudit(t.Context(), created.PollURL)
	require.NoError(t, err)
	require.JSONEq(t, `[]`, string(poll.Probes))
	require.JSONEq(t, `{}`, string(poll.Verdict))
	require.Nil(t, poll.Cert)

	// Non-null wrong JSON types must still be rejected with a static diagnostic reason.
	badClient := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"id":"audit-1","report_id":"0123456789abcdef","report_url":"/history?id=0123456789abcdef","status":"queued","sections":["iq"],"skipped":{},"poll_url":"/api/v1/audits/audit-1","expires_at":1798804800}`)
	})
	_, err = badClient.CreateAudit(t.Context(), req)
	require.ErrorIs(t, err, errResponse)
	require.Equal(t, "invalid_skipped_json", safeAuditErrorReason(err))
}
