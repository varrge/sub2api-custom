export interface GroupBuyTier {
  members: number
  quota_usd: number
}
export interface GroupBuyProduct {
  id: number
  group_id: number
  group_name: string
  platform: string
  name: string
  description: string
  price_cny: number
  base_quota_usd: number
  tiers: GroupBuyTier[]
  max_members: number
  recruitment_hours: number
  for_sale: boolean
  sale_starts_at?: string | null
  sale_ends_at?: string | null
  block_join_after_sale?: boolean
  disable_coupons?: boolean
  sort_order: number
}
export interface GroupBuyTeam {
  id: number
  code: string
  product_id: number
  product: GroupBuyProduct
  member_count: number
  current_quota_usd: number
  next_quota_usd: number
  next_members: number
  starts_at: string
  closes_at: string
  status: 'recruiting' | 'full' | 'closed' | 'cancelled'
  joined: boolean
  cards?: MonthCard[]
}
export interface MonthCard {
	card_kind?: 'purchase' | 'gift'
  id: number
  user_id: number
  group_id: number
  order_id: number
  code: string
  group_name: string
  platform: string
  product_name: string
  team_code: string
  team_id: number | null
  status: 'active' | 'frozen' | 'expired' | 'revoked'
  total_quota_usd: number
  total_used_usd: number
  weekly_quota_usd: number
  weekly_used_usd: number
  starts_at: string
  expires_at: string
  weekly_window_start: string
  weekly_window_end: string
  priority: number
  freeze_allowed?: boolean
  frozen_at?: string | null
  remaining_seconds?: number
  original_price_cny?: number | null
  purchase_price_cny?: number | null
}
export interface AdminTeamEntitlement extends GroupBuyTeam {
  active_cards: number
  total_quota_usd: number
  total_used_usd: number
  weekly_quota_usd: number
  weekly_used_usd: number
  expires_at: string | null
}

export interface AdminMonthCard extends MonthCard {
  username: string
  email: string
}

export interface GiftCardConfig {
  name: string
  group_id: number
  source_group_id: number
  include_frozen: boolean
  quota_usd: string
  valid_days: number
}
export interface GiftCardPreview {
  recipient_count: number
  total_quota_usd: string
  preview_token: string
}
export interface GiftCardIssue extends GiftCardConfig {
  request_id: string
  preview_token: string
}
export interface GiftCardBatch extends GiftCardConfig {
  id: number
  group_name: string
  actor_user_id: number
  recipient_count: number
  created_at: string
  expires_at: string
}

export type EntitlementValidity = 'active' | 'expired' | 'all'

export interface AdminEntitlementQuery {
  page: number
  page_size: number
  validity: EntitlementValidity
  search?: string
  group_id?: number
  team_status?: GroupBuyTeam['status']
}
export interface EntitlementRef {
  kind: 'card' | 'legacy'
  id: number
}
export interface EntitlementOrder {
  group_id: number
  items: EntitlementRef[]
}
export type MonthCardMode = 'solo' | 'create' | 'join'
export interface MonthCardSelection {
  product: GroupBuyProduct
  mode: MonthCardMode
  team?: GroupBuyTeam
}
export interface CouponQuote {
  coupon_id: number
  code: string
  original_cny: number
  discount_cny: number
  amount_cny: number
}
export interface MonthCardCoupon {
  id: number
  code: string
  kind: 'fixed' | 'percent'
  value: number
  product_id: number | null
  product_ids?: number[]
  active: boolean
  expires_at: string | null
  max_uses: number
  per_user_limit: number
  used_count: number
}
export interface ChargeAllocation {
  id: number
  request_id: string
  api_key_id: number
  user_id: number
  group_id: number
  kind: 'card' | 'legacy' | 'balance'
  entitlement_id: number
  amount_usd: number
  weekly_window_start: string | null
  started_at: string
  created_at: string
}

// Decimal strings preserve the entered precision through JSON and database writes.
export interface QuotaAdjustmentRequest {
  card_ids: number[]
  total_quota_usd?: string
  weekly_quota_usd?: string
}
export interface QuotaAdjustmentDraft {
  setTotal: boolean
  setWeekly: boolean
  total: string
  weekly: string
}

export interface UsageResetRequest {
  card_ids: number[]
  reset_total: boolean
  reset_weekly: boolean
}
export interface UsageResetDraft {
  resetTotal: boolean
  resetWeekly: boolean
}

export interface GroupBuyAnnouncement {
  content: string
}
