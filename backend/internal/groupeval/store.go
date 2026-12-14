package groupeval

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

const configColumns = `g.id,g.name,g.platform,COALESCE(e.revision,0),COALESCE(e.enabled,false),
 COALESCE(e.candy_enabled,true),COALESCE(e.pelican_enabled,false),COALESCE(e.automatic AND e.next_run_at IS NOT NULL,false),
 COALESCE(e.interval_seconds,600),COALESCE(e.model,''),COALESCE(e.effort,'low'),
 COALESCE(e.runs,3),COALESCE(e.daily_limit,100),
 CASE WHEN e.usage_date=(NOW() AT TIME ZONE 'UTC')::date THEN COALESCE(e.used_requests,0) ELSE 0 END,
 e.last_run_at,e.next_run_at,
 COALESCE(e.leased_until>NOW(),false)`

type scanner interface{ Scan(...any) error }

func scanConfig(row scanner) (Config, error) {
	var c Config
	err := row.Scan(&c.GroupID, &c.GroupName, &c.GroupPlatform, &c.Revision, &c.Enabled, &c.CandyEnabled,
		&c.PelicanEnabled, &c.Automatic, &c.IntervalSeconds, &c.Model, &c.Effort,
		&c.Runs, &c.DailyLimit, &c.UsedRequests, &c.LastRunAt, &c.NextRunAt, &c.Running)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return c, err
}

func (s *Store) loadSummaries(ctx context.Context, groupID *int64) (map[int64]Summary, error) {
	query := `SELECT group_id, kind,
 COUNT(*)::int,
 COUNT(*) FILTER (WHERE status IN ('passed','mismatch'))::int,
 COUNT(*) FILTER (WHERE status='passed')::int,
 COUNT(*) FILTER (WHERE status='generated')::int,
 COUNT(*) FILTER (WHERE status='error')::int,
 COALESCE((ARRAY_AGG(status ORDER BY created_at DESC, id DESC))[1],''),
 MAX(created_at)
 FROM (
  SELECT group_id, kind, status, created_at, id,
         ROW_NUMBER() OVER (PARTITION BY group_id, kind ORDER BY created_at DESC, id DESC) AS rn
  FROM group_evaluation_records
  WHERE ($2::bigint IS NULL OR group_id=$2)
 ) ranked
 WHERE rn <= $1
 GROUP BY group_id, kind`
	rows, err := s.db.QueryContext(ctx, query, HistoryLimit, groupID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	summaries := map[int64]Summary{}
	for rows.Next() {
		var gid int64
		var kind, lastStatus string
		var total, evaluated, passed, generated, errCount int
		var lastAt sql.NullTime
		if err := rows.Scan(&gid, &kind, &total, &evaluated, &passed, &generated, &errCount, &lastStatus, &lastAt); err != nil {
			return nil, err
		}
		sum := summaries[gid]
		var ts *time.Time
		if lastAt.Valid {
			t := lastAt.Time
			ts = &t
		}
		switch kind {
		case "candy":
			sum.CandyTotal = total
			sum.CandyEvaluated = evaluated
			sum.CandyPassed = passed
			sum.CandyErrors = errCount
			sum.CandyLastStatus = lastStatus
			sum.CandyLastAt = ts
		case "pelican":
			sum.PelicanTotal = total
			sum.PelicanGenerated = generated
			sum.PelicanErrors = errCount
			sum.PelicanLastStatus = lastStatus
			sum.PelicanLastAt = ts
		}
		summaries[gid] = sum
	}
	return summaries, rows.Err()
}

func (s *Store) List(ctx context.Context) ([]Config, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+configColumns+` FROM groups g
 LEFT JOIN group_evaluation_configs e ON e.group_id=g.id
 WHERE g.deleted_at IS NULL AND g.status='active' ORDER BY g.id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []Config{}
	for rows.Next() {
		c, err := scanConfig(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return items, nil
	}
	summaries, err := s.loadSummaries(ctx, nil)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Summary = summaries[items[i].GroupID]
	}
	return items, nil
}

func (s *Store) Get(ctx context.Context, id int64) (Config, error) {
	c, err := scanConfig(s.db.QueryRowContext(ctx, `SELECT `+configColumns+` FROM groups g
 LEFT JOIN group_evaluation_configs e ON e.group_id=g.id
 WHERE g.id=$1 AND g.deleted_at IS NULL AND g.status='active'`, id))
	if err != nil {
		return Config{}, err
	}
	summaries, err := s.loadSummaries(ctx, &id)
	if err != nil {
		return Config{}, err
	}
	c.Summary = summaries[id]
	return c, nil
}

func (s *Store) Save(ctx context.Context, c Config) (Config, error) {
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Config{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var name, platform string
	err = tx.QueryRowContext(ctx, `SELECT name,platform FROM groups WHERE id=$1 AND deleted_at IS NULL AND status='active' FOR UPDATE`, c.GroupID).Scan(&name, &platform)
	if errors.Is(err, sql.ErrNoRows) {
		return Config{}, ErrNotFound
	}
	if err != nil {
		return Config{}, err
	}
	if (c.Enabled || c.Automatic) && platform != "openai" {
		return Config{}, ErrInvalid
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO group_evaluation_configs(group_id,revision) VALUES($1,0) ON CONFLICT DO NOTHING`, c.GroupID); err != nil {
		return Config{}, err
	}
	var revision int64
	var busy bool
	if err = tx.QueryRowContext(ctx, `SELECT revision,COALESCE(leased_until>NOW(),false) FROM group_evaluation_configs WHERE group_id=$1 FOR UPDATE`, c.GroupID).Scan(&revision, &busy); err != nil {
		return Config{}, err
	}
	if busy {
		return Config{}, ErrBusy
	}
	if revision != c.Revision {
		return Config{}, ErrConflict
	}
	_, err = tx.ExecContext(ctx, `UPDATE group_evaluation_configs SET revision=revision+1,
 enabled=$2,candy_enabled=$3,pelican_enabled=$4,automatic=$5,interval_seconds=$6,
 model=$7,effort=$8,runs=$9,daily_limit=$10,updated_at=NOW(),
 next_run_at=CASE WHEN NOT $5 THEN NULL
 WHEN automatic AND next_run_at IS NOT NULL AND interval_seconds=$6::integer THEN next_run_at
 ELSE NOW()+make_interval(secs=>$6::integer) END
 WHERE group_id=$1`, c.GroupID, c.Enabled, c.CandyEnabled, c.PelicanEnabled, c.Automatic,
		c.IntervalSeconds, c.Model, c.Effort, c.Runs, c.DailyLimit)
	if err != nil {
		return Config{}, err
	}
	if err = tx.Commit(); err != nil {
		return Config{}, err
	}
	return s.Get(ctx, c.GroupID)
}

func (s *Store) Records(ctx context.Context, c Config, admin bool) (map[string][]Record, error) {
	result := map[string][]Record{"candy": {}, "pelican": {}}
	for _, kind := range []string{"candy", "pelican"} {
		if !admin && ((kind == "candy" && !c.CandyEnabled) || (kind == "pelican" && !c.PelicanEnabled)) {
			continue
		}
		rows, err := s.db.QueryContext(ctx, `SELECT id,kind,status,model,effort,created_at,answer,html,error,duration_ms,expected_answer,prompt_version
 FROM group_evaluation_records WHERE group_id=$1 AND kind=$2 ORDER BY created_at DESC,id DESC LIMIT $3`, c.GroupID, kind, HistoryLimit)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var r Record
			if err = rows.Scan(&r.ID, &r.Kind, &r.Status, &r.Model, &r.Effort, &r.CreatedAt, &r.Answer, &r.HTML, &r.Error, &r.DurationMS, &r.ExpectedAnswer, &r.PromptVersion); err != nil {
				_ = rows.Close()
				return nil, err
			}
			result[kind] = append(result[kind], r)
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (s *Store) Due(ctx context.Context) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT e.group_id FROM group_evaluation_configs e JOIN groups g ON g.id=e.group_id
 WHERE g.deleted_at IS NULL AND g.status='active' AND g.platform='openai'
 AND e.automatic AND e.model<>'' AND (e.candy_enabled OR e.pelican_enabled) AND e.next_run_at<=NOW()
 AND (e.leased_until IS NULL OR e.leased_until<=NOW()) ORDER BY e.next_run_at,e.group_id LIMIT 20`)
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
	Token     string
	Scheduled bool
}

// Claim checks capacity for the whole batch. Its exclusive lease prevents any
// other worker from consuming this group's quota while the batch is running.
func (s *Store) Claim(ctx context.Context, id int64, scheduled bool, req RunRequest) (Claim, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Claim{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(276,1)`); err != nil {
		return Claim{}, err
	}
	c, err := scanConfig(tx.QueryRowContext(ctx, `SELECT `+configColumns+` FROM groups g
 JOIN group_evaluation_configs e ON e.group_id=g.id
 WHERE g.id=$1 AND g.deleted_at IS NULL AND g.status='active' FOR UPDATE OF e`, id))
	if err != nil {
		return Claim{}, err
	}
	c.Model = strings.TrimSpace(c.Model)
	if c.GroupPlatform != "openai" || c.Model == "" {
		return Claim{}, ErrDisabled
	}
	if scheduled && (!c.Automatic || c.NextRunAt == nil || c.NextRunAt.After(time.Now()) || req != (RunRequest{})) {
		return Claim{}, ErrDisabled
	}
	if c.Running {
		return Claim{}, ErrBusy
	}
	switch req.Kind {
	case "":
		if req.Runs != 0 {
			return Claim{}, ErrInvalid
		}
		if !c.CandyEnabled && !c.PelicanEnabled {
			return Claim{}, ErrDisabled
		}
	case "candy", "pelican":
		if req.Runs != 0 && req.Runs != 1 {
			return Claim{}, ErrInvalid
		}
		c.CandyEnabled, c.PelicanEnabled, c.Runs = req.Kind == "candy", req.Kind == "pelican", 1
	default:
		return Claim{}, ErrInvalid
	}
	if err = c.Validate(); err != nil {
		return Claim{}, err
	}
	var active int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_evaluation_configs WHERE leased_until>NOW()`).Scan(&active); err != nil {
		return Claim{}, err
	}
	if active >= 2 {
		return Claim{}, ErrBusy
	}
	if c.UsedRequests+c.RequestsPerRun() > c.DailyLimit {
		if scheduled {
			// Avoid rescanning a capped group every second.
			if _, err = tx.ExecContext(ctx, `UPDATE group_evaluation_configs SET next_run_at=((NOW() AT TIME ZONE 'UTC')::date+1)::timestamp AT TIME ZONE 'UTC' WHERE group_id=$1`, id); err != nil {
				return Claim{}, err
			}
			if err = tx.Commit(); err != nil {
				return Claim{}, err
			}
		}
		return Claim{}, ErrBudget
	}
	token := uuid.NewString()
	_, err = tx.ExecContext(ctx, `UPDATE group_evaluation_configs SET lease_token=$2,leased_until=NOW()+INTERVAL '20 minutes' WHERE group_id=$1`, id, token)
	if err != nil {
		return Claim{}, err
	}
	if err = tx.Commit(); err != nil {
		return Claim{}, err
	}
	return Claim{Config: c, Token: token, Scheduled: scheduled}, nil
}

// ConsumeRequest runs at the HTTP send boundary. Count failed upstream attempts,
// but not admission failures, skipped samples or an interrupted batch's remainder.
func (s *Store) ConsumeRequest(ctx context.Context, claim Claim) error {
	result, err := s.db.ExecContext(ctx, `UPDATE group_evaluation_configs e SET
 used_requests=CASE WHEN usage_date=(NOW() AT TIME ZONE 'UTC')::date THEN used_requests+1 ELSE 1 END,
 usage_date=(NOW() AT TIME ZONE 'UTC')::date
 FROM groups g WHERE g.id=e.group_id AND g.status='active' AND g.deleted_at IS NULL AND g.platform='openai'
 AND e.group_id=$1 AND lease_token=$2 AND leased_until>NOW() AND revision=$3
 AND (usage_date IS DISTINCT FROM (NOW() AT TIME ZONE 'UTC')::date OR used_requests<daily_limit)`, claim.GroupID, claim.Token, claim.Revision)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrBudget
	}
	return nil
}

func (s *Store) Append(ctx context.Context, claim Claim, r Record) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var owned int64
	if err = tx.QueryRowContext(ctx, `SELECT group_id FROM group_evaluation_configs
 WHERE group_id=$1 AND lease_token=$2 AND leased_until>NOW() FOR UPDATE`, claim.GroupID, claim.Token).Scan(&owned); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO group_evaluation_records(group_id,kind,status,model,effort,answer,html,error,duration_ms,expected_answer,prompt_version)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, claim.GroupID, r.Kind, r.Status, r.Model, r.Effort, r.Answer, r.HTML, r.Error, r.DurationMS, r.ExpectedAnswer, r.PromptVersion)
	if err != nil {
		return err
	}
	// Evaluation output is untrusted and potentially large; bound stored history
	// as well as public responses, independently for each test kind.
	_, err = tx.ExecContext(ctx, `DELETE FROM group_evaluation_records WHERE group_id=$1 AND kind=$2 AND id NOT IN
 (SELECT id FROM group_evaluation_records WHERE group_id=$1 AND kind=$2 ORDER BY created_at DESC,id DESC LIMIT $3)`, claim.GroupID, r.Kind, HistoryLimit)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Finish(ctx context.Context, claim Claim) error {
	_, err := s.db.ExecContext(ctx, `UPDATE group_evaluation_configs SET lease_token=NULL,leased_until=NULL,last_run_at=NOW(),
 next_run_at=CASE WHEN $3 AND automatic AND next_run_at IS NOT NULL THEN NOW()+make_interval(secs=>interval_seconds) ELSE next_run_at END
 WHERE group_id=$1 AND lease_token=$2`, claim.GroupID, claim.Token, claim.Scheduled)
	return err
}
