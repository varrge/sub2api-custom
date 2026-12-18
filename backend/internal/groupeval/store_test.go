package groupeval

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

type testEncryptor struct{ value string }

func (e testEncryptor) Encrypt(value string) (string, error) {
	if e.value != value {
		return "", errors.New("unexpected key")
	}
	return "ciphertext", nil
}

func (e testEncryptor) Decrypt(value string) (string, error) {
	if value != "ciphertext" {
		return "", errors.New("invalid ciphertext")
	}
	return e.value, nil
}

func siteURL(context.Context) string { return "https://site.example/v1" }

func testKey(t *testing.T, s *Store) string {
	t.Helper()
	enc, ok := s.encryptor.(testEncryptor)
	require.True(t, ok)
	return enc.value
}

func mockStore(t *testing.T) (*Store, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, mock.ExpectationsWereMet()); _ = db.Close() })
	return NewStore(db, testEncryptor{uuid.NewString()}, siteURL), mock
}

func row(values ...driver.Value) *sqlmock.Rows {
	return sqlmock.NewRows(make([]string, len(values))).AddRow(values...)
}

func configRow(c Config, extra ...driver.Value) *sqlmock.Rows {
	sections, _ := json.Marshal(c.Sections)
	values := []driver.Value{c.GroupID, c.GroupName, c.GroupPlatform, c.Revision, c.Enabled, c.Automatic, int64(c.IntervalSeconds), int64(c.DailyLimit), int64(c.UsedRequests),
		c.BaseURL, c.HasAPIKey, c.APIKeyMasked, c.Model, c.Protocol, int64(c.TimeoutSeconds), c.Preset, sections, c.ClaudeDeep, c.ForceCache, c.Conversation, c.Pelican, c.IQVisionOnly, c.ShowReportLink, nil, nil, c.Running}
	return row(append(values, extra...)...)
}

func expectSave(mock sqlmock.Sqlmock, busy bool, encrypted, masked string) {
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM groups .*status='active' FOR NO KEY UPDATE").WithArgs(1).WillReturnRows(row(int64(1)))
	mock.ExpectExec("INSERT INTO group_evaluation_configs").WithArgs(1).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT revision,.*api_key_encrypted,api_key_masked.*FOR UPDATE").WithArgs(1).WillReturnRows(row(int64(1), busy, encrypted, masked))
}

func TestStoreSaveEncryptPreserveClearAndRevision(t *testing.T) {
	for _, action := range []string{"set", "preserve", "clear", "missing", "clear-active", "busy", "conflict", "encrypt-error"} {
		t.Run(action, func(t *testing.T) {
			s, mock := mockStore(t)
			cfg := DefaultConfig(1, "Example")
			cfg.Revision = 1
			cfg.Enabled = true
			cfg.GroupPlatform = "anthropic"
			cfg.Model = "test-model"
			old, preview := "existing-ciphertext", "old-preview"
			if action == "missing" {
				old, preview = "", ""
				cfg.HasAPIKey = true
				cfg.APIKeyMasked = "untrusted"
			}
			expectSave(mock, action == "busy", old, preview)
			encrypted, masked := old, preview
			var want error
			switch action {
			case "set":
				cfg.APIKey = testKey(t, s)
				encrypted, masked = "ciphertext", maskKey(cfg.APIKey)
			case "preserve":
				cfg.APIKeyMasked = "untrusted"
			case "clear":
				cfg.Enabled = false
				cfg.ClearAPIKey = true
				encrypted, masked = "", ""
			case "missing":
				want = ErrInvalid
			case "clear-active":
				cfg.ClearAPIKey = true
				want = ErrInvalid
			case "busy":
				want = ErrBusy
			case "conflict":
				cfg.Revision = 0
				want = ErrConflict
			case "encrypt-error":
				cfg.APIKey = uuid.NewString()
			}
			if want != nil || action == "encrypt-error" {
				mock.ExpectRollback()
				_, err := s.Save(t.Context(), cfg)
				if want != nil {
					require.ErrorIs(t, err, want)
				} else {
					require.Error(t, err)
					require.NotContains(t, err.Error(), cfg.APIKey)
				}
				return
			}
			mock.ExpectExec("UPDATE group_evaluation_configs SET revision=revision\\+1").
				WithArgs(1, cfg.Enabled, false, 3600, 24, "", encrypted, masked, cfg.Model, "auto", 360, "fast", "[]", false, false, false, false, false, true).
				WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()
			result := cfg
			result.Revision++
			result.HasAPIKey = encrypted != ""
			result.APIKeyMasked = masked
			mock.ExpectQuery("SELECT g.id,g.name,g.platform").WithArgs(HistoryLimit, 1).WillReturnRows(configRow(result, nil))
			saved, err := s.Save(t.Context(), cfg)
			require.NoError(t, err)
			require.Empty(t, saved.APIKey)
			require.False(t, saved.ClearAPIKey)
			require.Equal(t, masked, saved.APIKeyMasked)
			require.Equal(t, result.HasAPIKey, saved.HasAPIKey)
			require.Equal(t, int64(2), saved.Revision)
		})
	}
	s, mock := mockStore(t)
	s.defaultBaseURL = nil
	cfg := DefaultConfig(1, "")
	cfg.Automatic = true
	cfg.Model = "test-model"
	_, err := s.Save(t.Context(), cfg)
	require.ErrorIs(t, err, ErrInvalid)
	require.NoError(t, mock.ExpectationsWereMet())
}

func expectClaim(mock sqlmock.Sqlmock, c Config, due bool) {
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock\(279,1\)`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT g.id,.*e.api_key_encrypted,.*FOR UPDATE OF e").WithArgs(c.GroupID).WillReturnRows(configRow(c, "ciphertext", due))
}

func claimConfig() Config {
	c := DefaultConfig(1, "Example")
	c.GroupPlatform = "composite"
	c.Model = "test-model"
	c.HasAPIKey = true
	c.Automatic = true
	c.Sections = []string{"web"}
	c.Revision = 2
	return c
}

func TestStoreAdmissionAndScheduledRescheduling(t *testing.T) {
	for _, tc := range []struct {
		name      string
		scheduled bool
		want      error
	}{
		{"manual-cooldown", false, ErrRateLimited},
		{"scheduled-cooldown", true, ErrRateLimited},
		{"scheduled-budget", true, ErrBudget},
		{"manual-budget", false, ErrBudget},
		{"capacity", false, ErrBusy},
		{"busy", false, ErrBusy},
		{"not-due", true, ErrDisabled},
		{"no-key", true, ErrDisabled},
		{"invalid-override", false, ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, mock := mockStore(t)
			c := claimConfig()
			var override RunRequest
			switch tc.name {
			case "busy":
				c.Running = true
			case "no-key":
				c.HasAPIKey = false
			case "invalid-override":
				override.Sections = []string{"thinking"}
			case "scheduled-budget", "manual-budget":
				c.UsedRequests = c.DailyLimit
			}
			expectClaim(mock, c, tc.name != "not-due")
			next := time.Now().Add(17 * time.Second)
			switch tc.name {
			case "manual-cooldown", "scheduled-cooldown":
				mock.ExpectQuery("SELECT next_create_allowed_at,.*FOR UPDATE").WillReturnRows(row(next, int64(17)))
				if tc.scheduled {
					mock.ExpectExec(`SET next_run_at=\$2`).WithArgs(1, next).WillReturnResult(sqlmock.NewResult(0, 1))
				}
			case "manual-budget", "scheduled-budget", "capacity":
				mock.ExpectQuery("SELECT next_create_allowed_at,.*FOR UPDATE").WillReturnRows(row(time.Now(), int64(0)))
				active := int64(0)
				if tc.name == "capacity" {
					active = 4
				}
				mock.ExpectQuery("SELECT COUNT").WillReturnRows(row(active))
				if tc.scheduled {
					mock.ExpectExec("SET next_run_at=.*TIME ZONE 'UTC'").WithArgs(1).WillReturnResult(sqlmock.NewResult(0, 1))
				}
			}
			if tc.scheduled && (tc.want == ErrRateLimited || tc.want == ErrBudget) {
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}
			_, err := s.Claim(t.Context(), 1, tc.scheduled, override)
			require.ErrorIs(t, err, tc.want)
			if tc.want == ErrRateLimited {
				var limited *RateLimitError
				require.ErrorAs(t, err, &limited)
				require.Equal(t, 17, limited.RetryAfter)
			}
		})
	}
}

func TestStoreClaimDispatchAndScheduleOwnership(t *testing.T) {
	for _, req := range []RunRequest{{}, {Preset: "deep"}, {Sections: []string{"iq", "vision"}}} {
		s, mock := mockStore(t)
		c := claimConfig()
		scheduled := req.Preset == "" && len(req.Sections) == 0
		if !scheduled {
			c.BaseURL = "https://group.example/v1"
		}
		expectClaim(mock, c, true)
		now := time.Now()
		slot := now.Add(time.Minute)
		mock.ExpectQuery("SELECT next_create_allowed_at,.*FOR UPDATE").WillReturnRows(row(now, int64(0)))
		mock.ExpectQuery("SELECT COUNT").WillReturnRows(row(int64(3)))
		mock.ExpectQuery("UPDATE group_evaluation_rate_limit SET .*INTERVAL '60 seconds'.*RETURNING next_create_allowed_at").WillReturnRows(row(slot))
		mock.ExpectExec("UPDATE group_evaluation_configs SET lease_token=.*INTERVAL '15 minutes'").WithArgs(1, sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		claim, err := s.Claim(t.Context(), 1, scheduled, req)
		require.NoError(t, err)
		require.NotEmpty(t, claim.Token)
		require.Empty(t, claim.APIKey)
		prepared, err := s.Prepare(t.Context(), claim)
		require.NoError(t, err)
		require.True(t, prepared.APIKey == testKey(t, s))
		if scheduled {
			require.Equal(t, siteURL(t.Context()), prepared.BaseURL)
			require.Equal(t, c.Sections, prepared.Sections)
		} else {
			require.Equal(t, c.BaseURL, prepared.BaseURL)
			require.Equal(t, req.Preset, prepared.Preset)
			require.ElementsMatch(t, req.Sections, prepared.Sections)
		}
		mock.ExpectExec("WITH slot AS .*used_requests.*lease_token=.*leased_until>NOW.*used_requests<daily_limit").WithArgs(1, claim.Token, 2, slot).WillReturnResult(sqlmock.NewResult(0, 1))
		require.NoError(t, s.ConsumeRequest(t.Context(), claim))
		mock.ExpectExec("UPDATE group_evaluation_configs SET lease_token=NULL.*AND lease_token=").WithArgs(1, claim.Token, scheduled).WillReturnResult(sqlmock.NewResult(0, 1))
		require.NoError(t, s.Finish(t.Context(), claim))
	}
}

func TestStoreRateStatusAndBackoff(t *testing.T) {
	s, mock := mockStore(t)
	next := time.Now().Add(time.Minute)
	mock.ExpectExec("UPDATE group_evaluation_rate_limit SET next_create_allowed_at=GREATEST").WithArgs(90).WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, s.BackoffCreateSlot(t.Context(), 90))
	for _, seconds := range []int64{45, 0} {
		mock.ExpectQuery("SELECT next_create_allowed_at").WillReturnRows(row(next, seconds))
		status, err := s.RateLimit(t.Context())
		require.NoError(t, err)
		require.EqualValues(t, seconds, status.CooldownSeconds)
		if seconds == 0 {
			require.Nil(t, status.NextAllowedAt)
		} else {
			require.Equal(t, next, *status.NextAllowedAt)
		}
	}
}

func TestStoreHistoryAndSummary(t *testing.T) {
	s, mock := mockStore(t)
	ctx := t.Context()
	c := claimConfig()
	claim := Claim{Config: c, Token: uuid.NewString()}
	audit := AuditRecord{GroupID: 1, Status: "queued", AuditID: "abc", Sections: []string{"iq"}, Skipped: json.RawMessage(`[]`)}
	mock.ExpectBegin()
	mock.ExpectQuery("INSERT INTO group_evaluation_audits.*lease_token=.*FOR UPDATE RETURNING id").WillReturnRows(row(int64(18)))
	mock.ExpectExec("DELETE FROM group_evaluation_audits.*ORDER BY created_at DESC,id DESC OFFSET").WithArgs(1, HistoryLimit).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	require.NoError(t, s.InsertAudit(ctx, claim, &audit))
	require.Equal(t, int64(18), audit.ID)
	var poll AuditPollResponse
	require.NoError(t, json.Unmarshal([]byte(completeAudit), &poll))
	require.NoError(t, audit.applyPoll(poll))
	mock.ExpectExec("UPDATE group_evaluation_audits .*probes=.*lease_token=").WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, s.UpdateAuditProgress(ctx, claim, audit))
	mock.ExpectExec("UPDATE group_evaluation_audits .*probes=.*lease_token=").WillReturnResult(sqlmock.NewResult(0, 0))
	require.ErrorIs(t, s.UpdateAuditProgress(ctx, claim, audit), ErrNotFound)
	now := time.Now()
	mock.ExpectQuery("SELECT id,group_id,audit_id.*ORDER BY created_at DESC,id DESC LIMIT").WithArgs(1, HistoryLimit).WillReturnRows(row(int64(18), int64(1), "abc", audit.ReportID, audit.ReportURL, "partial", c.Model, c.Protocol, c.Preset, []byte(`["iq"]`), []byte(`[]`), "ability", int64(0), int64(100), int64(67), int64(100), []byte(audit.Verdict), []byte(audit.Probes), []byte(audit.Cert), "", int64(278), *audit.ExpiresAt, now, now))
	records, err := s.Records(ctx, 1)
	require.NoError(t, err)
	require.Len(t, records, 1)
	require.JSONEq(t, string(audit.Cert), string(records[0].Cert))
	require.Zero(t, *records[0].TotalScore)
	raw, err := json.Marshal(records)
	require.NoError(t, err)
	mock.ExpectQuery("SELECT g.id.*json_agg.*g.deleted_at IS NULL AND g.status='active'").WithArgs(HistoryLimit).WillReturnRows(configRow(c, raw))
	items, err := s.List(ctx)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, "CS-EXAMPLE", items[0].Summary.LatestCertNo)
	require.Zero(t, *items[0].Summary.LatestScore)
	mock.ExpectQuery("SELECT report_id,.*WHERE group_id=.* AND id=").WithArgs(1, 18).WillReturnRows(row(audit.ReportID, "abcde123"))
	id, sig, err := s.Report(ctx, 1, 18)
	require.NoError(t, err)
	require.Equal(t, audit.ReportID, id)
	require.Equal(t, "abcde123", sig)
	mock.ExpectQuery("SELECT report_id,.*WHERE group_id=.* AND id=").WithArgs(2, 18).WillReturnError(sql.ErrNoRows)
	_, _, err = s.Report(ctx, 2, 18)
	require.ErrorIs(t, err, ErrNotFound)
}

func evaluationDB(t *testing.T) (*Store, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("GROUP_EVAL_TEST_DSN")
	if dsn == "" {
		t.Skip("set GROUP_EVAL_TEST_DSN for isolated PostgreSQL evaluation tests")
	}
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	schema := fmt.Sprintf("group_eval_test_%d", time.Now().UnixNano())
	_, err = admin.Exec(`CREATE SCHEMA ` + schema)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); _ = admin.Close() })
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := sql.Open("postgres", u.String())
	require.NoError(t, err)
	db.SetMaxOpenConns(12)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`CREATE TABLE groups(id BIGINT PRIMARY KEY,name TEXT,platform TEXT,status TEXT,deleted_at TIMESTAMPTZ);
 INSERT INTO groups VALUES(1,'One','openai','active',NULL),(2,'Two','anthropic','active',NULL),(3,'Three','gemini','active',NULL),
 (4,'Four','kimi','disabled',NULL),(5,'Five','composite','active',NOW())`)
	require.NoError(t, err)
	for _, file := range []string{"276_group_evaluations.sql", "278_group_evaluation_scheduling.sql", "279_group_evaluation_chanshui.sql", "279_group_evaluation_chanshui.sql"} {
		raw, err := migrations.FS.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(raw))
		require.NoError(t, err)
		if file == "276_group_evaluations.sql" {
			_, err = db.Exec(`INSERT INTO group_evaluation_configs(group_id,enabled,automatic,next_run_at,model,interval_seconds,daily_limit)
 VALUES(1,true,true,NOW(),'legacy',10,999)`)
			require.NoError(t, err)
		}
	}
	return NewStore(db, testEncryptor{uuid.NewString()}, siteURL), db
}

func TestPostgresMigrationClaimsAndHistory(t *testing.T) {
	s, db := evaluationDB(t)
	ctx := t.Context()
	items, err := s.List(ctx)
	require.NoError(t, err)
	require.Len(t, items, 3)
	legacy := items[0]
	require.False(t, legacy.Enabled)
	require.False(t, legacy.Automatic)
	require.Nil(t, legacy.NextRunAt)
	require.Equal(t, 60, legacy.IntervalSeconds)
	require.Equal(t, 200, legacy.DailyLimit)
	for _, cfg := range items {
		cfg.Enabled, cfg.Automatic, cfg.Model, cfg.APIKey = true, true, "test-model", testKey(t, s)
		saved, err := s.Save(ctx, cfg)
		require.NoError(t, err)
		require.True(t, saved.HasAPIKey)
		require.Empty(t, saved.APIKey)
		_, err = s.Save(ctx, cfg)
		require.ErrorIs(t, err, ErrConflict)
		saved.APIKeyMasked = "spoofed"
		saved, err = s.Save(ctx, saved)
		require.NoError(t, err)
		require.Equal(t, maskKey(cfg.APIKey), saved.APIKeyMasked)
	}
	_, err = db.Exec(`UPDATE groups SET platform='deepseek' WHERE id=1;UPDATE group_evaluation_configs SET next_run_at=NOW()-INTERVAL '1 minute'`)
	require.NoError(t, err)
	ids, err := s.Due(ctx)
	require.NoError(t, err)
	require.Equal(t, []int64{1, 2, 3}, ids)
	var wg sync.WaitGroup
	claims := make(chan Claim, 12)
	failures := make(chan error, 12)
	for i := range 12 {
		wg.Go(func() {
			claim, err := s.Claim(ctx, int64(i%3+1), false, RunRequest{})
			if err == nil {
				claims <- claim
			} else {
				failures <- err
			}
		})
	}
	wg.Wait()
	close(failures)
	require.Len(t, claims, 1)
	for err := range failures {
		require.True(t, errors.Is(err, ErrBusy) || errors.Is(err, ErrRateLimited), "unexpected claim error: %v", err)
	}
	claim := <-claims
	_, err = s.Claim(ctx, claim.GroupID%3+1, true, RunRequest{})
	require.ErrorIs(t, err, ErrRateLimited)
	limited, err := s.Get(ctx, claim.GroupID%3+1)
	require.NoError(t, err)
	require.Zero(t, limited.UsedRequests)
	require.True(t, limited.NextRunAt.After(time.Now()))
	require.NoError(t, s.ConsumeRequest(ctx, claim))
	require.ErrorIs(t, s.ConsumeRequest(ctx, claim), ErrBudget)
	for i := range 12 {
		r := AuditRecord{AuditID: fmt.Sprint(i), Model: claim.Model, Status: "queued", Protocol: claim.Protocol, Sections: []string{}, Skipped: json.RawMessage(`[]`)}
		require.NoError(t, s.InsertAudit(ctx, claim, &r))
		r.Status = "done"
		r.TotalScore = &i
		r.Verdict = json.RawMessage(`{}`)
		r.Probes = json.RawMessage(`[]`)
		r.ReportID = "0123456789abcdef"
		r.Cert = json.RawMessage(`{"sig":"abcde123","cert_no":"example"}`)
		require.NoError(t, s.UpdateAuditProgress(ctx, claim, r))
	}
	require.NoError(t, s.Finish(ctx, claim))
	saved, err := s.Get(ctx, claim.GroupID)
	require.NoError(t, err)
	require.False(t, saved.Running)
	require.Equal(t, 1, saved.UsedRequests)
	require.Equal(t, 10, saved.Summary.TotalRuns)
	require.Equal(t, 10, *saved.Summary.PreviousScore)
	require.Equal(t, 11, *saved.Summary.LatestScore)
	require.Equal(t, claim.NextRunAt, saved.NextRunAt)
	records, err := s.Records(ctx, claim.GroupID)
	require.NoError(t, err)
	require.Len(t, records, 10)
	require.Equal(t, "2", records[9].AuditID)
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM group_evaluation_audits`).Scan(&count))
	require.Equal(t, 10, count)
	_, sig, err := s.Report(ctx, claim.GroupID, records[0].ID)
	require.NoError(t, err)
	require.Equal(t, "abcde123", sig)
	saved.Enabled, saved.Automatic, saved.ClearAPIKey = false, false, true
	saved, err = s.Save(ctx, saved)
	require.NoError(t, err)
	require.False(t, saved.HasAPIKey)
	require.Empty(t, saved.APIKeyMasked)
}

func TestStoreInsertRollbackLeavesNoProgressID(t *testing.T) {
	s, mock := mockStore(t)
	mock.ExpectBegin()
	mock.ExpectQuery("INSERT INTO group_evaluation_audits").WillReturnRows(row(int64(8)))
	mock.ExpectExec("DELETE FROM group_evaluation_audits").WillReturnError(errors.New("prune failed"))
	mock.ExpectRollback()
	record := AuditRecord{Status: "queued", Sections: []string{}, Skipped: json.RawMessage(`[]`)}
	require.Error(t, s.InsertAudit(t.Context(), Claim{Config: claimConfig()}, &record))
	require.Zero(t, record.ID)
}

func TestStoreDuePrioritizesLeastRecentlyRunWhenCooldownTies(t *testing.T) {
	s, mock := mockStore(t)
	mock.ExpectQuery("SELECT e.group_id .*g.deleted_at IS NULL AND g.status='active'.*ORDER BY e.next_run_at,e.last_run_at NULLS FIRST,e.group_id").WillReturnRows(sqlmock.NewRows([]string{"group_id"}).AddRow(5).AddRow(1))
	ids, err := s.Due(t.Context())
	require.NoError(t, err)
	require.Equal(t, []int64{5, 1}, ids)
}
