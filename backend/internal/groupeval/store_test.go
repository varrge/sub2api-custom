package groupeval

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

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
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := sql.Open("postgres", u.String())
	require.NoError(t, err)
	db.SetMaxOpenConns(16)
	t.Cleanup(func() {
		_ = db.Close()
		_, _ = admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
		_ = admin.Close()
	})
	_, err = db.Exec(`CREATE TABLE groups(id BIGINT PRIMARY KEY,name TEXT,platform TEXT,status TEXT,deleted_at TIMESTAMPTZ);
 INSERT INTO groups VALUES(1,'One','openai','active',NULL),(2,'Two','openai','active',NULL),(3,'Three','openai','active',NULL)`)
	require.NoError(t, err)
	raw, err := os.ReadFile(filepath.Join("..", "..", "migrations", "276_group_evaluations.sql"))
	require.NoError(t, err)
	_, err = db.Exec(string(raw))
	require.NoError(t, err)
	return NewStore(db), db
}

func saveEnabled(t *testing.T, s *Store, id int64) Config {
	t.Helper()
	c := DefaultConfig(id, "")
	c.Enabled, c.PelicanEnabled, c.Model = true, true, "test-model"
	out, err := s.Save(context.Background(), c)
	require.NoError(t, err)
	return out
}

func TestPostgresLatestTenIndependentKindsAndGroups(t *testing.T) {
	s, _ := evaluationDB(t)
	ctx := context.Background()
	c := saveEnabled(t, s, 1)
	saveEnabled(t, s, 2)
	claim, err := s.Claim(ctx, 1, false, RunRequest{})
	require.NoError(t, err)
	for i := 0; i < 12; i++ {
		for _, kind := range []string{"candy", "pelican"} {
			r := Record{Kind: kind, Status: "passed", Model: "test-model", Effort: "low", Answer: fmt.Sprint(i)}
			if kind == "pelican" {
				r.Status, r.HTML = "generated", "<html>test</html>"
			}
			require.NoError(t, s.Append(ctx, claim, r))
		}
	}
	history, err := s.Records(ctx, c, false)
	require.NoError(t, err)
	for _, kind := range []string{"candy", "pelican"} {
		require.Len(t, history[kind], 10)
		require.Equal(t, "11", history[kind][0].Answer)
		require.Equal(t, "2", history[kind][9].Answer)
	}
	loaded, err := s.Get(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 10, loaded.Summary.CandyTotal)
	require.Equal(t, 10, loaded.Summary.CandyPassed)
	require.Equal(t, 10, loaded.Summary.PelicanGenerated)
	require.Zero(t, loaded.UsedRequests, "inserting records does not consume HTTP quota")
	other, err := s.Get(ctx, 2)
	require.NoError(t, err)
	history, err = s.Records(ctx, other, false)
	require.NoError(t, err)
	require.Empty(t, history["candy"])
	c.CandyEnabled = false
	history, err = s.Records(ctx, c, false)
	require.NoError(t, err)
	require.Empty(t, history["candy"])
	require.Len(t, history["pelican"], 10)
	require.NoError(t, s.Finish(ctx, claim))
}

func TestPostgresClaimConcurrencyBudgetAndRevision(t *testing.T) {
	s, db := evaluationDB(t)
	ctx := context.Background()
	c := saveEnabled(t, s, 1)
	c.DailyLimit = c.RequestsPerRun()
	c, err := s.Save(ctx, c)
	require.NoError(t, err)
	saveEnabled(t, s, 2)
	saveEnabled(t, s, 3)
	var successes atomic.Int32
	var wg sync.WaitGroup
	claims := make(chan Claim, 12)
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			claim, err := s.Claim(ctx, 1, false, RunRequest{})
			if err == nil {
				successes.Add(1)
				claims <- claim
			}
		}()
	}
	wg.Wait()
	require.Equal(t, int32(1), successes.Load())
	first := <-claims
	_, err = s.Save(ctx, c)
	require.ErrorIs(t, err, ErrBusy)
	second, err := s.Claim(ctx, 2, false, RunRequest{})
	require.NoError(t, err)
	_, err = s.Claim(ctx, 3, false, RunRequest{})
	require.ErrorIs(t, err, ErrBusy)
	for range c.RequestsPerRun() {
		require.NoError(t, s.ConsumeRequest(ctx, first))
	}
	require.ErrorIs(t, s.ConsumeRequest(ctx, first), ErrBudget)
	require.NoError(t, s.Finish(ctx, first))
	_, err = s.Claim(ctx, 1, false, RunRequest{})
	require.ErrorIs(t, err, ErrBudget)
	require.NoError(t, s.Finish(ctx, second))
	stale := c
	c, err = s.Save(ctx, c)
	require.NoError(t, err)
	_, err = s.Save(ctx, stale)
	require.ErrorIs(t, err, ErrConflict)
	_, err = db.Exec(`UPDATE group_evaluation_configs SET usage_date=CURRENT_DATE-2 WHERE group_id=1`)
	require.NoError(t, err)
	claim, err := s.Claim(ctx, 1, false, RunRequest{})
	require.NoError(t, err)
	require.NoError(t, s.Finish(ctx, claim))
}

func TestPostgresDueSkipsDeletedAndInactiveGroups(t *testing.T) {
	s, db := evaluationDB(t)
	_, err := db.Exec(`INSERT INTO groups(id,name,platform,status)
 SELECT i,'Disabled','openai','disabled' FROM generate_series(10,30) i;
 INSERT INTO group_evaluation_configs(group_id,enabled,automatic,candy_enabled,model,next_run_at)
 SELECT id,true,true,true,'test',NOW()-INTERVAL '1 hour' FROM groups WHERE id>=10;
 UPDATE groups SET status='active',deleted_at=NOW() WHERE id>=20;`)
	require.NoError(t, err)
	c := DefaultConfig(1, "")
	c.Enabled, c.Automatic, c.PelicanEnabled, c.Model = false, true, true, "test-model"
	_, err = s.Save(context.Background(), c)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE group_evaluation_configs SET next_run_at=NOW()-INTERVAL '1 minute' WHERE group_id=1`)
	require.NoError(t, err)
	ids, err := s.Due(context.Background())
	require.NoError(t, err)
	require.Equal(t, []int64{1}, ids)
	singleClaim, err := s.Claim(context.Background(), 1, false, RunRequest{Kind: "pelican"})
	require.NoError(t, err)
	require.False(t, singleClaim.CandyEnabled)
	require.True(t, singleClaim.PelicanEnabled)
	require.Equal(t, 1, singleClaim.RequestsPerRun())
	require.NoError(t, s.Finish(context.Background(), singleClaim))

	// A single check must leave the due cycle available. Only completing the
	// scheduled cycle should advance the next run, including for private groups.
	ctx := context.Background()
	scheduled, err := s.Claim(ctx, 1, true, RunRequest{})
	require.NoError(t, err)
	require.Equal(t, c.RequestsPerRun(), scheduled.RequestsPerRun())
	require.NoError(t, s.ConsumeRequest(ctx, scheduled))
	require.NoError(t, s.Finish(ctx, scheduled))
	after, err := s.Get(ctx, 1)
	require.NoError(t, err)
	require.NotNil(t, after.NextRunAt)
	require.NotNil(t, after.LastRunAt)
	require.Equal(t, time.Duration(c.IntervalSeconds)*time.Second, after.NextRunAt.Sub(*after.LastRunAt))
	require.Equal(t, 1, after.UsedRequests)
	_, err = s.Claim(ctx, 1, true, RunRequest{})
	require.ErrorIs(t, err, ErrDisabled)
}

func TestPostgresManualCheckNeverArmsOrDelaysSchedule(t *testing.T) {
	ctx := context.Background()
	s, db := evaluationDB(t)
	_, err := db.Exec(`INSERT INTO group_evaluation_configs(group_id,enabled,automatic,candy_enabled,model,next_run_at) VALUES (1,false,true,true,'demo',NULL),(2,true,true,true,'test',NOW()+INTERVAL '30 minutes')`)
	require.NoError(t, err)
	before, err := s.Get(ctx, 1)
	require.NoError(t, err)
	require.False(t, before.Automatic)
	raw, err := os.ReadFile(filepath.Join("..", "..", "migrations", "278_group_evaluation_scheduling.sql"))
	require.NoError(t, err)
	_, err = db.Exec(string(raw))
	require.NoError(t, err)
	for _, id := range []int64{1, 2} {
		before, err := s.Get(ctx, id)
		require.NoError(t, err)
		require.Equal(t, id == 2, before.Automatic)
		claim, err := s.Claim(ctx, id, false, RunRequest{Kind: "pelican"})
		require.NoError(t, err)
		require.NoError(t, s.ConsumeRequest(ctx, claim))
		require.NoError(t, s.Finish(ctx, claim))
		after, err := s.Get(ctx, id)
		require.NoError(t, err)
		require.Equal(t, before.NextRunAt, after.NextRunAt)
		require.Equal(t, 1, after.UsedRequests)
	}
	_, err = db.Exec(`UPDATE groups SET platform='anthropic' WHERE id=2`)
	require.NoError(t, err)
	switched, err := s.Get(ctx, 2)
	require.NoError(t, err)
	require.False(t, switched.Enabled)
	require.False(t, switched.Automatic)
	require.Nil(t, switched.NextRunAt)
	_, err = s.Save(ctx, switched)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE groups SET platform='openai' WHERE id=2`)
	require.NoError(t, err)
	restored, err := s.Get(ctx, 2)
	require.NoError(t, err)
	require.False(t, restored.Enabled)
	require.False(t, restored.Automatic)
}

func TestPostgresInterruptedCycleChargesOnlySentRequests(t *testing.T) {
	ctx := context.Background()
	s, db := evaluationDB(t)
	c := saveEnabled(t, s, 1)
	require.Equal(t, 4, c.RequestsPerRun())
	claim, err := s.Claim(ctx, 1, false, RunRequest{})
	require.NoError(t, err)
	calls := 0
	r := &Runner{ctx: ctx, store: s, enabled: func(context.Context) bool { return calls == 0 }, executor: executorFunc(func(context.Context, int64, string, string, string) (string, error) {
		calls++
		return "FINAL_ANSWER=21", nil
	})}
	r.execute(claim)
	after, err := s.Get(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 1, calls)
	require.Equal(t, 1, after.UsedRequests)
	require.ErrorIs(t, s.ConsumeRequest(ctx, claim), ErrBudget)
	claim, err = s.Claim(ctx, 1, false, RunRequest{Kind: "candy"})
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE group_evaluation_configs SET usage_date=CURRENT_DATE-2,used_requests=100 WHERE group_id=1`)
	require.NoError(t, err)
	require.NoError(t, s.ConsumeRequest(ctx, claim))
	require.NoError(t, s.Finish(ctx, claim))
	after, err = s.Get(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 1, after.UsedRequests)
}
