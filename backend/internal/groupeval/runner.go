package groupeval

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"
)

type runStore interface {
	Due(context.Context) ([]int64, error)
	Claim(context.Context, int64, bool, RunRequest) (Claim, error)
	Prepare(context.Context, Claim) (CreateAuditRequest, error)
	ConsumeRequest(context.Context, Claim) error
	BackoffCreateSlot(context.Context, int) error
	InsertAudit(context.Context, Claim, *AuditRecord) error
	UpdateAuditProgress(context.Context, Claim, AuditRecord) error
	Finish(context.Context, Claim) error
}

type Runner struct {
	store        runStore
	client       *Client
	enabled      func(context.Context) bool
	pollInterval time.Duration
	ctx          context.Context
	cancel       context.CancelFunc
	mu           sync.Mutex
	stopped      bool
	wg           sync.WaitGroup
}

func NewRunner(store runStore, client *Client, enabled func(context.Context) bool) *Runner {
	ctx, cancel := context.WithCancel(context.Background())
	r := &Runner{store: store, client: client, enabled: enabled, pollInterval: 3 * time.Second, ctx: ctx, cancel: cancel}
	r.wg.Add(1)
	go r.loop()
	return r
}

func (r *Runner) loop() {
	defer r.wg.Done()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(r.ctx, 5*time.Second)
			if r.enabled(ctx) {
				if ids, err := r.store.Due(ctx); err == nil {
					for _, id := range ids {
						_ = r.Start(ctx, id, true, RunRequest{})
					}
				}
			}
			cancel()
		}
	}
}

func (r *Runner) Start(ctx context.Context, id int64, scheduled bool, req RunRequest) error {
	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		return ErrDisabled
	}
	r.wg.Add(1)
	r.mu.Unlock()
	// Stop must also cancel a manual start waiting for the database lock.
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(r.ctx, cancel)
	defer stop()
	defer cancel()
	if !r.enabled(ctx) {
		r.wg.Done()
		return ErrDisabled
	}
	claim, err := r.store.Claim(ctx, id, scheduled, req)
	if err != nil {
		r.wg.Done()
		return err
	}
	go func() { defer r.wg.Done(); r.execute(claim) }()
	return nil
}

func safeAuditErrorReason(err error) string {
	var diag *diagnosticError
	if errors.As(err, &diag) && diag.reason != "" {
		return diag.reason
	}
	var rate *RateLimitError
	switch {
	case errors.As(err, &rate):
		return "rate_limited"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	case errors.Is(err, ErrInvalid):
		return "invalid"
	case errors.Is(err, ErrNotFound):
		return "not_found"
	case errors.Is(err, ErrBudget):
		return "budget_exceeded"
	case errors.Is(err, ErrDisabled):
		return "disabled"
	case errors.Is(err, ErrBusy):
		return "busy"
	case errors.Is(err, ErrConflict):
		return "conflict"
	case errors.Is(err, errResponse):
		return "invalid_response"
	case errors.Is(err, errUnavailable):
		return "service_unavailable"
	default:
		return "internal_error"
	}
}

func (r *Runner) execute(claim Claim) {
	started := time.Now()
	record := AuditRecord{GroupID: claim.GroupID, Model: claim.Model, Protocol: claim.Protocol, Preset: claim.Preset, Sections: claim.Sections,
		Skipped: json.RawMessage(`[]`), Verdict: json.RawMessage(`{}`), Probes: json.RawMessage(`[]`)}
	stage, err := r.audit(claim, &record, started)
	if err != nil {
		// Final writes must survive a poll timeout or shutdown cancellation.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		record.Status, record.Error = "error", "检测调用失败，请检查模型、密钥和服务配置"
		var rate *RateLimitError
		switch {
		case errors.As(err, &rate) && record.ID == 0:
			record.Error = rate.Message
			if backoffErr := r.store.BackoffCreateSlot(ctx, rate.RetryAfter); backoffErr != nil {
				slog.Warn("group_evaluation.backoff_failed", "group_id", claim.GroupID)
			}
		case errors.Is(err, context.Canceled):
			record.Status, record.Error = "cancelled", "检测已取消"
		case errors.Is(err, context.DeadlineExceeded):
			record.Error = "检测超时"
		case errors.Is(err, ErrNotFound):
			record.Error = "检测不存在或已过期"
		}
		record.DurationMS = time.Since(started).Milliseconds()
		logAttrs := []any{
			"group_id", claim.GroupID,
			"stage", stage,
			"reason", safeAuditErrorReason(err),
			"status", record.Status,
			"duration_ms", record.DurationMS,
		}
		var diag *diagnosticError
		if errors.As(err, &diag) && diag.status != 0 {
			logAttrs = append(logAttrs, "http_status", diag.status)
		} else if rate != nil && rate.StatusCode != 0 {
			logAttrs = append(logAttrs, "http_status", rate.StatusCode)
		}
		slog.Warn("group_evaluation.audit_failed", logAttrs...)
		if record.ID == 0 {
			err = r.store.InsertAudit(ctx, claim, &record)
		} else {
			err = r.store.UpdateAuditProgress(ctx, claim, record)
		}
		cancel()
		if err != nil {
			slog.Warn("group_evaluation.record_failed", "group_id", claim.GroupID)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.store.Finish(ctx, claim); err != nil {
		slog.Warn("group_evaluation.finish_failed", "group_id", claim.GroupID)
	}
}

func (r *Runner) audit(claim Claim, record *AuditRecord, started time.Time) (string, error) {
	ctx, cancel := context.WithTimeout(r.ctx, 45*time.Second)
	defer cancel()
	if ctx.Err() != nil || !r.enabled(ctx) {
		return "preflight", context.Canceled
	}
	req, err := r.store.Prepare(ctx, claim)
	if err != nil {
		return "prepare", err
	}
	created, err := r.client.createAudit(ctx, req, func() error { return r.store.ConsumeRequest(ctx, claim) })
	if err != nil {
		return "create", err
	}
	record.AuditID, record.ReportID, record.ReportURL, record.PollURL = created.ID, created.ReportID, created.ReportURL, created.PollURL
	record.Status, record.Sections, record.Skipped = created.Status, created.Sections, created.Skipped
	if record.Sections == nil {
		record.Sections = []string{}
	}
	if created.ExpiresAt > 0 {
		record.ExpiresAt = new(time.Unix(created.ExpiresAt, 0))
	}
	if err = r.store.InsertAudit(ctx, claim, record); err != nil {
		return "insert", err
	}
	cancel()
	pollCtx, stop := context.WithTimeout(r.ctx, min(time.Duration(claim.TimeoutSeconds+120)*time.Second, 14*time.Minute))
	defer stop()
	ticker := time.NewTicker(r.pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-pollCtx.Done():
			return "poll", pollCtx.Err()
		case <-ticker.C:
		}
		poll, err := r.client.pollAudit(pollCtx, created.PollURL, req.APIKey)
		if err != nil {
			return "poll", err
		}
		if poll.ID != "" && poll.ID != created.ID {
			return "poll", diagErr(errResponse, "mismatched_audit_id", 200)
		}
		// Keep the last persisted snapshot if the new payload cannot be stored.
		next := *record
		if err = next.applyPoll(poll); err != nil {
			return "apply", err
		}
		next.DurationMS = time.Since(started).Milliseconds()
		if err = r.store.UpdateAuditProgress(pollCtx, claim, next); err != nil {
			return "update", err
		}
		*record = next
		if record.Status != "running" && record.Status != "queued" {
			return "", nil
		}
	}
}

func (r *Runner) Stop() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.stopped = true
	r.cancel()
	r.mu.Unlock()
	r.wg.Wait()
}
