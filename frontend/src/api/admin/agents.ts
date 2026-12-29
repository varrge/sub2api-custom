/**
 * 管理后台：二级代理管理
 */

import { apiClient } from '../client'
import type { PaginatedResponse } from '@/types'
import type {
  AgentBalance,
  AgentBrand,
  AgentBrandSubmission,
  AgentGroupPrice,
  AgentLedgerEntry,
  AgentLedgerKind,
  AgentProfile,
  AgentTotals,
} from '../agent'

export interface AgentAdminSummary extends AgentProfile {
  email: string
  username: string
  total: AgentTotals
  /** 最近 30 天 */
  recent: AgentTotals
  recent_account_cost: number
  balance: AgentBalance
}

export interface AgentGroupStats extends AgentGroupPrice {
  /** 套餐分组：销售额来自套餐订单，不叠加代理倍率 */
  subscription: boolean
  /** 为 null 表示跟随默认折扣 */
  custom_cost_rate: number | null
  revenue: number
  /** 同一批用量按主站售价计的金额，不含代理加价 */
  base_revenue: number
  cost: number
  account_cost: number
}

export interface CreateAgentRequest {
  user_id: number
  cost_rate: number
  domain: string
  freeze_days: number
}

export interface UpdateAgentRequest {
  status?: AgentProfile['status']
  domain?: string
  freeze_days?: number
}

export interface AddAgentLedgerRequest {
  kind: Exclude<AgentLedgerKind, 'margin'>
  amount: number
  note: string
  /** 同一笔操作重试时保持不变，避免重复登记 */
  request_id: string
}

export interface AgentBrandReview extends AgentBrandSubmission {
  agent_id: number
  email: string
  domain: string
  /** 当前正在显示的品牌，用来对照改了什么 */
  live: AgentBrand
}

export async function list(): Promise<AgentAdminSummary[]> {
  const { data } = await apiClient.get<AgentAdminSummary[]>('/admin/agents')
  return data
}

export async function create(payload: CreateAgentRequest): Promise<void> {
  await apiClient.post('/admin/agents', payload)
}

export async function update(userId: number, payload: UpdateAgentRequest): Promise<void> {
  await apiClient.patch(`/admin/agents/${userId}`, payload)
}

/** groupId 为 null 时改默认折扣；costRate 为 null 时该分组恢复默认折扣 */
export async function setCostRate(userId: number, groupId: number | null, costRate: number | null): Promise<void> {
  await apiClient.put(`/admin/agents/${userId}/cost-rate`, { group_id: groupId, cost_rate: costRate })
}

export async function listGroups(userId: number): Promise<AgentGroupStats[]> {
  const { data } = await apiClient.get<AgentGroupStats[]>(`/admin/agents/${userId}/groups`)
  return data
}

export async function listLedger(
  userId: number,
  page: number,
  pageSize: number,
): Promise<PaginatedResponse<AgentLedgerEntry>> {
  const { data } = await apiClient.get<PaginatedResponse<AgentLedgerEntry>>(`/admin/agents/${userId}/ledger`, {
    params: { page, page_size: pageSize },
  })
  return data
}

export async function addLedgerEntry(userId: number, payload: AddAgentLedgerRequest): Promise<void> {
  await apiClient.post(`/admin/agents/${userId}/ledger`, payload)
}

/** 代理域名要解析到的主站地址 */
export async function getDomainTarget(): Promise<string> {
  const { data } = await apiClient.get<{ target: string }>('/admin/agents/domain-target')
  return data.target
}

export async function setDomainTarget(target: string): Promise<void> {
  await apiClient.put('/admin/agents/domain-target', { target })
}

/** 所有待审核的品牌提交，先提交的在前 */
export async function listBrandReviews(): Promise<AgentBrandReview[]> {
  const { data } = await apiClient.get<AgentBrandReview[]>('/admin/agents/brand-reviews')
  return data
}

export async function approveBrand(submissionId: number): Promise<void> {
  await apiClient.post(`/admin/agents/brand-reviews/${submissionId}/approve`)
}

export async function rejectBrand(submissionId: number, reason: string): Promise<void> {
  await apiClient.post(`/admin/agents/brand-reviews/${submissionId}/reject`, { reason })
}

const agentsAPI = {
  list,
  create,
  update,
  setCostRate,
  listGroups,
  listLedger,
  addLedgerEntry,
  getDomainTarget,
  setDomainTarget,
  listBrandReviews,
  approveBrand,
  rejectBrand,
}

export default agentsAPI
