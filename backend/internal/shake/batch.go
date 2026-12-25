package shake

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"
)

type BatchPlan struct {
	Audience  string     `json:"audience"`
	UserIDs   []int64    `json:"user_ids,omitempty"`
	CardTier  string     `json:"card_tier"`
	Quantity  int        `json:"quantity"`
	Reason    string     `json:"reason"`
	SendAt    *time.Time `json:"send_at,omitempty"`
	Validity  string     `json:"validity"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type Batch struct {
	ID           string     `json:"id"`
	Plan         BatchPlan  `json:"plan"`
	CreatedBy    int64      `json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
	SendAt       time.Time  `json:"send_at"`
	ExpiresAt    time.Time  `json:"expires_at"`
	ConfirmedAt  *time.Time `json:"confirmed_at,omitempty"`
	IssuedAt     *time.Time `json:"issued_at,omitempty"`
	RevokedAt    *time.Time `json:"revoked_at,omitempty"`
	Status       string     `json:"status"`
	PreviewUsers int        `json:"preview_users"`
	EstimateUSD  float64    `json:"estimate_usd"`
	Recipients   int        `json:"recipients"`
	Total        int        `json:"total"`
	Used         int        `json:"used"`
	Available    int        `json:"available"`
	PaidUSD      float64    `json:"paid_usd"`
}

func (p BatchPlan) window(c *Campaign, now time.Time) (time.Time, time.Time, error) {
	start := now
	if p.SendAt != nil {
		start = *p.SendAt
	}
	end := c.Config.EndsAt
	switch p.Validity {
	case "custom":
		if p.ExpiresAt == nil || p.ExpiresAt.After(end) {
			return start, end, fmt.Errorf("%w: 截止时间须在活动结束前或与其相同", ErrInvalid)
		}
		end = *p.ExpiresAt
	case "today":
		d := start.In(China)
		end = time.Date(d.Year(), d.Month(), d.Day()+1, 0, 0, 0, 0, China)
	case "24h":
		end = start.Add(24 * time.Hour)
	case "campaign":
	default:
		return start, end, ErrInvalid
	}
	if end.After(c.Config.EndsAt) {
		end = c.Config.EndsAt
	}
	if c.StoredStatus != "active" || start.Before(c.Config.StartsAt) || start.Before(now) || !end.After(start) {
		return start, end, fmt.Errorf("%w: 发放时间须在已启用的活动期间，且早于截止时间", ErrInvalid)
	}
	return start, end, nil
}

// One eligible user per row, regardless of how many active paid cards they own.
const recipientQuery = `SELECT u.id FROM users u
 WHERE u.status='active' AND u.deleted_at IS NULL AND u.created_at <= $1
 AND u.account_type IN ('personal','enterprise') AND (
 $2='all' OR u.account_type=$2 OR ($2='selected' AND u.id=ANY($3::bigint[])) OR
 ($2='monthly' AND u.account_type='personal' AND EXISTS (
 SELECT 1 FROM month_card_cards m JOIN payment_orders o ON o.id=m.order_id AND o.user_id=m.user_id
 WHERE m.user_id=u.id AND m.status='active' AND m.deleted_at IS NULL AND o.status='COMPLETED'
 AND m.starts_at <= $1 AND m.expires_at + m.paused_us * interval '1 microsecond' > $1)))`

func (s *Store) PreviewBatch(ctx context.Context, campaignID string, p BatchPlan, actor int64) (*Batch, error) {
	p.Reason = strings.TrimSpace(p.Reason)
	if actor <= 0 || !validTier(p.CardTier) || p.Quantity < 1 || p.Quantity > 100 || utf8.RuneCountInString(p.Reason) < 2 || utf8.RuneCountInString(p.Reason) > 500 {
		return nil, ErrInvalid
	}
	switch p.Audience {
	case "all", "personal", "enterprise", "monthly":
		if len(p.UserIDs) != 0 {
			return nil, ErrInvalid
		}
	case "selected":
		if len(p.UserIDs) == 0 || len(p.UserIDs) > 1000 {
			return nil, ErrInvalid
		}
	default:
		return nil, ErrInvalid
	}
	c, err := s.Campaign(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	start, end, err := p.window(c, now)
	if err != nil {
		return nil, err
	}
	// Extra draws repeat the same pool, so condition on a non-repeat result.
	var weight, payout float64
	for _, prize := range c.Config.Prizes {
		if prize.Type == "extra_draw" {
			continue
		}
		w := prize.Weights.For(p.CardTier)
		weight += w
		if prize.Type == "balance" && prize.Amount != nil {
			payout += w * *prize.Amount
		}
	}
	if !finitePositive(weight) || math.IsInf(payout, 0) {
		return nil, fmt.Errorf("%w: 奖池需包含可结束的有效奖品", ErrInvalid)
	}
	b := &Batch{ID: randomHex(16), Plan: p, CreatedBy: actor, CreatedAt: now, SendAt: start, ExpiresAt: end, Status: "preview"}
	err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM (`+recipientQuery+`) eligible`, start, p.Audience, pq.Array(p.UserIDs)).Scan(&b.PreviewUsers)
	if err != nil {
		return nil, err
	}
	if p.Audience == "selected" && len(p.UserIDs) != b.PreviewUsers {
		return nil, fmt.Errorf("%w: 用户 ID 重复、不存在或已停用", ErrInvalid)
	}
	if b.PreviewUsers == 0 {
		return nil, fmt.Errorf("%w: 当前没有符合条件的用户", ErrInvalid)
	}
	b.Total = b.PreviewUsers * p.Quantity
	b.EstimateUSD = round8(float64(b.Total) * payout / weight)
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO shake_grant_batches(id,campaign_id,config_version,plan,card_tier,quantity,send_at,expires_at,preview_users,estimate_usd,created_by,created_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, b.ID, c.ID, c.ConfigVersion, raw, p.CardTier, p.Quantity, start, end, b.PreviewUsers, b.EstimateUSD, actor, now)
	return b, err
}

func (s *Store) ConfirmBatch(ctx context.Context, campaignID, id string, actor int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		c, err := s.getCampaign(ctx, tx, campaignID, "FOR SHARE")
		if err != nil {
			return err
		}
		var version, preview int
		var raw []byte
		var created, expiry time.Time
		var confirmed *time.Time
		err = tx.QueryRowContext(ctx, `SELECT config_version,plan,created_at,confirmed_at,preview_users,expires_at FROM shake_grant_batches
 WHERE id=$1 AND campaign_id=$2 AND created_by=$3 FOR UPDATE`, id, campaignID, actor).Scan(&version, &raw, &created, &confirmed, &preview, &expiry)
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		if err != nil || confirmed != nil {
			return err
		}
		now := s.now()
		var p BatchPlan
		if err = json.Unmarshal(raw, &p); err != nil {
			return err
		}
		start, end, err := p.window(c, now)
		if err != nil || version != c.ConfigVersion || !now.Before(created.Add(10*time.Minute)) || (p.Validity == "today" && !end.Equal(expiry)) {
			return fmt.Errorf("%w: 预览过期或活动已变更，请重新预览", ErrConflict)
		}
		if _, err = tx.ExecContext(ctx, `UPDATE shake_grant_batches SET confirmed_at=$2,send_at=$3,expires_at=$4 WHERE id=$1`, id, now, start, end); err != nil {
			return err
		}
		if err = audit(ctx, tx, actor, "batch.confirm", campaignID, 0, map[string]any{"batch": id, "audience": p.Audience, "quantity": p.Quantity, "reason": p.Reason, "preview_users": preview, "send_at": start, "expires_at": end}); err != nil {
			return err
		}
		if !start.After(now) {
			return issueBatch(ctx, tx, campaignID, id, p, start, now, preview)
		}
		return nil
	})
}

// Called with the batch row locked. The primary key and the transaction keep
// retries, worker restarts and double clicks from issuing duplicate cards.
func issueBatch(ctx context.Context, tx *sql.Tx, campaignID, id string, p BatchPlan, start, now time.Time, expected int) error {
	res, err := tx.ExecContext(ctx, `INSERT INTO shake_batch_recipients(batch_id,user_id)
 SELECT $4,id FROM (`+recipientQuery+`) eligible`, start, p.Audience, pq.Array(p.UserIDs), id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if expected >= 0 && n != int64(expected) {
		return fmt.Errorf("%w: 发放人数有变化，请重新预览", ErrConflict)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE shake_grant_batches SET issued_at=$2,recipients=$3 WHERE id=$1`, id, now, n); err != nil {
		return err
	}
	return audit(ctx, tx, 0, "batch.issue", campaignID, 0, map[string]any{"batch": id, "recipients": n, "total": n * int64(p.Quantity)})
}

// RunDueBatches is safe on multiple replicas. Each delivery owns one transaction;
// use the scheduled instant, not the worker's wake-up time, for the registration cutoff.
func (s *Store) RunDueBatches(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM shake_grant_batches WHERE confirmed_at IS NULL AND created_at<$1`, s.now().Add(-10*time.Minute)); err != nil {
		return err
	}
	for range 50 {
		found := false
		err := s.withTx(ctx, func(tx *sql.Tx) error {
			var id, campaign string
			var raw []byte
			var start time.Time
			now := s.now()
			err := tx.QueryRowContext(ctx, `SELECT b.id,b.campaign_id,b.plan,b.send_at
 FROM shake_grant_batches b JOIN shake_campaigns c ON c.id=b.campaign_id
 WHERE b.confirmed_at IS NOT NULL AND b.issued_at IS NULL AND b.revoked_at IS NULL
 AND b.send_at<=$1 AND b.expires_at>$1 AND c.status='active' AND c.starts_at<=$1 AND c.ends_at>$1
 ORDER BY b.send_at,b.id LIMIT 1 FOR SHARE OF c SKIP LOCKED FOR UPDATE OF b SKIP LOCKED`, now).Scan(&id, &campaign, &raw, &start)
			if err == sql.ErrNoRows {
				return nil
			}
			if err != nil {
				return err
			}
			found = true
			var p BatchPlan
			if err = json.Unmarshal(raw, &p); err != nil {
				return err
			}
			return issueBatch(ctx, tx, campaign, id, p, start, now, -1)
		})
		if err != nil || !found {
			return err
		}
	}
	return nil
}

// Draws hold the campaign's shared lock. A withdrawal therefore never races
// the commit of a draw, and already delivered prizes remain untouched.
func (s *Store) RevokeBatch(ctx context.Context, campaignID, id string, actor int64) error {
	if actor <= 0 {
		return ErrInvalid
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		c, err := s.getCampaign(ctx, tx, campaignID, "FOR UPDATE")
		if err != nil {
			return err
		}
		var revoked *time.Time
		var expires time.Time
		err = tx.QueryRowContext(ctx, `SELECT revoked_at,expires_at FROM shake_grant_batches WHERE campaign_id=$1 AND id=$2 AND confirmed_at IS NOT NULL FOR UPDATE`, campaignID, id).Scan(&revoked, &expires)
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		if err != nil || revoked != nil {
			return err
		}
		now := s.now()
		if c.Status == "ended" || !now.Before(expires) {
			return ErrClosed
		}
		if _, err = tx.ExecContext(ctx, `UPDATE shake_grant_batches SET revoked_at=$2,revoked_by=$3 WHERE id=$1`, id, now, actor); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "batch.revoke", campaignID, 0, map[string]any{"batch": id})
	})
}

func (s *Store) Batches(ctx context.Context, campaignID string) ([]Batch, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT b.id,b.plan,b.created_by,b.created_at,b.send_at,LEAST(b.expires_at,c.ends_at, c.ended_at),b.confirmed_at,b.issued_at,b.revoked_at,b.preview_users,b.estimate_usd,b.recipients,d.used,d.paid,c.status
 FROM shake_grant_batches b JOIN shake_campaigns c ON c.id=b.campaign_id
 CROSS JOIN LATERAL (SELECT count(*) used,COALESCE(sum(prize_amount) FILTER(WHERE status='delivered' AND prize_type='balance'),0) paid FROM shake_draws WHERE grant_batch_id=b.id) d
 WHERE b.campaign_id=$1 AND b.confirmed_at IS NOT NULL ORDER BY b.confirmed_at DESC,b.id DESC`, campaignID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	now := s.now()
	out := []Batch{}
	for rows.Next() {
		var b Batch
		var raw []byte
		var state string
		if err = rows.Scan(&b.ID, &raw, &b.CreatedBy, &b.CreatedAt, &b.SendAt, &b.ExpiresAt, &b.ConfirmedAt, &b.IssuedAt, &b.RevokedAt, &b.PreviewUsers, &b.EstimateUSD, &b.Recipients, &b.Used, &b.PaidUSD, &state); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &b.Plan); err != nil {
			return nil, err
		}
		b.Total = b.Recipients * b.Plan.Quantity
		switch {
		case b.RevokedAt != nil:
			b.Status = "revoked"
		case state != "active" || !now.Before(b.ExpiresAt):
			b.Status = "expired"
		case b.IssuedAt == nil:
			b.Status = "scheduled"
		default:
			b.Status = "issued"
			b.Available = b.Total - b.Used
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
