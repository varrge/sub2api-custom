/**
 * 二级代理面板接口。代理身份由登录态决定，请求里不传代理 ID。
 */

import { apiClient } from './client'
import type { PaginatedResponse } from '@/types'

export interface AgentTotals {
  /** 只统计按量计费的请求 */
  requests: number
  /** 销售额：客户按量扣费 + 套餐实付（扣除手续费和退款），单位为平台额度 */
  revenue: number
  /** 上级成本：按主站售价计的金额 × 进货折扣 */
  cost: number
  profit: number
  /** profit 里来自订阅套餐的部分 */
  plan_profit: number
}

export interface AgentDailyPoint extends AgentTotals {
  date: string
}

export interface AgentBalance {
  /** 累计入账的差价，已扣退款冲回 */
  credited: number
  adjusted: number
  available: number
  frozen: number
  paid_out: number
}

export interface AgentProfile {
  user_id: number
  status: 'active' | 'disabled'
  domain: string
  freeze_days: number
  default_cost_rate: number
  /** 默认售价倍率：客户售价 = 主站售价 × 倍率 */
  markup: number
  aff_code: string
  customer_count: number
  created_at: string
}

export interface AgentOverview extends AgentProfile {
  today: AgentTotals
  month: AgentTotals
  total: AgentTotals
  trend: AgentDailyPoint[]
  balance: AgentBalance
  /** 客户用了多种币种付款时为 null */
  cash_rate: { currency: string; per_credit: number } | null
}

export interface AgentGroupPrice {
  group_id: number
  name: string
  platform: string
  rate_multiplier: number
  cost_rate: number
  /** 当前生效的售价倍率 */
  markup: number
  /** 为 null 表示跟随默认倍率 */
  custom_markup: number | null
}

export interface AgentPlanPrice {
  plan_type: 'subscription' | 'month_card'
  plan_id: number
  name: string
  group_name: string
  price: number
  /** 套餐标价的币种，可能为空 */
  currency: string
  validity_days: number
  validity_unit: string
  cost_rate: number
}

export interface AgentDomainBinding {
  /** 已生效的域名 */
  domain: string
  /** 等待 DNS 验证的域名 */
  pending_domain: string
  txt_name: string
  txt_value: string
  /** 域名要指向的主站地址，管理员没配置时可能为空 */
  target: string
  target_type: 'A' | 'AAAA' | 'CNAME' | ''
}

export interface AgentDomainCheck extends AgentDomainBinding {
  txt_verified: boolean
  /** 只作提示：套了 CDN 时会是 false */
  pointed: boolean
  resolved_ips: string[]
}

/** 代理站的品牌和公告。站名为空表示整站跟随主站 */
export interface AgentBrand {
  site_name: string
  /** data:image/...;base64 格式 */
  site_logo: string
  contact_info: string
  doc_url: string
  announcement_title: string
  announcement_content: string
}

export interface AgentBrandSubmission {
  id: number
  status: 'pending' | 'rejected'
  reject_reason: string
  submitted_at: string
  brand: AgentBrand
}

export interface AgentBrandState {
  /** 已生效、正在显示的品牌 */
  live: AgentBrand
  /** 待审核或被驳回的提交，没有时为 null */
  submission: AgentBrandSubmission | null
}

export interface AgentCustomer extends AgentTotals {
  user_id: number
  email: string
  username: string
  joined_at: string
  credited: number
}

export type AgentLedgerKind = 'margin' | 'payout_balance' | 'payout_offline' | 'adjust'

export interface AgentLedgerEntry {
  id: number
  kind: AgentLedgerKind
  amount: number
  entry_date: string
  customer_id: number | null
  customer_email: string
  /** 套餐订单号，按量差价和结算为 null */
  order_id: number | null
  note: string
  created_at: string
}

export async function getOverview(): Promise<AgentOverview> {
  const { data } = await apiClient.get<AgentOverview>('/agent/overview')
  return data
}

export async function listPrices(): Promise<AgentGroupPrice[]> {
  const { data } = await apiClient.get<AgentGroupPrice[]>('/agent/prices')
  return data
}

export async function listPlans(): Promise<AgentPlanPrice[]> {
  const { data } = await apiClient.get<AgentPlanPrice[]>('/agent/plans')
  return data
}

export async function listCustomers(page: number, pageSize: number): Promise<PaginatedResponse<AgentCustomer>> {
  const { data } = await apiClient.get<PaginatedResponse<AgentCustomer>>('/agent/customers', {
    params: { page, page_size: pageSize },
  })
  return data
}

export async function listLedger(page: number, pageSize: number): Promise<PaginatedResponse<AgentLedgerEntry>> {
  const { data } = await apiClient.get<PaginatedResponse<AgentLedgerEntry>>('/agent/ledger', {
    params: { page, page_size: pageSize },
  })
  return data
}

/** groupId 为 null 时改默认倍率；markup 为 null 时该分组恢复默认倍率 */
export async function setMarkup(groupId: number | null, markup: number | null): Promise<void> {
  await apiClient.put('/agent/markup', { group_id: groupId, markup })
}

export async function getDomain(): Promise<AgentDomainBinding> {
  const { data } = await apiClient.get<AgentDomainBinding>('/agent/domain')
  return data
}

/** 登记想绑定的域名，通过 checkDomain 验证后才生效；传空字符串表示放弃 */
export async function requestDomain(domain: string): Promise<AgentDomainBinding> {
  const { data } = await apiClient.put<AgentDomainBinding>('/agent/domain', { domain })
  return data
}

export async function checkDomain(): Promise<AgentDomainCheck> {
  const { data } = await apiClient.post<AgentDomainCheck>('/agent/domain/check')
  return data
}

export async function getBrand(): Promise<AgentBrandState> {
  const { data } = await apiClient.get<AgentBrandState>('/agent/brand')
  return data
}

/** 有改动时提交给主站审核；改回已生效的内容或全部清空时直接生效 */
export async function setBrand(brand: AgentBrand): Promise<AgentBrandState> {
  const { data } = await apiClient.put<AgentBrandState>('/agent/brand', brand)
  return data
}
