package shake

import (
	"context"
	"database/sql"
	"time"
)

// Entry only returns the next relevant window. It never syncs usage, issues
// cards or exposes an unpublished prize pool while loading the sidebar.
type EntryWindow struct {
	Grants     []TimedGrant `json:"grants,omitempty"`
	ServerTime time.Time    `json:"serverTime"`
	StartsAt   *time.Time   `json:"startsAt,omitempty"`
	EndsAt     *time.Time   `json:"endsAt,omitempty"`
	Visible    bool         `json:"visible"`
}

func (s *Store) EntryForUser(ctx context.Context, account string, userID int64) (EntryWindow, error) {
	w, err := s.entry(ctx, account, userID)
	if err != nil {
		return w, err
	}
	w.Grants, err = timedGrants(ctx, s.db, "", userID, w.ServerTime)
	if err != nil {
		return w, err
	}
	if len(w.Grants) > 0 {
		last := w.Grants[len(w.Grants)-1].ExpiresAt
		if !w.Visible || w.EndsAt == nil || last.After(*w.EndsAt) {
			w.StartsAt = nil
			w.EndsAt = &last
			w.Visible = true
		}
	}
	return w, nil
}

func (s *Store) Entry(ctx context.Context, account string) (EntryWindow, error) {
	return s.entry(ctx, account, 0)
}

func (s *Store) entry(ctx context.Context, account string, userID int64) (EntryWindow, error) {
	w := EntryWindow{ServerTime: s.now()}
	err := s.db.QueryRowContext(ctx, `SELECT starts_at,ends_at FROM shake_campaigns c
 WHERE c.status='active' AND c.ends_at>$1 AND (
   (config->>'auto_entry'='true' AND
    (config#>>'{daily_free,audience}' IN ($2,'all') OR ($2='personal' AND config->>'daily_free' IS NULL)))
   OR ($3::bigint>0 AND EXISTS (
      SELECT 1 FROM shake_cards a WHERE a.user_id=$3 AND a.campaign_id=c.id
        AND a.status='available' AND a.source='extra_draw') AND EXISTS (
      SELECT 1 FROM shake_batch_recipients r JOIN shake_grant_batches b ON b.id=r.batch_id
      WHERE r.user_id=$3 AND b.campaign_id=c.id)))
 ORDER BY starts_at LIMIT 1`, w.ServerTime, account, userID).Scan(&w.StartsAt, &w.EndsAt)
	if err == sql.ErrNoRows {
		return w, nil
	}
	if err == nil {
		w.Visible = !w.ServerTime.Before(*w.StartsAt)
	}
	return w, err
}
