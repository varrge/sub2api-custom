import { apiClient } from './client'
import type { PaginatedResponse } from '@/types'
import type {
  GroupBuyAnnouncement,
  AdminEntitlementQuery,
  QuotaAdjustmentRequest,
  UsageResetRequest,
  AdminMonthCard,
  AdminTeamEntitlement,
  ChargeAllocation,
  CouponQuote,
  MonthCardCoupon,
  MonthCardSelection,
  EntitlementOrder,
  GroupBuyProduct,
  GroupBuyTeam,
  MonthCard
} from '@/types/groupBuy'
import type { GiftCardConfig, GiftCardPreview, GiftCardIssue, GiftCardBatch } from '@/types/groupBuy'

export const groupBuyAPI = {
  async announcement() {
    return (await apiClient.get<GroupBuyAnnouncement>('/group-buy/announcement')).data
  },
  async previewCoupon(selection: MonthCardSelection, code: string) {
    return (await apiClient.post<CouponQuote>('/group-buy/coupons/preview', {
      product_id: selection.product.id,
      mode: selection.mode,
      team_code: selection.team?.code,
      code
    })).data
  },
  async allocations() {
    return (await apiClient.get<ChargeAllocation[]>('/group-buy/allocations'))
      .data
  },
  async products() {
    return (await apiClient.get<GroupBuyProduct[]>('/group-buy/products')).data
  },
  async teams(group_id?: number) {
    return (
      await apiClient.get<GroupBuyTeam[]>('/group-buy/teams', {
        params: { group_id }
      })
    ).data
  },
  async team(code: string) {
    return (
      await apiClient.get<GroupBuyTeam>(
        `/group-buy/teams/${encodeURIComponent(code)}`
      )
    ).data
  },
  async cards() {
    return (await apiClient.get<MonthCard[]>('/group-buy/cards')).data
  },
  async freezeCard(id: number) {
    return (await apiClient.post<MonthCard>(`/group-buy/cards/${id}/freeze`)).data
  },
  async thawCard(id: number) {
    return (await apiClient.post<MonthCard>(`/group-buy/cards/${id}/thaw`)).data
  },
  async orders() {
    return (await apiClient.get<EntitlementOrder[]>('/group-buy/order')).data
  },
  async setOrder(order: EntitlementOrder) {
    await apiClient.put('/group-buy/order', order)
  }
}
export const adminGroupBuyAPI = {
  async previewGift(config: GiftCardConfig) {
    return (await apiClient.post<GiftCardPreview>('/admin/group-buy/gifts/preview', config)).data
  },
  async issueGift(request: GiftCardIssue) {
    return (await apiClient.post<GiftCardBatch>('/admin/group-buy/gifts', request, { timeout: 120000 })).data
  },
  async giftBatches(page = 1) {
    return (await apiClient.get<PaginatedResponse<GiftCardBatch>>('/admin/group-buy/gifts', { params: { page } })).data
  },
  async giftCards(batchId: number, params: AdminEntitlementQuery, signal?: AbortSignal) {
    return (await apiClient.get<PaginatedResponse<AdminMonthCard>>(`/admin/group-buy/gifts/${batchId}/cards`, { params, signal })).data
  },
  async giftAllocations(batchId: number, cardId: number, page = 1, signal?: AbortSignal) {
    return (await apiClient.get<PaginatedResponse<ChargeAllocation> & { card: MonthCard }>(`/admin/group-buy/gifts/${batchId}/cards/${cardId}/allocations`, { params: { page, page_size: 20 }, signal })).data
  },
  async deleteCard(id: number) {
    return (await apiClient.delete<{ deleted_id: number }>(`/admin/group-buy/entitlements/cards/${id}`)).data
  },
  async announcement() {
    return (await apiClient.get<GroupBuyAnnouncement>('/admin/group-buy/announcement')).data
  },
  async saveAnnouncement(announcement: GroupBuyAnnouncement) {
    return (await apiClient.put<GroupBuyAnnouncement>('/admin/group-buy/announcement', announcement)).data
  },
  async resetUsage(request: UsageResetRequest) {
    return (await apiClient.post<{ updated_count: number }>('/admin/group-buy/entitlements/cards/reset-usage', request)).data
  },
  async adjustQuotas(request: QuotaAdjustmentRequest) {
    return (await apiClient.patch<{ updated_count: number }>('/admin/group-buy/entitlements/cards/quotas', request)).data
  },
  async entitlementTeams(params: AdminEntitlementQuery, signal?: AbortSignal) {
    return (await apiClient.get<PaginatedResponse<AdminTeamEntitlement>>('/admin/group-buy/entitlements/teams', { params, signal })).data
  },
  async entitlementTeamCards(code: string, params: AdminEntitlementQuery, signal?: AbortSignal) {
    return (await apiClient.get<PaginatedResponse<AdminMonthCard>>(`/admin/group-buy/entitlements/teams/${encodeURIComponent(code)}/cards`, { params, signal })).data
  },
  async soloEntitlements(params: AdminEntitlementQuery, signal?: AbortSignal) {
    return (await apiClient.get<PaginatedResponse<AdminMonthCard>>('/admin/group-buy/entitlements/cards', { params, signal })).data
  },
  async freezePolicy() {
    return (await apiClient.get<{ enabled: boolean; starts_at?: string | null; ends_at?: string | null }>('/admin/group-buy/freeze-policy')).data
  },
  async setFreezePolicy(policy: { enabled: boolean; starts_at?: string | null; ends_at?: string | null }) {
    return (await apiClient.put('/admin/group-buy/freeze-policy', policy)).data
  },
  async coupons() {
    return (await apiClient.get<MonthCardCoupon[]>('/admin/group-buy/coupons')).data
  },
  async saveCoupon(coupon: MonthCardCoupon) {
    return (await (coupon.id
      ? apiClient.put<MonthCardCoupon>(`/admin/group-buy/coupons/${coupon.id}`, coupon)
      : apiClient.post<MonthCardCoupon>('/admin/group-buy/coupons', coupon))).data
  },
  async allocations(user_id?: number) {
    return (
      await apiClient.get<ChargeAllocation[]>('/admin/group-buy/allocations', {
        params: { user_id }
      })
    ).data
  },
  async products() {
    return (await apiClient.get<GroupBuyProduct[]>('/admin/group-buy/products'))
      .data
  },
  async cancelTeam(code: string) {
    return (await apiClient.post<GroupBuyTeam>(`/admin/group-buy/teams/${encodeURIComponent(code)}/cancel-recruitment`)).data
  },
  async saveProduct(product: GroupBuyProduct) {
    return (
      await (product.id
        ? apiClient.put<GroupBuyProduct>(
            `/admin/group-buy/products/${product.id}`,
            product
          )
        : apiClient.post<GroupBuyProduct>('/admin/group-buy/products', product))
    ).data
  },
  async teams() {
    return (await apiClient.get<GroupBuyTeam[]>('/admin/group-buy/teams')).data
  },
  async team(code: string, signal?: AbortSignal) {
    const [team, cards] = await Promise.all([
      apiClient.get<GroupBuyTeam>(
        `/admin/group-buy/teams/${encodeURIComponent(code)}`, { signal }
      ),
      apiClient.get<MonthCard[]>(
        `/admin/group-buy/teams/${encodeURIComponent(code)}/cards`, { signal }
      )
    ])
    return { ...team.data, cards: cards.data }
  },
  async cards(user_id?: number) {
    return (
      await apiClient.get<MonthCard[]>('/admin/group-buy/cards', {
        params: { user_id }
      })
    ).data
  }
}
