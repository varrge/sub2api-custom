package shake

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDailyFreeShanghaiDateAndPriority(t *testing.T) {
	s, _, clock := newTestStore(t)
	ctx := context.Background()
	cfg := baseConfig()
	cfg.Rules = nil
	cfg.DailyFree = &DailyFreeConfig{Quantity: 1, CardTier: "medium", Audience: "all"}
	cfg.StartsAt = time.Date(2026, 12, 24, 0, 0, 0, 0, China)
	cfg.EndsAt = cfg.StartsAt.Add(72 * time.Hour)
	*clock = cfg.StartsAt.UTC().Add(-time.Second)
	d, e := s.CreateCampaign(ctx, cfg, 9)
	require.NoError(t, e)
	c, e := s.Activate(ctx, d.ID, 9)
	require.NoError(t, e)
	require.Equal(t, "scheduled", c.Status)
	b, e := s.Bootstrap(ctx, 1)
	require.NoError(t, e)
	require.Zero(t, b.AvailableCards)
	*clock = clock.Add(time.Second)
	_, e = s.GrantManual(ctx, c.ID, 1, "medium", 1, "ordinary card", 9)
	require.NoError(t, e)
	b, e = s.Bootstrap(ctx, 1)
	require.NoError(t, e)
	require.Equal(t, 2, b.AvailableCardsByTier["medium"])
	require.Equal(t, 1, b.DailyFree.Remaining)
	for i := 0; i < 2; i++ {
		r, e := s.Draw(ctx, 1, "same-request", c.ID, "medium")
		require.NoError(t, e)
		require.Equal(t, 1, r.AvailableCards)
		require.Zero(t, r.DailyFree.Remaining)
	}
	*clock = cfg.StartsAt.Add(48 * time.Hour).UTC()
	b, e = s.Bootstrap(ctx, 1)
	require.NoError(t, e)
	require.Equal(t, 2, b.AvailableCards)
	require.Equal(t, 1, b.DailyFree.Remaining)
	b, e = s.Bootstrap(ctx, 2)
	require.NoError(t, e)
	require.Equal(t, 1, b.AvailableCards)
	*clock = cfg.EndsAt
	_, e = s.Draw(ctx, 1, "after-campaign", c.ID, "medium")
	require.ErrorIs(t, e, ErrClosed)
}

func TestDailyFreeAudienceDoesNotOpenOtherCampaigns(t *testing.T) {
	s, _, clock := newTestStore(t)
	ctx := context.Background()
	cfg := baseConfig()
	cfg.Rules = nil
	c := activeCampaign(t, s, cfg)
	_, e := s.Bootstrap(ctx, 3)
	require.ErrorIs(t, e, ErrIneligible)
	_, e = s.Draw(ctx, 3, "ent-old-draw", c.ID, "low")
	require.ErrorIs(t, e, ErrIneligible)
	cfg.DailyFree = &DailyFreeConfig{Quantity: 1, CardTier: "low", Audience: "enterprise"}
	c, e = s.SaveConfig(ctx, c.ID, cfg, c.ConfigVersion, 9)
	require.NoError(t, e)
	b, e := s.Bootstrap(ctx, 1)
	require.NoError(t, e)
	require.Nil(t, b.DailyFree)
	_, e = s.Draw(ctx, 1, "regular-free-draw", c.ID, "low")
	require.ErrorIs(t, e, ErrNoCard)
	b, e = s.Bootstrap(ctx, 3)
	require.NoError(t, e)
	require.Equal(t, 1, b.AvailableCards)
	r, e := s.Draw(ctx, 3, "enterprise-free-draw", c.ID, "low")
	require.NoError(t, e)
	require.True(t, r.BalanceCredited)
	require.Zero(t, r.AvailableCards)
	_, e = s.Draw(ctx, 3, "enterprise-another", c.ID, "low")
	require.ErrorIs(t, e, ErrNoCard)
	*clock = clock.Add(time.Hour * 24)
	cfg.DailyFree.Audience = "personal"
	_, e = s.SaveConfig(ctx, c.ID, cfg, c.ConfigVersion, 9)
	require.NoError(t, e)
	_, e = s.Draw(ctx, 3, "enterprise-daytwo", c.ID, "low")
	require.ErrorIs(t, e, ErrIneligible)
}

func TestAutoEntryTracksAudienceAndBoundaries(t *testing.T) {
	s, _, clock := newTestStore(t)
	ctx := context.Background()
	cfg := baseConfig()
	cfg.AutoEntry = true
	cfg.DailyFree = &DailyFreeConfig{Quantity: 1, CardTier: "low", Audience: "all"}
	*clock = cfg.StartsAt.Add(-time.Minute)
	draft, e := s.CreateCampaign(ctx, cfg, 9)
	require.NoError(t, e)
	entry, e := s.Entry(ctx, "enterprise")
	require.NoError(t, e)
	require.Nil(t, entry.StartsAt)
	c, e := s.Activate(ctx, draft.ID, 9)
	require.NoError(t, e)
	entry, e = s.Entry(ctx, "enterprise")
	require.NoError(t, e)
	require.True(t, entry.StartsAt.Equal(cfg.StartsAt))
	require.False(t, entry.Visible)
	*clock = cfg.StartsAt
	entry, e = s.Entry(ctx, "enterprise")
	require.NoError(t, e)
	require.True(t, entry.Visible)
	cfg.DailyFree.Audience = "personal"
	_, e = s.SaveConfig(ctx, c.ID, cfg, c.ConfigVersion, 9)
	require.NoError(t, e)
	entry, e = s.Entry(ctx, "enterprise")
	require.NoError(t, e)
	require.False(t, entry.Visible)
	entry, e = s.Entry(ctx, "personal")
	require.NoError(t, e)
	require.True(t, entry.Visible)
	*clock = cfg.EndsAt
	entry, e = s.Entry(ctx, "personal")
	require.NoError(t, e)
	require.False(t, entry.Visible)
}

func TestConcurrentFreeRequestsCannotSpendPaidCardsOrTomorrowsChance(t *testing.T) {
	s, _, clock := newTestStore(t)
	ctx := context.Background()
	cfg := baseConfig()
	cfg.Rules = nil
	cfg.DailyFree = &DailyFreeConfig{Quantity: 1, CardTier: "low", Audience: "all"}
	c := activeCampaign(t, s, cfg)
	_, err := s.GrantManual(ctx, c.ID, 1, "low", 1, "keep me", 9)
	require.NoError(t, err)
	day := clock.In(China).Format(time.DateOnly)
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		go func(i int) {
			_, e := s.DrawWithFreeDay(ctx, 1, fmt.Sprintf("concurrent-%d", i), c.ID, "low", day)
			results <- e
		}(i)
	}
	successes := 0
	for i := 0; i < 12; i++ {
		if err := <-results; err == nil {
			successes++
		} else {
			require.ErrorIs(t, err, ErrFreeChanged)
		}
	}
	require.Equal(t, 1, successes)
	*clock = clock.Add(24 * time.Hour)
	_, err = s.DrawWithFreeDay(ctx, 1, "stale-day", c.ID, "low", day)
	require.ErrorIs(t, err, ErrFreeChanged)
	b, err := s.Bootstrap(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 2, b.AvailableCards)
}
