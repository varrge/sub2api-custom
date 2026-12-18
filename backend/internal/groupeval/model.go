// Package groupeval implements administrator-funded group diagnostics.
package groupeval

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const HistoryLimit = 10

var (
	ErrInvalid     = errors.New("invalid evaluation configuration")
	ErrNotFound    = errors.New("group evaluation not found")
	ErrConflict    = errors.New("evaluation configuration changed")
	ErrBusy        = errors.New("evaluation is already running or capacity is busy")
	ErrDisabled    = errors.New("group evaluation is disabled")
	ErrBudget      = errors.New("daily evaluation request limit reached")
	ErrRateLimited = errors.New("evaluation creation rate limited")
)

type RateLimitStatus struct {
	CooldownSeconds int        `json:"cooldown_seconds"`
	NextAllowedAt   *time.Time `json:"next_allowed_at"`
}

type RunRequest struct {
	Preset   string   `json:"preset,omitempty"`
	Sections []string `json:"sections,omitempty"`
}

type Config struct {
	GroupID         int64      `json:"group_id"`
	GroupName       string     `json:"group_name"`
	GroupPlatform   string     `json:"group_platform"`
	Revision        int64      `json:"revision"`
	Enabled         bool       `json:"enabled"`
	Automatic       bool       `json:"automatic"`
	IntervalSeconds int        `json:"interval_seconds"`
	DailyLimit      int        `json:"daily_limit"`
	UsedRequests    int        `json:"used_requests"`
	BaseURL         string     `json:"base_url"`
	HasAPIKey       bool       `json:"has_api_key"`
	APIKeyMasked    string     `json:"api_key_masked"`
	APIKey          string     `json:"api_key,omitempty"`
	ClearAPIKey     bool       `json:"clear_api_key,omitempty"`
	Model           string     `json:"model"`
	Protocol        string     `json:"protocol"`
	TimeoutSeconds  int        `json:"timeout_seconds"`
	Preset          string     `json:"preset"`
	Sections        []string   `json:"sections"`
	ClaudeDeep      bool       `json:"claude_deep"`
	ForceCache      bool       `json:"force_cache"`
	Conversation    bool       `json:"conversation"`
	Pelican         bool       `json:"pelican"`
	IQVisionOnly    bool       `json:"iq_vision_only"`
	ShowReportLink  bool       `json:"show_report_link"`
	LastRunAt       *time.Time `json:"last_run_at"`
	NextRunAt       *time.Time `json:"next_run_at"`
	Running         bool       `json:"running"`
	Summary         Summary    `json:"summary"`
}

// Keep write-only fields out of responses even if a caller serializes a PUT input.
func (c Config) MarshalJSON() ([]byte, error) {
	type output Config
	c.APIKey, c.ClearAPIKey = "", false
	return json.Marshal(output(c))
}

func DefaultConfig(id int64, name string) Config {
	return Config{
		GroupID: id, GroupName: name, IntervalSeconds: 3600, DailyLimit: 24,
		Protocol: "auto", TimeoutSeconds: 360, Preset: "fast", Sections: []string{}, ShowReportLink: true,
	}
}

func validBaseURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(raw, "?#\\ \t\r\n")
}

func IsClaudeModel(model string) bool { return strings.HasPrefix(strings.ToLower(model), "claude-") }

func validateOptions(model, protocol string, timeout int, preset string, sections []string) error {
	if !utf8.ValidString(model) || len(model) > 200 || strings.ContainsAny(model, "\r\n\x00") || timeout < 10 || timeout > 600 {
		return ErrInvalid
	}
	switch protocol {
	case "auto", "chat", "anthropic", "openai":
	default:
		return ErrInvalid
	}
	switch preset {
	case "", "fast", "standard", "deep":
	default:
		return ErrInvalid
	}
	thinkingOnly := len(sections) > 0
	for _, section := range sections {
		switch section {
		case "all":
			if len(sections) != 1 {
				return ErrInvalid
			}
			return nil
		case "thinking":
			continue
		case "fingerprint", "injection", "cache", "tools", "web", "tokenizer", "identity_signals", "knowledge", "token_inflation", "deepseek_official", "kimi_kvv", "gpt_official", "iq", "vision", "pelican":
			thinkingOnly = false
		default:
			return ErrInvalid
		}
	}
	if thinkingOnly && !IsClaudeModel(model) {
		return ErrInvalid
	}
	return nil
}

func (c *Config) Validate() error {
	if c.GroupID <= 0 || c.Revision < 0 || c.IntervalSeconds < 60 || c.IntervalSeconds > 86400 || c.DailyLimit < 1 || c.DailyLimit > 200 ||
		strings.ContainsAny(c.Model, "\r\n\x00") || strings.ContainsAny(c.APIKey, "\r\n\x00") || !utf8.ValidString(c.APIKey) || (c.APIKey != "" && c.ClearAPIKey) {
		return ErrInvalid
	}
	c.Model = strings.TrimSpace(c.Model)
	c.APIKey = strings.TrimSpace(c.APIKey)
	c.BaseURL = strings.TrimSpace(c.BaseURL)
	if (c.BaseURL != "" && (!validBaseURL(c.BaseURL) || len(c.BaseURL) > 500)) || ((c.Enabled || c.Automatic) && c.Model == "") {
		return ErrInvalid
	}
	if c.Sections == nil {
		c.Sections = []string{}
	}
	return validateOptions(c.Model, c.Protocol, c.TimeoutSeconds, c.Preset, c.Sections)
}

type Summary struct {
	TotalRuns                int        `json:"total_runs"`
	CompletedRuns            int        `json:"completed_runs"`
	ErrorRuns                int        `json:"error_runs"`
	LatestStatus             string     `json:"latest_status"`
	LatestAt                 *time.Time `json:"latest_at"`
	LatestMode               string     `json:"latest_mode"`
	LatestScore              *int       `json:"latest_score"`
	LatestMax                *int       `json:"latest_max"`
	PreviousScore            *int       `json:"previous_score"`
	LatestCapabilityScore    *int       `json:"latest_capability_score"`
	LatestCapabilityMax      *int       `json:"latest_capability_max"`
	LatestInflationStatus    string     `json:"latest_inflation_status"`
	LatestInputInflationPct  *float64   `json:"latest_input_inflation_pct"`
	LatestOutputInflationPct *float64   `json:"latest_output_inflation_pct"`
	LatestHasCert            bool       `json:"latest_has_cert"`
	LatestCertNo             string     `json:"latest_cert_no"`
	LatestPreset             string     `json:"latest_preset"`
	LatestReportURL          string     `json:"latest_report_url"`
}

func (c Config) PublicSummary() Summary {
	s := c.Summary
	if !c.ShowReportLink {
		s.LatestHasCert, s.LatestCertNo, s.LatestReportURL = false, "", ""
	}
	return s
}

func (c Config) Public() map[string]any {
	return map[string]any{
		"group_id": c.GroupID, "group_name": c.GroupName, "group_platform": c.GroupPlatform, "enabled": c.Enabled,
		"automatic": c.Automatic, "interval_seconds": c.IntervalSeconds, "model": c.Model, "protocol": c.Protocol,
		"preset": c.Preset, "sections": c.Sections, "show_report_link": c.ShowReportLink, "last_run_at": c.LastRunAt,
		"next_run_at": c.NextRunAt, "running": c.Running, "summary": c.PublicSummary(),
	}
}

type AuditRecord struct {
	ID              int64           `json:"id"`
	GroupID         int64           `json:"group_id"`
	AuditID         string          `json:"audit_id"`
	ReportID        string          `json:"report_id"`
	ReportURL       string          `json:"report_url"`
	PollURL         string          `json:"-"`
	Status          string          `json:"status"`
	Model           string          `json:"model"`
	Protocol        string          `json:"protocol"`
	Preset          string          `json:"preset"`
	Sections        []string        `json:"sections"`
	Skipped         json.RawMessage `json:"skipped"`
	TotalMode       string          `json:"total_mode"`
	TotalScore      *int            `json:"total_score"`
	TotalMax        *int            `json:"total_max"`
	CapabilityScore *int            `json:"capability_score"`
	CapabilityMax   *int            `json:"capability_max"`
	Verdict         json.RawMessage `json:"verdict"`
	Probes          json.RawMessage `json:"probes"`
	Cert            json.RawMessage `json:"cert"`
	Error           string          `json:"error"`
	DurationMS      int64           `json:"duration_ms"`
	ExpiresAt       *time.Time      `json:"expires_at"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

func (r AuditRecord) PublicAuditRecord(showReportLink bool) AuditRecord {
	r.PollURL = ""
	if !showReportLink {
		// The public API can use the same ID for an audit and its report.
		r.AuditID, r.ReportID, r.ReportURL, r.Cert = "", "", "", nil
	}
	return r
}

type score struct {
	Mode  string `json:"mode"`
	Score *int   `json:"score"`
	Max   *int   `json:"max"`
}

func (r *AuditRecord) applyPoll(p AuditPollResponse) error {
	if p.ReportID != "" && r.ReportID != "" && !strings.EqualFold(p.ReportID, r.ReportID) {
		return errResponse
	}
	var verdict struct {
		Total      score `json:"total"`
		Capability score `json:"capability"`
	}
	if err := json.Unmarshal(p.Verdict, &verdict); err != nil {
		return err
	}
	r.TotalMode, r.TotalScore, r.TotalMax = verdict.Total.Mode, verdict.Total.Score, verdict.Total.Max
	r.CapabilityScore, r.CapabilityMax = verdict.Capability.Score, verdict.Capability.Max
	r.Status, r.Verdict, r.Probes, r.Cert = p.Status, p.Verdict, p.Probes, p.Cert
	if p.ReportID != "" {
		r.ReportID = p.ReportID
	}
	if p.ReportURL != "" {
		r.ReportURL = p.ReportURL
	}
	if p.ExpiresAt > 0 {
		r.ExpiresAt = new(time.Unix(p.ExpiresAt, 0))
	}
	return nil
}

// Records are ordered newest first. Failed and unfinished runs do not break score deltas.
func summarize(records []AuditRecord) Summary {
	var s Summary
	if len(records) == 0 {
		return s
	}
	latest := records[0]
	s.LatestStatus, s.LatestAt, s.LatestPreset, s.LatestReportURL = latest.Status, &latest.CreatedAt, latest.Preset, latest.ReportURL
	var cert struct {
		Number string `json:"cert_no"`
	}
	if json.Unmarshal(latest.Cert, &cert) == nil && string(latest.Cert) != "null" {
		s.LatestHasCert, s.LatestCertNo = true, cert.Number
	}
	var details struct {
		Inflation struct {
			Status string   `json:"status"`
			Input  *float64 `json:"input_inflation_pct"`
			Output *float64 `json:"output_inflation_pct"`
		} `json:"token_inflation"`
	}
	if json.Unmarshal(latest.Verdict, &details) == nil {
		s.LatestInflationStatus = details.Inflation.Status
		s.LatestInputInflationPct, s.LatestOutputInflationPct = details.Inflation.Input, details.Inflation.Output
	}
	for _, r := range records[:min(HistoryLimit, len(records))] {
		s.TotalRuns++
		switch r.Status {
		case "done", "partial":
			s.CompletedRuns++
			if r.TotalScore != nil {
				if s.LatestScore == nil {
					s.LatestMode, s.LatestScore, s.LatestMax = r.TotalMode, r.TotalScore, r.TotalMax
					s.LatestCapabilityScore, s.LatestCapabilityMax = r.CapabilityScore, r.CapabilityMax
				} else if s.PreviousScore == nil {
					s.PreviousScore = r.TotalScore
				}
			}
		case "error", "cancelled":
			s.ErrorRuns++
		}
	}
	return s
}
