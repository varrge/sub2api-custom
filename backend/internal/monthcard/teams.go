package monthcard

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Admin deletion preserves a paid seat; refunds still release it immediately.
const countedTeamCard = `(c.status<>'revoked' OR c.retain_team_seat) AND o.status<>'REFUNDED'`

// Prices, quotas and recruitment duration are frozen. Only admission to a new
// order follows the live sale controls. Paid callbacks keep the original rules.
const teamColumns = `t.id,t.code,t.product_id,t.product_snapshot` + teamDetails
const offeredTeamColumns = `t.id,t.code,t.product_id,t.product_snapshot ||
 (SELECT jsonb_build_object('for_sale',p.for_sale,'sale_starts_at',p.sale_starts_at,
 'sale_ends_at',p.sale_ends_at,'block_join_after_sale',p.block_join_after_sale,'disable_coupons',p.disable_coupons)
 FROM month_card_products p WHERE p.id=t.product_id)` + teamDetails
const teamDetails = `,
	(SELECT COUNT(*) FROM month_card_cards c JOIN payment_orders o ON o.id=c.order_id WHERE c.team_id=t.id AND ` + countedTeamCard + `),
	t.current_quota_usd,t.starts_at,t.closes_at,t.status,
	EXISTS(SELECT 1 FROM month_card_cards c WHERE c.team_id=t.id AND c.user_id=$1)`

func scanTeam(row rowScanner, now time.Time) (*Team, error) {
	t, err := scanTeamSnapshot(row, now)
	if err != nil {
		return nil, err
	}
	if t.Product.BlockJoinAfterSale {
		if end := t.Product.SaleEndsAt; end != nil && end.Before(t.ClosesAt) {
			t.ClosesAt = *end
		}
		if t.Status == "recruiting" && !t.Product.onSale(now) {
			t.Status = "closed"
		}
	}
	return t, nil
}

func scanTeamSnapshot(row rowScanner, now time.Time) (*Team, error) {
	var t Team
	var snapshot []byte
	if err := row.Scan(&t.ID, &t.Code, &t.ProductID, &snapshot, &t.MemberCount, &t.CurrentQuotaUSD, &t.StartsAt, &t.ClosesAt, &t.Status, &t.Joined); err != nil {
		return nil, notFound(err)
	}
	if err := json.Unmarshal(snapshot, &t.Product); err != nil {
		return nil, fmt.Errorf("decode team product: %w", err)
	}
	if t.Status == "recruiting" && !now.Before(t.ClosesAt) {
		t.Status = "closed"
	}
	for _, tier := range t.Product.Tiers {
		if tier.Members > t.MemberCount && tier.QuotaUSD > t.CurrentQuotaUSD {
			t.NextMembers = tier.Members
			t.NextQuotaUSD = tier.QuotaUSD
			break
		}
	}
	return &t, nil
}

func (s *Store) ListTeams(ctx context.Context, userID, groupID int64, admin bool) ([]Team, error) {
	now := s.now()
	query := `SELECT ` + offeredTeamColumns + ` FROM month_card_teams t WHERE ($2::bigint=0 OR t.group_id=$2)`
	if !admin {
		query += ` AND t.id IN (
   SELECT DISTINCT ON (t2.product_id) t2.id FROM month_card_teams t2
   JOIN month_card_products p ON p.id=t2.product_id JOIN groups g ON g.id=p.group_id
   WHERE t2.status='recruiting' AND t2.closes_at>$3 AND p.for_sale
    AND (p.sale_starts_at IS NULL OR p.sale_starts_at<=$3) AND (p.sale_ends_at IS NULL OR $3<p.sale_ends_at)
    AND g.status='active' AND g.deleted_at IS NULL AND g.subscription_type='subscription'
   ORDER BY t2.product_id,t2.starts_at,t2.id)`
	}
	if admin {
		query += ` ORDER BY t.starts_at DESC,t.id DESC LIMIT 200`
	} else {
		query += ` ORDER BY t.starts_at,t.id`
	}
	args := []any{userID, groupID}
	if !admin {
		args = append(args, now)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := make([]Team, 0)
	for rows.Next() {
		t, err := scanTeam(rows, now)
		if err != nil {
			return nil, err
		}
		result = append(result, *t)
	}
	return result, rows.Err()
}

func (s *Store) GetTeam(ctx context.Context, code string, userID int64) (*Team, error) {
	return scanTeam(s.db.QueryRowContext(ctx, `SELECT `+offeredTeamColumns+` FROM month_card_teams t WHERE t.code=$2`, userID, strings.TrimSpace(code)), s.now())
}

// CancelRecruitment is admin-only at the HTTP boundary. The team row lock is
// shared with fulfillment: either the join commits first or cancellation does.
// Existing cards, tier quota and payments are not modified by cancellation.
func (s *Store) CancelRecruitment(ctx context.Context, code string) (*Team, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var id int64
	if err = tx.QueryRowContext(ctx, `SELECT id FROM month_card_teams WHERE code=$1 FOR UPDATE`, strings.TrimSpace(code)).Scan(&id); err != nil {
		return nil, notFound(err)
	}
	now := s.now()
	team, err := scanTeam(tx.QueryRowContext(ctx, `SELECT `+offeredTeamColumns+` FROM month_card_teams t WHERE t.id=$2`, 0, id), now)
	if err != nil {
		return nil, err
	}
	if team.Status != "cancelled" {
		if team.Status != "recruiting" || team.MemberCount >= team.Product.MaxMembers {
			return nil, fmt.Errorf("%w: 仅招募中的拼团可以取消招募", ErrInvalid)
		}
		if _, err = tx.ExecContext(ctx, `UPDATE month_card_teams SET status='cancelled',cancelled_at=$2,updated_at=$2 WHERE id=$1`, id, now); err != nil {
			return nil, err
		}
		team.Status = "cancelled"
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return team, nil
}

func (s *Store) PreparePurchase(ctx context.Context, userID, productID int64, mode, teamCode string) (*Purchase, error) {
	if userID <= 0 {
		return nil, fmt.Errorf("%w: user is required", ErrInvalid)
	}
	var p *Product
	purchase := &Purchase{Mode: mode}
	switch mode {
	case "join":
		team, err := s.GetTeam(ctx, teamCode, userID)
		if err != nil {
			return nil, err
		}
		if team.Status != "recruiting" || team.MemberCount >= team.Product.MaxMembers {
			return nil, ErrCannotJoin
		}
		if productID != team.ProductID {
			return nil, fmt.Errorf("%w: product does not belong to team", ErrInvalid)
		}
		p = &team.Product
		purchase.TeamID = &team.ID
		purchase.TeamCode = team.Code
	case "solo", "create":
		if strings.TrimSpace(teamCode) != "" {
			return nil, fmt.Errorf("%w: team code requires join mode", ErrInvalid)
		}
		var err error
		p, err = s.GetProduct(ctx, productID)
		if err != nil {
			return nil, err
		}
		if !p.onSale(s.now()) {
			return nil, fmt.Errorf("%w: product is not for sale", ErrInvalid)
		}
	default:
		return nil, fmt.Errorf("%w: purchase mode must be solo, create or join", ErrInvalid)
	}
	if err := checkPurchaseEligibility(ctx, s.db, userID, p.GroupID); err != nil {
		return nil, err
	}
	purchase.Product = *p
	return purchase, nil
}
