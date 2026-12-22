package shake

import (
	"context"
	"database/sql"
	"time"
)

// Entry only returns the next relevant window. It never syncs usage, issues
// cards or exposes an unpublished prize pool while loading the sidebar.
type EntryWindow struct {
	ServerTime time.Time  `json:"serverTime"`
	StartsAt   *time.Time `json:"startsAt,omitempty"`
	EndsAt     *time.Time `json:"endsAt,omitempty"`
	Visible    bool       `json:"visible"`
}

func (s *Store) Entry(ctx context.Context, account string) (EntryWindow, error) {
	w := EntryWindow{ServerTime: s.now()}
	err := s.db.QueryRowContext(ctx, `SELECT starts_at,ends_at FROM shake_campaigns
 WHERE status='active' AND ends_at>$1 AND config->>'auto_entry'='true'
 AND (config#>>'{daily_free,audience}' IN ($2,'all') OR ($2='personal' AND config->>'daily_free' IS NULL))
 ORDER BY starts_at LIMIT 1`, w.ServerTime, account).Scan(&w.StartsAt, &w.EndsAt)
	if err == sql.ErrNoRows {
		return w, nil
	}
	if err == nil {
		w.Visible = !w.ServerTime.Before(*w.StartsAt)
	}
	return w, err
}
