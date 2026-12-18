package groupeval

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memoryRunStore struct {
	req                    CreateAuditRequest
	busy                   atomic.Bool
	consumed               atomic.Int32
	backoff                int
	records                []AuditRecord
	finished               chan struct{}
	prepareErr, consumeErr error
	due                    []int64
}

func newRunStore() *memoryRunStore {
	return &memoryRunStore{req: testRequest(), finished: make(chan struct{})}
}

func (s *memoryRunStore) Due(context.Context) ([]int64, error) { return s.due, nil }
func (s *memoryRunStore) Claim(_ context.Context, id int64, scheduled bool, _ RunRequest) (Claim, error) {
	if !s.busy.CompareAndSwap(false, true) {
		return Claim{}, ErrBusy
	}
	c := DefaultConfig(id, "Group")
	c.Model = s.req.Model
	return Claim{Config: c, Scheduled: scheduled}, nil
}

func (s *memoryRunStore) Prepare(context.Context, Claim) (CreateAuditRequest, error) {
	return s.req, s.prepareErr
}

func (s *memoryRunStore) ConsumeRequest(context.Context, Claim) error {
	if s.consumeErr == nil {
		s.consumed.Add(1)
	}
	return s.consumeErr
}

func (s *memoryRunStore) BackoffCreateSlot(_ context.Context, seconds int) error {
	s.backoff = seconds
	return nil
}

func (s *memoryRunStore) InsertAudit(ctx context.Context, _ Claim, record *AuditRecord) error {
	record.ID = 15
	s.records = append(s.records, *record)
	return ctx.Err()
}

func (s *memoryRunStore) UpdateAuditProgress(ctx context.Context, _ Claim, record AuditRecord) error {
	s.records = append(s.records, record)
	return ctx.Err()
}

func (s *memoryRunStore) Finish(ctx context.Context, _ Claim) error {
	close(s.finished)
	return ctx.Err()
}

func testRunner(t *testing.T, s *memoryRunStore, handler http.HandlerFunc) *Runner {
	t.Helper()
	client := testClient(t, handler)
	r := NewRunner(s, client, func(context.Context) bool { return true })
	r.pollInterval = time.Millisecond
	t.Cleanup(r.Stop)
	return r
}

func runAndWait(t *testing.T, r *Runner, s *memoryRunStore) {
	t.Helper()
	require.NoError(t, r.Start(t.Context(), 1, false, RunRequest{}))
	select {
	case <-s.finished:
	case <-time.After(3 * time.Second):
		t.Fatal("runner did not release its lease")
	}
}

func TestRunnerPersistsCreationProgressAndTerminalStates(t *testing.T) {
	for _, status := range []string{"done", "partial", "cancelled"} {
		t.Run(status, func(t *testing.T) {
			s := newRunStore()
			var polls atomic.Int32
			r := testRunner(t, s, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, int32(1), s.consumed.Load())
				if r.Method == http.MethodPost {
					w.WriteHeader(202)
					_, _ = io.WriteString(w, acceptedAudit)
					return
				}
				if polls.Add(1) == 1 {
					_, _ = io.WriteString(w, `{"id":"audit-1","status":"running","probes":[{"id":"iq","status":"running"}],"verdict":{"total":{"score":23}}}`)
					return
				}
				_, _ = io.WriteString(w, strings.Replace(completeAudit, "partial", status, 1))
			})
			runAndWait(t, r, s)
			require.Equal(t, int32(1), s.consumed.Load())
			require.Len(t, s.records, 3)
			initial, progress, final := s.records[0], s.records[1], s.records[2]
			require.Equal(t, "queued", initial.Status)
			require.Equal(t, "audit-1", initial.AuditID)
			require.Equal(t, []string{"iq"}, initial.Sections)
			require.NotEmpty(t, initial.Skipped)
			require.NotNil(t, initial.ExpiresAt)
			require.Equal(t, initial.ID, progress.ID)
			require.Equal(t, initial.ReportID, progress.ReportID)
			require.Equal(t, 23, *progress.TotalScore)
			require.Contains(t, string(progress.Probes), "running")
			require.Equal(t, status, final.Status)
			require.Equal(t, initial.ID, final.ID)
			require.Zero(t, *final.TotalScore)
			require.Equal(t, 67, *final.CapabilityScore)
			require.GreaterOrEqual(t, final.DurationMS, progress.DurationMS)
			require.NotEmpty(t, final.Cert)
		})
	}
}

func TestRunnerBackoffAndSanitizedErrors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		code    int
		poll    bool
		backoff int
	}{{"rate", 429, false, 116}, {"drain", 503, false, 116}, {"invalid", 400, false, 0}, {"expired", 410, true, 0}, {"unknown", 404, true, 0}, {"echo", 200, true, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			s := newRunStore()
			r := testRunner(t, s, func(w http.ResponseWriter, r *http.Request) {
				if tc.poll && r.Method == http.MethodPost {
					w.WriteHeader(202)
					_, _ = io.WriteString(w, acceptedAudit)
					return
				}
				w.Header().Set("Retry-After", "116")
				w.WriteHeader(tc.code)
				_, _ = io.WriteString(w, `{"status":"done","probes":[{"error":"`+s.req.APIKey+`"}]}`)
			})
			runAndWait(t, r, s)
			require.Equal(t, int32(1), s.consumed.Load())
			require.Equal(t, tc.backoff, s.backoff)
			if tc.poll {
				require.Len(t, s.records, 2)
			} else {
				require.Len(t, s.records, 1)
			}
			last := s.records[len(s.records)-1]
			require.Equal(t, "error", last.Status)
			require.NotEmpty(t, last.Error)
			b, err := json.Marshal(s.records)
			require.NoError(t, err)
			require.NotContains(t, string(b), s.req.APIKey)
		})
	}
}

func TestRunnerNoQuotaOrDispatchOnLocalFailure(t *testing.T) {
	for _, reason := range []string{"key", "base", "quota"} {
		s := newRunStore()
		switch reason {
		case "key":
			s.prepareErr = errors.New(s.req.APIKey)
		case "base":
			s.req.BaseURL = ""
		case "quota":
			s.consumeErr = ErrBudget
		}
		r := testRunner(t, s, func(http.ResponseWriter, *http.Request) { t.Error("unexpected HTTP dispatch") })
		runAndWait(t, r, s)
		require.Zero(t, s.consumed.Load())
		require.Len(t, s.records, 1)
		require.NotContains(t, s.records[0].Error, s.req.APIKey)
	}
}

func TestRunnerConcurrentStartsAndStopDuringPoll(t *testing.T) {
	s := newRunStore()
	polling := make(chan struct{})
	r := testRunner(t, s, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(202)
			_, _ = io.WriteString(w, acceptedAudit)
			return
		}
		close(polling)
		<-r.Context().Done()
	})
	require.NoError(t, r.Start(t.Context(), 1, false, RunRequest{}))
	select {
	case <-polling:
	case <-time.After(3 * time.Second):
		t.Fatal("runner did not poll")
	}
	require.ErrorIs(t, r.Start(t.Context(), 1, false, RunRequest{}), ErrBusy)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			err := r.Start(t.Context(), 1, false, RunRequest{})
			assert.True(t, errors.Is(err, ErrBusy) || errors.Is(err, ErrDisabled))
		})
	}
	wg.Go(r.Stop)
	wg.Wait()
	r.Stop()
	require.ErrorIs(t, r.Start(t.Context(), 1, false, RunRequest{}), ErrDisabled)
	require.Len(t, s.records, 2)
	require.Equal(t, "cancelled", s.records[1].Status)
	select {
	case <-s.finished:
	default:
		t.Fatal("lease was not released")
	}
}

func TestRunnerScheduledPollTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newRunStore()
		s.due = []int64{7}
		client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusAccepted)
				_, _ = io.WriteString(w, acceptedAudit)
				return
			}
			_, _ = io.WriteString(w, `{"status":"running","probes":[{"id":"iq","status":"running"}]}`)
		})
		r := NewRunner(s, client, func(context.Context) bool { return true })
		defer r.Stop()
		select {
		case <-s.finished:
		case <-time.After(9 * time.Minute):
			t.Fatal("scheduled audit exceeded its polling deadline")
		}
		require.Equal(t, int32(1), s.consumed.Load())
		require.Greater(t, len(s.records), 2)
		last := s.records[len(s.records)-1]
		require.Equal(t, int64(7), last.GroupID)
		require.Equal(t, "error", last.Status)
		require.Equal(t, "检测超时", last.Error)
		require.Equal(t, (480 * time.Second).Milliseconds(), last.DurationMS)
		require.Contains(t, string(last.Probes), "running")
	})
}

func TestRunnerCompletesWithNullSkippedAndNullInitialProbes(t *testing.T) {
	s := newRunStore()
	s.req.IQVisionOnly = true
	var polls atomic.Int32
	r := testRunner(t, s, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{
				"id":"audit-iqv",
				"report_id":"0123456789abcdef0123456789abcdef",
				"status":"queued",
				"sections":["iq","vision"],
				"skipped":null,
				"poll_url":"/api/v1/audits/audit-iqv",
				"report_url":"/history?id=0123456789abcdef0123456789abcdef",
				"expires_at":1798804800
			}`)
			return
		}
		if polls.Add(1) == 1 {
			_, _ = io.WriteString(w, `{"id":"audit-iqv","status":"running","probes":null,"verdict":null,"cert":null}`)
			return
		}
		_, _ = io.WriteString(w, `{
			"id":"audit-iqv",
			"report_id":"0123456789abcdef0123456789abcdef",
			"report_url":"/history?id=0123456789abcdef0123456789abcdef",
			"status":"done",
			"model":"gpt-6.3-astra",
			"created_at":"2026-12-18T08:02:18Z",
			"expires_at":1798804800,
			"probes":[{"id":"vision","status":"done","ms":2100}],
			"verdict":{"total":{"mode":"ability","score":92,"max":100},"capability":{"score":92,"max":100}}
		}`)
	})
	runAndWait(t, r, s)
	require.Len(t, s.records, 3)
	require.JSONEq(t, `[]`, string(s.records[0].Skipped))
	require.Equal(t, "done", s.records[2].Status)
	require.Equal(t, "ability", s.records[2].TotalMode)
	require.NotNil(t, s.records[2].TotalScore)
	require.Equal(t, 92, *s.records[2].TotalScore)

	// Arbitrary internal errors must never leak raw error text into sanitized log reasons.
	require.Equal(t, "internal_error", safeAuditErrorReason(errors.New(s.req.APIKey)))
	require.Equal(t, "unexpected_status", safeAuditErrorReason(diagErr(errUnavailable, "unexpected_status", 502)))
}
