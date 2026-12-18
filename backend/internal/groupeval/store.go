package groupeval

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

type SecretEncryptor interface {
	Encrypt(string) (string, error)
	Decrypt(string) (string, error)
}

type Store struct {
	db             *sql.DB
	encryptor      SecretEncryptor
	defaultBaseURL func(context.Context) string
}

func NewStore(db *sql.DB, encryptor SecretEncryptor, defaultBaseURL func(context.Context) string) *Store {
	return &Store{db: db, encryptor: encryptor, defaultBaseURL: defaultBaseURL}
}

func (s *Store) DefaultBaseURL(ctx context.Context) string {
	if s.defaultBaseURL == nil {
		return ""
	}
	return strings.TrimSpace(s.defaultBaseURL(ctx))
}

func (s *Store) effectiveBaseURL(ctx context.Context, c Config) string {
	if c.BaseURL != "" {
		return c.BaseURL
	}
	return s.DefaultBaseURL(ctx)
}

const configColumns = `g.id,g.name,g.platform,COALESCE(e.revision,0),COALESCE(e.enabled,false),
 COALESCE(e.automatic AND e.next_run_at IS NOT NULL,false),COALESCE(e.interval_seconds,3600),COALESCE(e.daily_limit,24),
 CASE WHEN e.usage_date=(NOW() AT TIME ZONE 'UTC')::date THEN e.used_requests ELSE 0 END,
 COALESCE(e.base_url,''),COALESCE(e.api_key_encrypted<>'',false),COALESCE(e.api_key_masked,''),
 COALESCE(e.model,''),COALESCE(e.protocol,'auto'),COALESCE(e.timeout_seconds,360),COALESCE(e.preset,'fast'),COALESCE(e.sections,'[]'::jsonb),
 COALESCE(e.claude_deep,false),COALESCE(e.force_cache,false),COALESCE(e.conversation,false),COALESCE(e.pelican,false),
 COALESCE(e.iq_vision_only,false),COALESCE(e.show_report_link,true),e.last_run_at,e.next_run_at,COALESCE(e.leased_until>NOW(),false)`

type scanner interface{ Scan(...any) error }

func scanConfig(row scanner, extra ...any) (Config, error) {
	var c Config
	var sections []byte
	fields := []any{&c.GroupID, &c.GroupName, &c.GroupPlatform, &c.Revision, &c.Enabled, &c.Automatic, &c.IntervalSeconds, &c.DailyLimit, &c.UsedRequests,
		&c.BaseURL, &c.HasAPIKey, &c.APIKeyMasked, &c.Model, &c.Protocol, &c.TimeoutSeconds, &c.Preset, &sections, &c.ClaudeDeep, &c.ForceCache,
		&c.Conversation, &c.Pelican, &c.IQVisionOnly, &c.ShowReportLink, &c.LastRunAt, &c.NextRunAt, &c.Running}
	err := row.Scan(append(fields, extra...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return Config{}, ErrNotFound
	}
	if err == nil {
		err = json.Unmarshal(sections, &c.Sections)
	}
	return c, err
}

// Read only the summary fields. In particular, avoid loading full probe and
// verdict payloads for every group on the list page.
const configQuery = `SELECT ` + configColumns + `, (
 SELECT json_agg(a ORDER BY a.created_at DESC,a.id DESC) FROM (
   SELECT id,status,created_at,total_mode,total_score,total_max,capability_score,capability_max,preset,report_url,
     CASE WHEN cert IS NOT NULL THEN json_build_object('cert_no',cert->'cert_no') END AS cert,
     json_build_object('token_inflation',json_build_object('status',verdict#>'{token_inflation,status}',
       'input_inflation_pct',verdict#>'{token_inflation,input_inflation_pct}',
       'output_inflation_pct',verdict#>'{token_inflation,output_inflation_pct}')) AS verdict
   FROM group_evaluation_audits WHERE group_id=g.id ORDER BY created_at DESC,id DESC LIMIT $1
 ) a) FROM groups g LEFT JOIN group_evaluation_configs e ON e.group_id=g.id
 WHERE g.deleted_at IS NULL AND g.status='active'`

func readConfig(row scanner) (Config, error) {
	var raw []byte
	c, err := scanConfig(row, &raw)
	if err != nil || len(raw) == 0 {
		return c, err
	}
	var records []AuditRecord
	if err = json.Unmarshal(raw, &records); err != nil {
		return Config{}, err
	}
	c.Summary = summarize(records)
	return c, nil
}

func (s *Store) List(ctx context.Context) ([]Config, error) {
	rows, err := s.db.QueryContext(ctx, configQuery+` ORDER BY g.id`, HistoryLimit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []Config{}
	for rows.Next() {
		c, err := readConfig(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

func (s *Store) Get(ctx context.Context, id int64) (Config, error) {
	return readConfig(s.db.QueryRowContext(ctx, configQuery+` AND g.id=$2`, HistoryLimit, id))
}

func maskKey(key string) string {
	r := []rune(key)
	if len(r) < 10 {
		return "***"
	}
	return string(r[:4]) + "***" + string(r[len(r)-4:])
}

func (s *Store) Save(ctx context.Context, c Config) (Config, error) {
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	if (c.Enabled || c.Automatic) && !validBaseURL(s.effectiveBaseURL(ctx, c)) {
		return Config{}, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Config{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var id int64
	// Allow an audit insert's foreign-key check while waiting for the config row.
	err = tx.QueryRowContext(ctx, `SELECT id FROM groups WHERE id=$1 AND deleted_at IS NULL AND status='active' FOR NO KEY UPDATE`, c.GroupID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return Config{}, ErrNotFound
	}
	if err != nil {
		return Config{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO group_evaluation_configs(group_id,revision) VALUES($1,0) ON CONFLICT DO NOTHING`, id); err != nil {
		return Config{}, err
	}
	var revision int64
	var busy bool
	var encrypted, masked string
	err = tx.QueryRowContext(ctx, `SELECT revision,COALESCE(leased_until>NOW(),false),api_key_encrypted,api_key_masked
 FROM group_evaluation_configs WHERE group_id=$1 FOR UPDATE`, id).Scan(&revision, &busy, &encrypted, &masked)
	if err != nil {
		return Config{}, err
	}
	if busy {
		return Config{}, ErrBusy
	}
	if revision != c.Revision {
		return Config{}, ErrConflict
	}
	switch {
	case c.ClearAPIKey:
		encrypted, masked = "", ""
	case c.APIKey != "":
		encrypted, err = s.encryptor.Encrypt(c.APIKey)
		if err != nil || encrypted == "" || encrypted == c.APIKey {
			return Config{}, errors.New("evaluation key encryption failed")
		}
		masked = maskKey(c.APIKey)
	}
	if (c.Enabled || c.Automatic) && encrypted == "" {
		return Config{}, ErrInvalid
	}
	sections, err := json.Marshal(c.Sections)
	if err != nil {
		return Config{}, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE group_evaluation_configs SET revision=revision+1,updated_at=NOW(),
 enabled=$2,automatic=$3,interval_seconds=$4,daily_limit=$5,base_url=$6,api_key_encrypted=$7,api_key_masked=$8,
 model=$9,protocol=$10,timeout_seconds=$11,preset=$12,sections=$13,claude_deep=$14,force_cache=$15,
 conversation=$16,pelican=$17,iq_vision_only=$18,show_report_link=$19,
 next_run_at=CASE WHEN NOT $3 THEN NULL
 WHEN automatic AND next_run_at IS NOT NULL AND interval_seconds=$4::integer THEN next_run_at
 ELSE NOW()+make_interval(secs=>$4::integer) END WHERE group_id=$1`,
		id, c.Enabled, c.Automatic, c.IntervalSeconds, c.DailyLimit, c.BaseURL, encrypted, masked, c.Model, c.Protocol, c.TimeoutSeconds, c.Preset, string(sections),
		c.ClaudeDeep, c.ForceCache, c.Conversation, c.Pelican, c.IQVisionOnly, c.ShowReportLink)
	if err != nil {
		return Config{}, err
	}
	if err = tx.Commit(); err != nil {
		return Config{}, err
	}
	return s.Get(ctx, id)
}

func (s *Store) Records(ctx context.Context, groupID int64) ([]AuditRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,group_id,audit_id,report_id,report_url,status,model,protocol,preset,sections,skipped,
 total_mode,total_score,total_max,capability_score,capability_max,verdict,probes,cert,error,duration_ms,expires_at,created_at,updated_at
 FROM group_evaluation_audits WHERE group_id=$1 ORDER BY created_at DESC,id DESC LIMIT $2`, groupID, HistoryLimit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	records := []AuditRecord{}
	for rows.Next() {
		var r AuditRecord
		var sections, cert []byte
		if err = rows.Scan(&r.ID, &r.GroupID, &r.AuditID, &r.ReportID, &r.ReportURL, &r.Status, &r.Model, &r.Protocol, &r.Preset, &sections, &r.Skipped,
			&r.TotalMode, &r.TotalScore, &r.TotalMax, &r.CapabilityScore, &r.CapabilityMax, &r.Verdict, &r.Probes, &cert, &r.Error, &r.DurationMS, &r.ExpiresAt, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(sections, &r.Sections); err != nil {
			return nil, err
		}
		r.Cert = cert
		records = append(records, r)
	}
	return records, rows.Err()
}

func (s *Store) Report(ctx context.Context, groupID, recordID int64) (string, string, error) {
	var id, sig string
	err := s.db.QueryRowContext(ctx, `SELECT report_id,COALESCE(cert->>'sig','') FROM group_evaluation_audits
 WHERE group_id=$1 AND id=$2 AND report_id<>''`, groupID, recordID).Scan(&id, &sig)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return id, sig, err
}

func (s *Store) Due(ctx context.Context) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT e.group_id FROM group_evaluation_configs e JOIN groups g ON g.id=e.group_id
 WHERE g.deleted_at IS NULL AND g.status='active' AND e.automatic AND e.model<>'' AND e.api_key_encrypted<>''
 AND e.next_run_at<=NOW() AND (e.leased_until IS NULL OR e.leased_until<=NOW())
 ORDER BY e.next_run_at,e.last_run_at NULLS FIRST,e.group_id LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

type Claim struct {
	Config
	Token        string
	Scheduled    bool
	encryptedKey string
	slot         time.Time
}

const rateQuery = `SELECT next_create_allowed_at,GREATEST(0,CEIL(EXTRACT(EPOCH FROM next_create_allowed_at-statement_timestamp())))::integer
 FROM group_evaluation_rate_limit WHERE id=1`

func (s *Store) RateLimit(ctx context.Context) (RateLimitStatus, error) {
	var status RateLimitStatus
	err := s.db.QueryRowContext(ctx, rateQuery).Scan(&status.NextAllowedAt, &status.CooldownSeconds)
	if status.CooldownSeconds == 0 {
		status.NextAllowedAt = nil
	}
	return status, err
}

func (s *Store) Claim(ctx context.Context, id int64, scheduled bool, req RunRequest) (Claim, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Claim{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(279,1)`); err != nil {
		return Claim{}, err
	}
	var claim Claim
	var due bool
	c, err := scanConfig(tx.QueryRowContext(ctx, `SELECT `+configColumns+`,e.api_key_encrypted,COALESCE(e.next_run_at<=NOW(),false)
 FROM groups g JOIN group_evaluation_configs e ON e.group_id=g.id
 WHERE g.id=$1 AND g.deleted_at IS NULL AND g.status='active' FOR UPDATE OF e`, id), &claim.encryptedKey, &due)
	if err != nil {
		return Claim{}, err
	}
	override := req.Preset != "" || len(req.Sections) > 0
	if c.Model == "" || !c.HasAPIKey || (scheduled && (!c.Automatic || !due || override)) {
		return Claim{}, ErrDisabled
	}
	if c.Running {
		return Claim{}, ErrBusy
	}
	if override {
		c.Preset, c.Sections = req.Preset, req.Sections
	}
	if err = c.Validate(); err != nil {
		return Claim{}, err
	}
	if len(c.Sections) > 0 {
		c.Preset = ""
	} else if c.Preset == "" {
		c.Preset = "fast"
	}
	var next time.Time
	var cooldown int
	if err = tx.QueryRowContext(ctx, rateQuery+` FOR UPDATE`).Scan(&next, &cooldown); err != nil {
		return Claim{}, err
	}
	if cooldown > 0 {
		if scheduled {
			if _, err = tx.ExecContext(ctx, `UPDATE group_evaluation_configs SET next_run_at=$2 WHERE group_id=$1`, id, next); err != nil {
				return Claim{}, err
			}
			if err = tx.Commit(); err != nil {
				return Claim{}, err
			}
		}
		return Claim{}, limited(429, cooldown)
	}
	var active int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_evaluation_configs WHERE leased_until>NOW()`).Scan(&active); err != nil {
		return Claim{}, err
	}
	if active >= 4 {
		return Claim{}, ErrBusy
	}
	if c.UsedRequests >= c.DailyLimit {
		if scheduled {
			if _, err = tx.ExecContext(ctx, `UPDATE group_evaluation_configs SET next_run_at=((NOW() AT TIME ZONE 'UTC')::date+1)::timestamp AT TIME ZONE 'UTC' WHERE group_id=$1`, id); err != nil {
				return Claim{}, err
			}
			if err = tx.Commit(); err != nil {
				return Claim{}, err
			}
		}
		return Claim{}, ErrBudget
	}
	claim.Config, claim.Token, claim.Scheduled = c, uuid.NewString(), scheduled
	// Use the statement clock after waiting for the advisory lock, since NOW()
	// would include the time spent waiting in this transaction.
	err = tx.QueryRowContext(ctx, `UPDATE group_evaluation_rate_limit SET next_create_allowed_at=statement_timestamp()+INTERVAL '60 seconds',updated_at=statement_timestamp()
 WHERE id=1 RETURNING next_create_allowed_at`).Scan(&claim.slot)
	if err != nil {
		return Claim{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE group_evaluation_configs SET lease_token=$2,leased_until=statement_timestamp()+INTERVAL '15 minutes' WHERE group_id=$1`, id, claim.Token); err != nil {
		return Claim{}, err
	}
	if err = tx.Commit(); err != nil {
		return Claim{}, err
	}
	return claim, nil
}

func (s *Store) Prepare(ctx context.Context, claim Claim) (CreateAuditRequest, error) {
	key, err := s.encryptor.Decrypt(claim.encryptedKey)
	if err != nil {
		return CreateAuditRequest{}, errors.New("evaluation key decryption failed")
	}
	return CreateAuditRequest{BaseURL: s.effectiveBaseURL(ctx, claim.Config), APIKey: key, Model: claim.Model, Protocol: claim.Protocol, Timeout: claim.TimeoutSeconds,
		Preset: claim.Preset, Sections: claim.Sections, ClaudeDeep: claim.ClaudeDeep, ForceCache: claim.ForceCache, Conversation: claim.Conversation, Pelican: claim.Pelican, IQVisionOnly: claim.IQVisionOnly}, nil
}

// Recheck ownership at dispatch and measure the cooldown from the actual send,
// even when decrypting the key or resolving site settings took time.
func (s *Store) ConsumeRequest(ctx context.Context, claim Claim) error {
	result, err := s.db.ExecContext(ctx, `WITH slot AS (
 UPDATE group_evaluation_rate_limit SET next_create_allowed_at=NOW()+INTERVAL '60 seconds',updated_at=NOW()
 WHERE id=1 AND next_create_allowed_at=$4 RETURNING id)
 UPDATE group_evaluation_configs e SET
 used_requests=CASE WHEN usage_date=(NOW() AT TIME ZONE 'UTC')::date THEN used_requests+1 ELSE 1 END,
 usage_date=(NOW() AT TIME ZONE 'UTC')::date
 FROM groups g,slot WHERE g.id=e.group_id AND g.status='active' AND g.deleted_at IS NULL
 AND e.group_id=$1 AND lease_token=$2 AND leased_until>NOW() AND revision=$3
 AND (usage_date IS DISTINCT FROM (NOW() AT TIME ZONE 'UTC')::date OR used_requests<daily_limit)`, claim.GroupID, claim.Token, claim.Revision, claim.slot)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return ErrBudget
	}
	return err
}

func (s *Store) BackoffCreateSlot(ctx context.Context, seconds int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE group_evaluation_rate_limit SET next_create_allowed_at=GREATEST(next_create_allowed_at,NOW()+make_interval(secs=>$1)),updated_at=NOW() WHERE id=1`, seconds)
	return err
}

func (s *Store) InsertAudit(ctx context.Context, claim Claim, r *AuditRecord) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	sections, err := json.Marshal(r.Sections)
	if err != nil {
		return err
	}
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO group_evaluation_audits(group_id,audit_id,report_id,report_url,poll_url,status,model,protocol,preset,sections,skipped,error,duration_ms,expires_at)
 SELECT group_id,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15 FROM group_evaluation_configs
 WHERE group_id=$1 AND lease_token=$2 AND leased_until>NOW() FOR UPDATE RETURNING id`,
		claim.GroupID, claim.Token, r.AuditID, r.ReportID, r.ReportURL, r.PollURL, r.Status, r.Model, r.Protocol,
		r.Preset, string(sections), string(r.Skipped), r.Error, r.DurationMS, r.ExpiresAt).Scan(&id)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM group_evaluation_audits WHERE group_id=$1 AND id IN
 (SELECT id FROM group_evaluation_audits WHERE group_id=$1 ORDER BY created_at DESC,id DESC OFFSET $2)`, claim.GroupID, HistoryLimit)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	r.ID = id
	return nil
}

func (s *Store) UpdateAuditProgress(ctx context.Context, claim Claim, r AuditRecord) error {
	var cert any
	if len(r.Cert) > 0 {
		cert = string(r.Cert)
	}
	result, err := s.db.ExecContext(ctx, `UPDATE group_evaluation_audits a SET status=$4,report_id=$5,report_url=$6,total_mode=$7,total_score=$8,total_max=$9,
 capability_score=$10,capability_max=$11,verdict=$12,probes=$13,cert=$14,error=$15,duration_ms=$16,expires_at=$17,updated_at=NOW()
 FROM group_evaluation_configs e WHERE a.id=$1 AND a.group_id=$2 AND e.group_id=a.group_id AND e.lease_token=$3 AND e.leased_until>NOW()`,
		r.ID, claim.GroupID, claim.Token, r.Status, r.ReportID, r.ReportURL, r.TotalMode, r.TotalScore, r.TotalMax, r.CapabilityScore, r.CapabilityMax, string(r.Verdict), string(r.Probes), cert, r.Error, r.DurationMS, r.ExpiresAt)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return ErrNotFound
	}
	return err
}

func (s *Store) Finish(ctx context.Context, claim Claim) error {
	_, err := s.db.ExecContext(ctx, `UPDATE group_evaluation_configs SET lease_token=NULL,leased_until=NULL,last_run_at=NOW(),
 next_run_at=CASE WHEN $3 AND automatic AND next_run_at IS NOT NULL THEN NOW()+make_interval(secs=>interval_seconds) ELSE next_run_at END
 WHERE group_id=$1 AND lease_token=$2`, claim.GroupID, claim.Token, claim.Scheduled)
	return err
}
