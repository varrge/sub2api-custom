package shake

import (
	"context"
	"database/sql"
	"time"
)

type DailyFreeConfig struct {
	Quantity int    `json:"quantity"`
	CardTier string `json:"card_tier"`
	Audience string `json:"audience"`
}

type DailyFreeStatus struct {
	Quantity  int       `json:"quantity"`
	Remaining int       `json:"remaining"`
	CardTier  string    `json:"cardTier"`
	Day       string    `json:"day"`
	ResetsAt  time.Time `json:"resetsAt"`
}

func (rule *DailyFreeConfig) allows(account string) bool {
	return rule != nil && (rule.Audience == "all" || rule.Audience == account)
}

// Existing purchase, usage and leaderboard rewards stay personal-only.
// Enterprise access is limited to free draws, assigned batches and extra spins.
func participant(ctx context.Context, q rowQueryer, c *Campaign, userID int64, lock bool) (string, error) {
	query := `SELECT account_type FROM users WHERE id=$1 AND status='active' AND deleted_at IS NULL`
	if lock {
		query += " FOR NO KEY UPDATE"
	}
	var account string
	err := q.QueryRowContext(ctx, query, userID).Scan(&account)
	if err == sql.ErrNoRows {
		return "", ErrIneligible
	}
	if err != nil {
		return "", err
	}
	if account == "enterprise" && !c.Config.DailyFree.allows(account) {
		var received bool
		err = q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM shake_batch_recipients r
 JOIN shake_grant_batches b ON b.id=r.batch_id WHERE r.user_id=$1 AND b.campaign_id=$2)`, userID, c.ID).Scan(&received)
		if err != nil {
			return "", err
		}
		if !received {
			return "", ErrIneligible
		}
	} else if account != "personal" && account != "enterprise" {
		return "", ErrIneligible
	}
	return account, nil
}

// The draw transaction holds the same per-user lock as the request replay
// check. A voided draw still counts, just like a consumed ordinary card.
func dailyRemaining(ctx context.Context, q rowQueryer, c *Campaign, userID int64, account string, now time.Time) (*DailyFreeStatus, error) {
	rule := c.Config.DailyFree
	if !rule.allows(account) || EffectiveStatus(c.StoredStatus, c.Config.StartsAt, c.Config.EndsAt, now) != "active" {
		return nil, nil
	}
	today := now.In(China)
	day := today.Format(time.DateOnly)
	var used int
	err := q.QueryRowContext(ctx, `SELECT count(*) FROM shake_draws WHERE campaign_id=$1 AND user_id=$2 AND free_day=$3`, c.ID, userID, day).Scan(&used)
	if err != nil {
		return nil, err
	}
	return &DailyFreeStatus{Day: day, Quantity: rule.Quantity, CardTier: rule.CardTier, Remaining: max(0, rule.Quantity-used), ResetsAt: time.Date(today.Year(), today.Month(), today.Day()+1, 0, 0, 0, 0, China)}, nil
}

func (s *Store) wallet(ctx context.Context, q rowsQueryer, c *Campaign, userID int64) (int, map[string]int, *DailyFreeStatus, []TimedGrant, error) {
	account, err := participant(ctx, q, c, userID, false)
	if err != nil {
		return 0, nil, nil, nil, err
	}
	total, tiers, err := countCards(ctx, q, c.ID, userID, account)
	if err != nil {
		return 0, nil, nil, nil, err
	}
	now := s.now()
	free, err := dailyRemaining(ctx, q, c, userID, account, now)
	if err != nil {
		return 0, nil, nil, nil, err
	}
	grants, err := timedGrants(ctx, q, c.ID, userID, now)
	if err != nil {
		return 0, nil, nil, nil, err
	}
	for _, g := range grants {
		tiers[g.CardTier] += g.Remaining
		total += g.Remaining
	}
	if free != nil {
		tiers[free.CardTier] += free.Remaining
		total += free.Remaining
	}
	return total, tiers, free, grants, nil
}
