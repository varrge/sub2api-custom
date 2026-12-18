package groupeval

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	defaultChanshuiBase = "https://chanshui.dev"
	auditsPath          = "/api/v1/audits"
	maxResponseBytes    = 4 << 20
)

var (
	reportIDPattern  = regexp.MustCompile(`^[a-fA-F0-9]{16,64}$`)
	signaturePattern = regexp.MustCompile(`^[a-fA-F0-9]{8,64}$`)
	pollPathPattern  = regexp.MustCompile(`^/api/v1/audits/[a-zA-Z0-9_-]{1,64}$`)
	errResponse      = errors.New("invalid audit service response")
	errUnavailable   = errors.New("audit service unavailable")
)

type diagnosticError struct {
	base   error
	reason string
	status int
}

func (e *diagnosticError) Error() string { return e.base.Error() }
func (e *diagnosticError) Unwrap() error { return e.base }

func diagErr(base error, reason string, status int) error {
	return &diagnosticError{base: base, reason: reason, status: status}
}

func normalizeJSONField(raw json.RawMessage, fallback string) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		if fallback == "" {
			return nil
		}
		return json.RawMessage(fallback)
	}
	return trimmed
}

type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string) *Client {
	if baseURL == "" {
		baseURL = strings.TrimSpace(os.Getenv("CHANSHUI_API_BASE_URL"))
	}
	if baseURL == "" {
		baseURL = defaultChanshuiBase
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if !validBaseURL(baseURL) {
		baseURL = ""
	}
	return &Client{baseURL: baseURL, http: &http.Client{
		Timeout: 30 * time.Second,
		// A 307 or 308 must never forward the credential-bearing POST.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *Client) BaseURL() string { return c.baseURL }

type RateLimitError struct {
	StatusCode int
	RetryAfter int // seconds
	Message    string
}

func (e *RateLimitError) Error() string { return e.Message }
func (e *RateLimitError) Unwrap() error { return ErrRateLimited }

func limited(code int, seconds int) *RateLimitError {
	return &RateLimitError{StatusCode: code, RetryAfter: seconds, Message: fmt.Sprintf("检测创建过于频繁，请在 %d 秒后重试", seconds)}
}

func retryAfter(value string) int {
	seconds, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 60
	}
	return min(600, max(1, seconds))
}

type CreateAuditRequest struct {
	BaseURL      string   `json:"base_url"`
	APIKey       string   `json:"api_key"`
	Model        string   `json:"model"`
	Protocol     string   `json:"protocol"`
	Timeout      int      `json:"timeout"`
	Preset       string   `json:"preset,omitempty"`
	Sections     []string `json:"-"`
	ClaudeDeep   bool     `json:"claude_deep,omitempty"`
	ForceCache   bool     `json:"force_cache,omitempty"`
	Conversation bool     `json:"conversation,omitempty"`
	Pelican      bool     `json:"pelican,omitempty"`
	IQVisionOnly bool     `json:"iq_vision_only,omitempty"`
}

func (req CreateAuditRequest) payload() ([]byte, error) {
	if !validBaseURL(req.BaseURL) || strings.TrimSpace(req.APIKey) == "" || strings.TrimSpace(req.Model) == "" {
		return nil, ErrInvalid
	}
	if err := validateOptions(req.Model, req.Protocol, req.Timeout, req.Preset, req.Sections); err != nil {
		return nil, err
	}
	var sections any
	if len(req.Sections) > 0 {
		req.Preset = ""
		sections = req.Sections
		if req.Sections[0] == "all" {
			sections = "all"
		}
	} else if req.Preset == "" {
		req.Preset = "fast"
	}
	if !IsClaudeModel(req.Model) {
		req.ClaudeDeep, req.ForceCache = false, false
	}
	return json.Marshal(struct {
		CreateAuditRequest
		Sections any `json:"sections,omitempty"`
	}{req, sections})
}

type CreateAuditResponse struct {
	ID        string          `json:"id"`
	ReportID  string          `json:"report_id"`
	Status    string          `json:"status"`
	Sections  []string        `json:"sections"`
	Skipped   json.RawMessage `json:"skipped"`
	PollURL   string          `json:"poll_url"`
	ReportURL string          `json:"report_url"`
	ExpiresAt int64           `json:"expires_at"`
}

type AuditPollResponse struct {
	ID        string          `json:"id"`
	ReportID  string          `json:"report_id"`
	ReportURL string          `json:"report_url"`
	Status    string          `json:"status"`
	Model     string          `json:"model"`
	CreatedAt time.Time       `json:"created_at"`
	ExpiresAt int64           `json:"expires_at"`
	Cert      json.RawMessage `json:"cert"`
	Probes    json.RawMessage `json:"probes"`
	Verdict   json.RawMessage `json:"verdict"`
}

type VerifyReportResult struct {
	Verified               bool     `json:"verified"`
	Tampered               bool     `json:"tampered"`
	Superseded             bool     `json:"superseded"`
	Issuer                 string   `json:"issuer"`
	CertNo                 string   `json:"cert_no"`
	ReportID               string   `json:"report_id"`
	Model                  string   `json:"model"`
	Score                  *float64 `json:"score"`
	OriginalScore          *float64 `json:"original_score"`
	Mode                   string   `json:"mode"`
	ScoringVersion         string   `json:"scoring_version"`
	OriginalScoringVersion string   `json:"original_scoring_version"`
	RescoredAt             string   `json:"rescored_at"`
	IssuedAt               string   `json:"issued_at"`
	ExpiresAt              int64    `json:"expires_at"`
	Sig                    string   `json:"sig"`
	VerifyURL              string   `json:"verify_url"`
	Status                 string   `json:"status"`
	Error                  string   `json:"error"`
}

func validStatus(status string) bool {
	switch status {
	case "queued", "running", "done", "partial", "cancelled":
		return true
	}
	return false
}

func (c *Client) reportURL(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || strings.HasPrefix(raw, "//") || strings.ContainsAny(raw, "\\\r\n\t ") {
		return "", errResponse
	}
	if strings.HasPrefix(raw, "/") {
		raw = c.baseURL + raw
	} else {
		base, err := url.Parse(c.baseURL)
		if err != nil || u.Scheme != base.Scheme || !strings.EqualFold(u.Host, base.Host) {
			return "", errResponse
		}
	}
	if len(raw) > 512 {
		return "", errResponse
	}
	return raw, nil
}

// Raw probes, verdicts and skipped entries are persisted. Check decoded strings
// too, so a reflected key cannot get through via JSON escapes.
func safeResponse(data []byte, key string) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	for {
		token, err := d.Token()
		if err != nil {
			return err == io.EOF
		}
		if text, ok := token.(string); ok && (strings.EqualFold(text, "api_key") || strings.ContainsRune(text, 0) || (key != "" && strings.Contains(text, key))) {
			return false
		}
	}
}

// Response bodies and transport errors can contain credentials. Never
// propagate them as user-facing or persisted errors.
func (c *Client) do(ctx context.Context, path string, body []byte, key string, dst any, beforeSend func() error) error {
	if c.baseURL == "" {
		return ErrInvalid
	}
	method, expected := http.MethodGet, http.StatusOK
	var reader io.Reader
	if body != nil {
		method, expected, reader = http.MethodPost, http.StatusAccepted, bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return ErrInvalid
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if beforeSend != nil {
		if err = beforeSend(); err != nil {
			return err
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return diagErr(errUnavailable, "transport_error", 0)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		return limited(resp.StatusCode, retryAfter(resp.Header.Get("Retry-After")))
	case http.StatusBadRequest:
		return diagErr(ErrInvalid, "bad_request", resp.StatusCode)
	case http.StatusNotFound, http.StatusGone:
		return diagErr(ErrNotFound, "not_found", resp.StatusCode)
	case http.StatusConflict:
		if result, ok := dst.(*VerifyReportResult); ok {
			var pending struct {
				Status string `json:"status"`
			}
			if json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&pending) == nil &&
				(pending.Status == "queued" || pending.Status == "running") {
				result.Status = pending.Status
			}
		}
		return diagErr(ErrConflict, "conflict", resp.StatusCode)
	}
	if resp.StatusCode != expected {
		return diagErr(errUnavailable, "unexpected_status", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return diagErr(errResponse, "read_body_error", resp.StatusCode)
	}
	if len(data) > maxResponseBytes {
		return diagErr(errResponse, "response_too_large", resp.StatusCode)
	}
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		return diagErr(errResponse, "non_object_json", resp.StatusCode)
	}
	if !safeResponse(data, key) {
		return diagErr(errResponse, "unsafe_response", resp.StatusCode)
	}
	if json.Unmarshal(data, dst) != nil {
		return diagErr(errResponse, "json_decode_error", resp.StatusCode)
	}
	return nil
}

func (c *Client) CreateAudit(ctx context.Context, req CreateAuditRequest) (CreateAuditResponse, error) {
	return c.createAudit(ctx, req, nil)
}

func (c *Client) createAudit(ctx context.Context, req CreateAuditRequest, beforeSend func() error) (CreateAuditResponse, error) {
	body, err := req.payload()
	if err != nil {
		return CreateAuditResponse{}, err
	}
	var out CreateAuditResponse
	if err = c.do(ctx, auditsPath, body, req.APIKey, &out, beforeSend); err != nil {
		return CreateAuditResponse{}, err
	}
	if !pollPathPattern.MatchString(out.PollURL) || out.ID == "" || len(out.ID) > 64 || len(out.ReportID) > 64 || !validStatus(out.Status) {
		return CreateAuditResponse{}, diagErr(errResponse, "invalid_create_fields", http.StatusAccepted)
	}
	out.Skipped = normalizeJSONField(out.Skipped, `[]`)
	if out.Skipped[0] != '[' {
		return CreateAuditResponse{}, diagErr(errResponse, "invalid_skipped_json", http.StatusAccepted)
	}
	out.ReportURL, err = c.reportURL(out.ReportURL)
	if err != nil {
		return CreateAuditResponse{}, diagErr(errResponse, "invalid_report_url", http.StatusAccepted)
	}
	return out, nil
}

func (c *Client) PollAudit(ctx context.Context, pollURL string) (AuditPollResponse, error) {
	return c.pollAudit(ctx, pollURL, "")
}

func (c *Client) pollAudit(ctx context.Context, pollURL, key string) (AuditPollResponse, error) {
	if !pollPathPattern.MatchString(pollURL) {
		return AuditPollResponse{}, ErrInvalid
	}
	var out AuditPollResponse
	if err := c.do(ctx, pollURL, nil, key, &out, nil); err != nil {
		return AuditPollResponse{}, err
	}
	out.Probes = normalizeJSONField(out.Probes, `[]`)
	out.Verdict = normalizeJSONField(out.Verdict, `{}`)
	out.Cert = normalizeJSONField(out.Cert, "")
	if !validStatus(out.Status) || len(out.ReportID) > 64 || out.Probes[0] != '[' || out.Verdict[0] != '{' || (out.Cert != nil && out.Cert[0] != '{') {
		return AuditPollResponse{}, diagErr(errResponse, "invalid_poll_fields", http.StatusOK)
	}
	if out.Cert != nil {
		var cert struct {
			VerifyURL string `json:"verify_url"`
		}
		if json.Unmarshal(out.Cert, &cert) != nil {
			return AuditPollResponse{}, diagErr(errResponse, "invalid_cert_json", http.StatusOK)
		}
		if _, err := c.reportURL(cert.VerifyURL); err != nil {
			return AuditPollResponse{}, diagErr(errResponse, "invalid_cert_verify_url", http.StatusOK)
		}
	}
	report, err := c.reportURL(out.ReportURL)
	if err != nil {
		return AuditPollResponse{}, diagErr(errResponse, "invalid_report_url", http.StatusOK)
	}
	out.ReportURL = report
	return out, nil
}

func (c *Client) VerifyReport(ctx context.Context, reportID, sig string) (VerifyReportResult, error) {
	if !reportIDPattern.MatchString(reportID) || (sig != "" && !signaturePattern.MatchString(sig)) {
		return VerifyReportResult{}, ErrInvalid
	}
	path := "/api/reports/" + reportID + "/verify"
	if sig != "" {
		path += "?sig=" + sig
	}
	var out VerifyReportResult
	err := c.do(ctx, path, nil, "", &out, nil)
	switch {
	case errors.Is(err, ErrNotFound):
		return VerifyReportResult{Error: "报告不存在或已过期"}, nil
	case errors.Is(err, ErrConflict):
		return VerifyReportResult{Status: out.Status, Error: "检测尚未完成，暂未签发证书"}, nil
	case err == nil:
	default:
		return VerifyReportResult{}, err
	}
	if out.ReportID != "" && !strings.EqualFold(out.ReportID, reportID) {
		return VerifyReportResult{}, errResponse
	}
	if out.Error != "" {
		out.Error = "报告验证失败"
	}
	out.VerifyURL, err = c.reportURL(out.VerifyURL)
	return out, err
}
