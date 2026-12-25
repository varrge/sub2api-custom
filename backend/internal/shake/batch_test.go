package shake

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func confirmPlan(t *testing.T, s *Store, c *Campaign, p BatchPlan) *Batch {
	t.Helper()
	b, err := s.PreviewBatch(context.Background(), c.ID, p, 9)
	require.NoError(t, err)
	require.NoError(t, s.ConfirmBatch(context.Background(), c.ID, b.ID, 9))
	return b
}

func TestBatchScheduleScopeAndRevoke(t *testing.T) {
	s, db, clock := newTestStore(t)
	ctx := context.Background()
	c := activeCampaign(t, s, baseConfig())
	send := clock.Add(time.Hour)
	_, err := db.Exec(`INSERT INTO payment_orders VALUES(1,1,88,'month_card',10,'COMPLETED',$1),(2,2,88,'month_card',10,'REFUNDED',$1);
	`, *clock)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO month_card_cards(user_id,order_id,status,starts_at,expires_at)
	 VALUES (1,1,'active',$1,$2),(1,1,'active',$1,$2),(2,2,'active',$1,$2),(2,NULL,'active',$1,$2)`, *clock, c.Config.EndsAt)
	require.NoError(t, err)
	p := BatchPlan{Audience: "monthly", CardTier: "low", Quantity: 2, Reason: "Holiday", Validity: "24h", SendAt: &send}
	card := confirmPlan(t, s, c, p)
	require.Equal(t, 1, card.PreviewUsers)
	require.True(t, card.ExpiresAt.Equal(send.Add(24*time.Hour)))
	p.Audience = "enterprise"
	ent := confirmPlan(t, s, c, p)
	require.Equal(t, 1, ent.PreviewUsers)
	require.NoError(t, s.RevokeBatch(ctx, c.ID, ent.ID, 9))
	p.Audience = "selected"
	p.UserIDs = []int64{1, 1}
	_, err = s.PreviewBatch(ctx, c.ID, p, 9)
	require.ErrorIs(t, err, ErrInvalid)
	p.Audience = "all"
	p.UserIDs = nil
	all := confirmPlan(t, s, c, p)
	require.NoError(t, s.RunDueBatches(ctx))
	bs, err := s.Batches(ctx, c.ID)
	require.NoError(t, err)
	for _, b := range bs {
		require.Zero(t, b.Recipients)
	}
	_, err = db.Exec("INSERT INTO users(id,created_at) VALUES (4,$1),(5,$2)", send.Add(-time.Second), send.Add(time.Second))
	require.NoError(t, err)
	*clock = send.Add(time.Minute)
	for range 2 {
		require.NoError(t, s.RunDueBatches(ctx))
	}
	bs, err = s.Batches(ctx, c.ID)
	require.NoError(t, err)
	require.Len(t, bs, 3)
	for _, b := range bs {
		switch b.ID {
		case all.ID:
			require.Equal(t, 4, b.Recipients)
		case ent.ID:
			require.Equal(t, "revoked", b.Status)
			require.Zero(t, b.Recipients)
		case card.ID:
			require.Equal(t, 2, b.Available)
		}
	}
}

func TestTimedCardsUseEarliestAndProtectStaleAttempts(t *testing.T) {
	s, db, clock := newTestStore(t)
	ctx := context.Background()
	cfg := baseConfig()
	cfg.DailyFree = &DailyFreeConfig{Audience: "personal", CardTier: "low", Quantity: 1}
	c := activeCampaign(t, s, cfg)
	_, err := s.GrantManual(ctx, c.ID, 1, "low", 1, "normal", 9)
	require.NoError(t, err)
	p := BatchPlan{Audience: "all", Quantity: 2, CardTier: "low", Validity: "24h", Reason: "Bonus"}
	later := confirmPlan(t, s, c, p)
	until := clock.Add(time.Hour)
	p.Validity = "custom"
	p.ExpiresAt = &until
	early := confirmPlan(t, s, c, p)
	entry, err := s.EntryForUser(ctx, "enterprise", 3)
	require.NoError(t, err)
	require.True(t, entry.Visible)
	require.Len(t, entry.Grants, 2)
	b, err := s.Bootstrap(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 6, b.AvailableCards)
	require.Equal(t, early.ID, b.Grants[0].BatchID)
	for range 2 {
		got, e := s.DrawWithIntent(ctx, 1, "timed-replay", c.ID, "low", "", early.ID)
		require.NoError(t, e)
		require.Equal(t, 5, got.AvailableCards)
		require.Equal(t, 1, got.DailyFree.Remaining)
		require.Equal(t, 1, got.Grants[0].Remaining)
	}
	_, err = s.Draw(ctx, 3, "enterprise-gift", c.ID, "low")
	require.NoError(t, err)
	*clock = until
	_, err = s.DrawWithIntent(ctx, 1, "expired-click", c.ID, "low", "", early.ID)
	require.ErrorIs(t, err, ErrGrantChanged)
	got, err := s.Draw(ctx, 1, "free-now", c.ID, "low")
	require.NoError(t, err)
	require.Zero(t, got.DailyFree.Remaining)
	require.Equal(t, 3, got.AvailableCards)
	require.NoError(t, s.RevokeBatch(ctx, c.ID, later.ID, 9))
	_, err = s.DrawWithIntent(ctx, 1, "stale-click", c.ID, "low", "", later.ID)
	require.ErrorIs(t, err, ErrGrantChanged)
	b, err = s.Bootstrap(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 1, b.AvailableCards)
	require.Empty(t, b.Grants)
	var balance float64
	require.NoError(t, db.QueryRow("SELECT balance FROM users WHERE id=1").Scan(&balance))
	require.Equal(t, 2.0, balance)
	bs, err := s.Batches(ctx, c.ID)
	require.NoError(t, err)
	for _, batch := range bs {
		if batch.ID == early.ID {
			require.Equal(t, 2, batch.Used)
			require.Equal(t, 2.0, batch.PaidUSD)
		}
	}
}

func TestBatchConcurrentSpendAndTotals(t *testing.T) {
	s, _, _ := newTestStore(t)
	ctx := context.Background()
	c := activeCampaign(t, s, baseConfig())
	p := BatchPlan{Audience: "selected", UserIDs: []int64{1}, CardTier: "medium", Quantity: 1, Validity: "campaign", Reason: "Special gift"}
	b := confirmPlan(t, s, c, p)
	_, err := s.GrantManual(ctx, c.ID, 1, "medium", 1, "normal", 9)
	require.NoError(t, err)
	out := make(chan error, 10)
	for i := 0; i < cap(out); i++ {
		go func() {
			_, err := s.DrawWithIntent(ctx, 1, "batch-"+randomHex(8), c.ID, "medium", "", b.ID)
			out <- err
		}()
	}
	success := 0
	for range cap(out) {
		if err := <-out; err == nil {
			success++
		} else {
			require.ErrorIs(t, err, ErrGrantChanged)
		}
	}
	require.Equal(t, 1, success)
	stats, err := s.Stats(ctx, c.ID)
	require.NoError(t, err)
	require.Len(t, stats.Cards, 1)
	require.Equal(t, 1, stats.Cards[0].Available)
	require.Equal(t, 1, stats.Cards[0].Consumed)
	require.Equal(t, 1, stats.Draws)
	require.Equal(t, 1, stats.Users)
}

func TestBatchEarlyEndAndExtraDrawEntry(t *testing.T) {
	s, _, _ := newTestStore(t)
	ctx := context.Background()
	cfg := baseConfig()
	c := activeCampaign(t, s, cfg)
	p := BatchPlan{Audience: "all", Quantity: 1, CardTier: "high", Reason: "Full site", Validity: "campaign"}
	confirmPlan(t, s, c, p)
	cfg.Prizes = []Prize{{Name: "Again", Type: "extra_draw", Weights: Weights{Low: 1, Medium: 1, High: 1}, Rarity: "rare"}}
	_, err := s.SaveConfig(ctx, c.ID, cfg, c.ConfigVersion, 9)
	require.NoError(t, err)
	_, err = s.Draw(ctx, 3, "extra-on-last", c.ID, "high")
	require.NoError(t, err)
	entry, err := s.EntryForUser(ctx, "enterprise", 3)
	require.NoError(t, err)
	require.True(t, entry.Visible)
	require.Empty(t, entry.Grants)
	_, err = s.Draw(ctx, 3, "repeat-extra", c.ID, "high")
	require.NoError(t, err)
	entry, err = s.EntryForUser(ctx, "enterprise", 3)
	require.NoError(t, err)
	require.True(t, entry.Visible)
	_, expired, err := s.End(ctx, c.ID, "Closed early", 9)
	require.NoError(t, err)
	require.EqualValues(t, 3, expired)
	entry, err = s.EntryForUser(ctx, "enterprise", 3)
	require.NoError(t, err)
	require.False(t, entry.Visible)
}

func TestBatchCampaignValidityFollowsExtension(t *testing.T) {
	s, _, clock := newTestStore(t)
	ctx := context.Background()
	c := activeCampaign(t, s, baseConfig())
	p := BatchPlan{Audience: "all", Quantity: 1, CardTier: "low", Reason: "Gift", Validity: "campaign"}
	gift := confirmPlan(t, s, c, p)
	end := c.Config.EndsAt
	p.Validity = "custom"
	p.ExpiresAt = &end
	confirmPlan(t, s, c, p)
	cfg := c.Config
	cfg.EndsAt = end.Add(24 * time.Hour)
	_, err := s.SaveConfig(ctx, c.ID, cfg, c.ConfigVersion, 9)
	require.NoError(t, err)
	*clock = end
	b, err := s.Bootstrap(ctx, 1)
	require.NoError(t, err)
	require.Len(t, b.Grants, 1)
	require.Equal(t, gift.ID, b.Grants[0].BatchID)
	require.True(t, b.Grants[0].ExpiresAt.Equal(cfg.EndsAt))
}

func TestBatchPreviewSafety(t *testing.T) {
	s, db, now := newTestStore(t)
	ctx := context.Background()
	c := activeCampaign(t, s, baseConfig())
	p := BatchPlan{Audience: "personal", Quantity: 1, CardTier: "high", Reason: "Only personal", Validity: "today"}
	b, err := s.PreviewBatch(ctx, c.ID, p, 9)
	require.NoError(t, err)
	require.Equal(t, 2, b.PreviewUsers)
	_, err = db.Exec("INSERT INTO users(id) VALUES(6)")
	require.NoError(t, err)
	require.ErrorIs(t, s.ConfirmBatch(ctx, c.ID, b.ID, 9), ErrConflict)
	*now = now.Add(11 * time.Minute)
	require.ErrorIs(t, s.ConfirmBatch(ctx, c.ID, b.ID, 9), ErrConflict)
	p.Validity = "custom"
	p.ExpiresAt = now
	_, err = s.PreviewBatch(ctx, c.ID, p, 9)
	require.ErrorIs(t, err, ErrInvalid)
	list, err := s.Batches(ctx, c.ID)
	require.NoError(t, err)
	require.Empty(t, list)
}

func TestBatchPreviewAndConfirmation(t *testing.T) {
	s, db, clock := newTestStore(t)
	ctx := context.Background()
	cfg := baseConfig()
	cfg.Prizes = append(cfg.Prizes,
		Prize{Name: "Again", Type: "extra_draw", Rarity: "common", Weights: Weights{Medium: 2}},
		Prize{Name: "Empty", Type: "empty", Rarity: "common", Weights: Weights{Medium: 3}})
	c := activeCampaign(t, s, cfg)
	_, err := db.Exec("INSERT INTO users(id,status) VALUES (4,'disabled')")
	require.NoError(t, err)
	p := BatchPlan{Audience: "all", CardTier: "medium", Quantity: 3, Validity: "today", Reason: "Compensation"}
	b, err := s.PreviewBatch(ctx, c.ID, p, 9)
	require.NoError(t, err)
	require.Equal(t, 3, b.PreviewUsers)
	require.Equal(t, 9, b.Total)
	require.InDelta(t, 2.25, b.EstimateUSD, 1e-8)
	require.Equal(t, "2030-11-06 00:00", b.ExpiresAt.In(China).Format("2006-01-02 15:04"))
	items, err := s.Batches(ctx, c.ID)
	require.NoError(t, err)
	require.Empty(t, items)
	require.Error(t, s.ConfirmBatch(ctx, c.ID, b.ID, 10))
	errs := make(chan error, 6)
	for i := 0; i < cap(errs); i++ {
		go func() { errs <- s.ConfirmBatch(ctx, c.ID, b.ID, 9) }()
	}
	for i := 0; i < cap(errs); i++ {
		require.NoError(t, <-errs)
	}
	items, err = s.Batches(ctx, c.ID)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, "issued", items[0].Status)
	require.Equal(t, 9, items[0].Available)
	require.Equal(t, 3, items[0].Recipients)
	*clock = clock.Add(13 * time.Hour)
	items, err = s.Batches(ctx, c.ID)
	require.NoError(t, err)
	require.Equal(t, "expired", items[0].Status)
	require.Zero(t, items[0].Available)
}
