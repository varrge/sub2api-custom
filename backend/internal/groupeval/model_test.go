package groupeval

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestConfigValidationAndDefaults(t *testing.T) {
	c := DefaultConfig(7, "Group")
	require.NoError(t, c.Validate())
	require.Equal(t, 3600, c.IntervalSeconds)
	require.Equal(t, 24, c.DailyLimit)
	require.Equal(t, "fast", c.Preset)
	require.Equal(t, "auto", c.Protocol)
	require.Equal(t, 360, c.TimeoutSeconds)
	require.True(t, c.ShowReportLink)
	for _, mutate := range []func(*Config){
		func(c *Config) { c.GroupID = 0 },
		func(c *Config) { c.Revision = -1 },
		func(c *Config) { c.Enabled = true },
		func(c *Config) { c.Automatic = true },
		func(c *Config) { c.IntervalSeconds = 59 },
		func(c *Config) { c.IntervalSeconds = 86401 },
		func(c *Config) { c.DailyLimit = 0 },
		func(c *Config) { c.DailyLimit = 201 },
		func(c *Config) { c.Model = strings.Repeat("x", 201) },
		func(c *Config) { c.Model = "\rhidden" },
		func(c *Config) { c.Model = "test\n" },
		func(c *Config) { c.APIKey = "bad\x00" },
		func(c *Config) { c.BaseURL = "https://" },
		func(c *Config) { c.BaseURL = "https://user:pass@host" },
		func(c *Config) { c.BaseURL = "https://host?a=b" },
		func(c *Config) { c.BaseURL = "bad" },
	} {
		candidate := c
		mutate(&candidate)
		require.ErrorIs(t, candidate.Validate(), ErrInvalid)
	}
	c.Model = " Claude-test "
	c.Automatic = true
	c.IntervalSeconds, c.DailyLimit, c.TimeoutSeconds = 60, 1, 10
	c.Sections = strings.Fields("fingerprint injection cache tools web knowledge token_inflation thinking deepseek_official kimi_kvv gpt_official iq vision pelican")
	require.NoError(t, c.Validate())
	require.Equal(t, "Claude-test", c.Model)
	c.IntervalSeconds, c.DailyLimit, c.TimeoutSeconds = 86400, 200, 600
	for _, protocol := range []string{"auto", "anthropic", "openai", "chat"} {
		c.Protocol = protocol
		require.NoError(t, c.Validate())
	}
	require.Equal(t, "***", maskKey("abc"))
	require.Equal(t, "1234***7890", maskKey("1234567890"))
}

func TestSummaryScoresAndPublicFields(t *testing.T) {
	var poll AuditPollResponse
	require.NoError(t, json.Unmarshal([]byte(completeAudit), &poll))
	record := AuditRecord{CreatedAt: time.Now(), Preset: "standard", PollURL: "private-poll", AuditID: "private-audit"}
	require.NoError(t, record.applyPoll(poll))
	history := []AuditRecord{record, {Status: "error"}, {Status: "cancelled"}, {Status: "done"}, {Status: "done", TotalScore: new(9)}, {Status: "done", TotalScore: new(15)}}
	history = append(history, make([]AuditRecord, 5)...)
	history[10].Status = "error"
	s := summarize(history)
	require.Equal(t, 10, s.TotalRuns)
	require.Equal(t, 4, s.CompletedRuns)
	require.Equal(t, 2, s.ErrorRuns)
	require.Equal(t, "partial", s.LatestStatus)
	require.Equal(t, record.CreatedAt, *s.LatestAt)
	require.Equal(t, "ability", s.LatestMode)
	require.Zero(t, *s.LatestScore)
	require.Equal(t, 9, *s.PreviousScore)
	require.Equal(t, 100, *s.LatestMax)
	require.Equal(t, 67, *s.LatestCapabilityScore)
	require.Equal(t, 100, *s.LatestCapabilityMax)
	require.Equal(t, "normal", s.LatestInflationStatus)
	require.Equal(t, 6.4, *s.LatestInputInflationPct)
	require.Equal(t, 8.1, *s.LatestOutputInflationPct)
	require.True(t, s.LatestHasCert)
	require.Equal(t, "CS-EXAMPLE", s.LatestCertNo)
	require.Equal(t, "standard", s.LatestPreset)
	c := DefaultConfig(7, "Group")
	c.Summary = s
	c.APIKey = "input-only"
	c.ClearAPIKey = true
	raw, err := json.Marshal(c)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "input-only")
	require.NotContains(t, string(raw), "clear_api_key")
	for _, field := range []string{"base_url", "has_api_key", "api_key_masked", "api_key", "revision", "daily_limit", "used_requests", "clear_api_key"} {
		require.NotContains(t, c.Public(), field)
	}
	require.Equal(t, s, c.PublicSummary())
	c.ShowReportLink = false
	public := c.PublicSummary()
	require.False(t, public.LatestHasCert)
	require.Empty(t, public.LatestCertNo)
	require.Empty(t, public.LatestReportURL)
	require.True(t, c.Summary.LatestHasCert)
	redacted := record.PublicAuditRecord(false)
	require.Nil(t, redacted.Cert)
	require.Empty(t, redacted.ReportID)
	require.Empty(t, redacted.AuditID)
	require.Empty(t, redacted.ReportURL)
	require.Empty(t, redacted.PollURL)
	require.NotEmpty(t, redacted.Probes)
	raw, err = json.Marshal(record.PublicAuditRecord(true))
	require.NoError(t, err)
	require.NotContains(t, string(raw), "private-poll")
	require.Contains(t, string(raw), "CS-EXAMPLE")
	empty := summarize(nil)
	require.Nil(t, empty.LatestScore)
	require.Nil(t, empty.LatestAt)
}
