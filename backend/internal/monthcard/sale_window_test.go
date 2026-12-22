package monthcard

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestScheduledProductSalesAndTeamCode(t *testing.T) {
	s, db := adminEntitlementPostgres(t)
	ctx := context.Background()
	start := time.Date(2026, 12, 24, 0, 0, 0, 0, time.FixedZone("CST", 8*3600))
	end := start.Add(72 * time.Hour)
	now := start.Add(-time.Second)
	s.now = func() time.Time { return now }
	p := coreSave(t, s, Product{GroupID: 1, Name: "圣诞雪橇卡", PriceCNY: 88, BaseQuotaUSD: 465.64, MaxMembers: 3, RecruitmentHours: 168, Tiers: []Tier{{Members: 3, QuotaUSD: 475.64}}, ForSale: true, SaleStartsAt: &start, SaleEndsAt: &end, BlockJoinAfterSale: true})
	for _, admin := range []bool{false, true} {
		items, e := s.ListProducts(ctx, admin)
		require.NoError(t, e)
		if admin {
			require.Len(t, items, 1)
			require.True(t, items[0].SaleStartsAt.Equal(start))
		} else {
			require.Empty(t, items)
		}
	}
	_, err := s.PreparePurchase(ctx, 1, p.ID, "solo", "")
	require.ErrorIs(t, err, ErrInvalid)
	now = start
	items, err := s.ListProducts(ctx, false)
	require.NoError(t, err)
	require.Len(t, items, 1)
	first := coreBuy(t, s, db, 1, p, "create", "")
	require.Equal(t, 116.41, first.WeeklyQuotaUSD)
	now = end.Add(-time.Second)
	team, err := s.GetTeam(ctx, first.TeamCode, 2)
	require.NoError(t, err)
	require.True(t, team.ClosesAt.Equal(end))
	coreBuy(t, s, db, 2, p, "join", first.TeamCode)
	now = end
	items, err = s.ListProducts(ctx, false)
	require.NoError(t, err)
	require.Empty(t, items)
	teams, err := s.ListTeams(ctx, 3, 0, false)
	require.NoError(t, err)
	require.Empty(t, teams)
	for _, mode := range []string{"solo", "create"} {
		_, err = s.PreparePurchase(ctx, 3, p.ID, mode, "")
		require.ErrorIs(t, err, ErrInvalid)
	}
	_, err = s.PreparePurchase(ctx, 3, p.ID, "join", first.TeamCode)
	require.ErrorIs(t, err, ErrCannotJoin)
	closed, count, err := s.ListAdminTeamEntitlements(ctx, AdminEntitlementFilter{Page: 1, PageSize: 10, Validity: "all", TeamStatus: "closed"})
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	require.Len(t, closed, 1)
	require.Equal(t, "closed", closed[0].Status)
	cards, err := s.ListCards(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, "active", cards[0].Status)
	p.BlockJoinAfterSale = false
	coreSave(t, s, p)
	last := coreBuy(t, s, db, 3, p, "join", first.TeamCode)
	require.Equal(t, 475.64, last.TotalQuotaUSD)
	require.Equal(t, 118.91, last.WeeklyQuotaUSD)
}

func TestSaleDeadlineKeepsPaidOrderValid(t *testing.T) {
	s, db := corePostgres(t)
	ctx := context.Background()
	now := s.now()
	s.now = func() time.Time { return now }
	cutoff := now.Add(time.Minute)
	p := coreProduct()
	p.SaleEndsAt = &cutoff
	p.BlockJoinAfterSale = true
	p = coreSave(t, s, p)
	first := coreBuy(t, s, db, 1, p, "create", "")
	purchase, err := s.PreparePurchase(ctx, 2, p.ID, "join", first.TeamCode)
	require.NoError(t, err)
	paid := cutoff.Add(-time.Second)
	order := coreOrder(t, db, 2, paid)
	now = cutoff.Add(time.Minute)
	card, err := s.Fulfill(ctx, order, 2, paid, purchase)
	require.NoError(t, err)
	require.Equal(t, first.TeamCode, card.TeamCode)
}

func TestProductExcludesAllCouponsIncludingExistingTeams(t *testing.T) {
	s, db, p, coupon := couponPostgres(t)
	ctx := context.Background()
	c := coreBuy(t, s, db, 1, p, "create", "")
	quote, err := s.PreviewCoupon(ctx, 2, p.ID, "join", c.TeamCode, coupon.Code)
	require.NoError(t, err)
	require.Less(t, quote.AmountCNY, p.PriceCNY)
	p.DisableCoupons = true
	coreSave(t, s, p)
	for _, mode := range []string{"solo", "create", "join"} {
		code := ""
		if mode == "join" {
			code = c.TeamCode
		}
		_, err := s.PreviewCoupon(ctx, 2, p.ID, mode, code, coupon.Code)
		require.ErrorIs(t, err, ErrCoupon)
	}
}
