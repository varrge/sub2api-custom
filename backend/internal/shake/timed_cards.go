package shake

import (
	"context"
	"time"
)

// Never expose the admin's reason or recipient list on user endpoints.
type TimedGrant struct {
	BatchID   string    `json:"batchId"`
	CardTier  string    `json:"cardTier"`
	Remaining int       `json:"remaining"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// The draw ledger is the usage counter, including subsequently voided draws.
// Read-time bounds enforce expiry even while the worker is stopped.
func timedGrants(ctx context.Context, q rowsQueryer, campaignID string, userID int64, now time.Time) ([]TimedGrant, error) {
	rows, err := q.QueryContext(ctx, `SELECT b.id,b.card_tier,b.quantity-d.used,LEAST(b.expires_at,c.ends_at) AS deadline
 FROM shake_batch_recipients r JOIN shake_grant_batches b ON b.id=r.batch_id
 JOIN shake_campaigns c ON c.id=b.campaign_id
 CROSS JOIN LATERAL (SELECT count(*) used FROM shake_draws WHERE grant_batch_id=r.batch_id AND user_id=r.user_id) d
 WHERE r.user_id=$1 AND ($2='' OR c.id=$2) AND c.status='active' AND c.starts_at<=$3 AND c.ends_at>$3
 AND b.issued_at IS NOT NULL AND b.send_at<=$3 AND b.expires_at>$3 AND b.revoked_at IS NULL AND d.used<b.quantity
 ORDER BY deadline,b.id`, userID, campaignID, now)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []TimedGrant
	for rows.Next() {
		var g TimedGrant
		if err = rows.Scan(&g.BatchID, &g.CardTier, &g.Remaining, &g.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// Ties preserve the existing daily-free priority. Ordinary cards are always last.
func nextGrant(grants []TimedGrant, tier string, free *DailyFreeStatus, end time.Time) *TimedGrant {
	for i := range grants {
		if grants[i].CardTier != tier {
			continue
		}
		if free != nil && free.CardTier == tier && free.Remaining > 0 && (!grants[i].ExpiresAt.Before(free.ResetsAt) || !grants[i].ExpiresAt.Before(end)) {
			return nil
		}
		return &grants[i]
	}
	return nil
}
