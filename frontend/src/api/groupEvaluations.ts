import { apiClient } from './client'

export type EvaluationProtocol = 'auto' | 'chat' | 'anthropic' | 'openai'
export type EvaluationPreset = '' | 'fast' | 'standard' | 'deep'
export type EvaluationAuditStatus =
  | 'queued'
  | 'running'
  | 'done'
  | 'partial'
  | 'cancelled'
  | 'error'

export type EvaluationSectionId =
  | 'fingerprint'
  | 'injection'
  | 'cache'
  | 'tools'
  | 'web'
  | 'tokenizer'
  | 'identity_signals'
  | 'knowledge'
  | 'token_inflation'
  | 'thinking'
  | 'deepseek_official'
  | 'kimi_kvv'
  | 'gpt_official'
  | 'iq'
  | 'vision'
  | 'pelican'

export type EvaluationSectionCategory =
  | 'authenticity'
  | 'features'
  | 'billing'
  | 'capability'

export interface EvaluationSectionMeta {
  id: EvaluationSectionId
  category: EvaluationSectionCategory
  badge: 'scored' | 'unscored' | 'ability' | 'claude' | 'deepseek' | 'kimi' | 'gpt'
}

export const EVALUATION_SECTIONS: readonly EvaluationSectionMeta[] = [
  { id: 'fingerprint', category: 'authenticity', badge: 'scored' },
  { id: 'injection', category: 'authenticity', badge: 'scored' },
  { id: 'cache', category: 'authenticity', badge: 'scored' },
  { id: 'tokenizer', category: 'authenticity', badge: 'unscored' },
  { id: 'identity_signals', category: 'authenticity', badge: 'unscored' },
  { id: 'gpt_official', category: 'authenticity', badge: 'gpt' },
  { id: 'deepseek_official', category: 'authenticity', badge: 'deepseek' },
  { id: 'kimi_kvv', category: 'authenticity', badge: 'kimi' },
  { id: 'tools', category: 'features', badge: 'scored' },
  { id: 'web', category: 'features', badge: 'scored' },
  { id: 'thinking', category: 'features', badge: 'claude' },
  { id: 'token_inflation', category: 'billing', badge: 'unscored' },
  { id: 'knowledge', category: 'billing', badge: 'unscored' },
  { id: 'iq', category: 'capability', badge: 'ability' },
  { id: 'vision', category: 'capability', badge: 'scored' },
  { id: 'pelican', category: 'capability', badge: 'unscored' },
] as const

export interface EvaluationRateLimit {
  cooldown_seconds: number
  next_allowed_at: string | null
}

export interface EvaluationSummary {
  total_runs: number
  completed_runs: number
  error_runs: number
  latest_status: '' | EvaluationAuditStatus
  latest_at: string | null
  latest_mode: '' | 'channel' | 'ability'
  latest_score: number | null
  latest_max: number | null
  previous_score: number | null
  latest_capability_score: number | null
  latest_capability_max: number | null
  latest_inflation_status: string
  latest_input_inflation_pct: number | null
  latest_output_inflation_pct: number | null
  latest_has_cert: boolean
  latest_cert_no: string
  latest_preset: string
  latest_report_url: string
}

export interface EvaluationGroup {
  group_id: number
  group_name: string
  group_platform: string
  enabled: boolean
  automatic: boolean
  interval_seconds: number
  model: string
  protocol: EvaluationProtocol
  preset: EvaluationPreset
  sections: string[]
  show_report_link: boolean
  last_run_at: string | null
  next_run_at: string | null
  running: boolean
  summary?: EvaluationSummary
}

export interface EvaluationConfig extends EvaluationGroup {
  revision: number
  daily_limit: number
  used_requests?: number
  base_url: string
  has_api_key: boolean
  api_key_masked: string
  timeout_seconds: number
  claude_deep: boolean
  force_cache: boolean
  conversation: boolean
  pelican: boolean
  iq_vision_only: boolean
}

export interface EvaluationConfigInput {
  revision: number
  enabled: boolean
  automatic: boolean
  interval_seconds: number
  daily_limit: number
  base_url: string
  api_key?: string
  clear_api_key?: boolean
  model: string
  protocol: EvaluationProtocol
  timeout_seconds: number
  preset: EvaluationPreset
  sections: string[]
  claude_deep: boolean
  force_cache: boolean
  conversation: boolean
  pelican: boolean
  iq_vision_only: boolean
  show_report_link: boolean
}

export interface RunEvaluationInput {
  preset?: Exclude<EvaluationPreset, ''>
  sections?: string[]
}

export interface EvaluationProbe {
  id?: string
  name?: string
  status?: string
  ms?: number
  error?: string
}

export interface EvaluationSkippedItem {
  id?: string
  section?: string
  reason?: string
  message?: string
}

export interface EvaluationCert {
  cert_no?: string
  sig?: string
  verify_url?: string
  issued_at?: string
  expires_at?: number
  issuer?: string
}

export interface EvaluationVerdictTotal {
  mode?: 'channel' | 'ability' | string
  score?: number | null
  max?: number | null
  reason?: string
  parts?: Array<Record<string, unknown>>
}

export interface EvaluationVerdictCapability {
  score?: number | null
  max?: number | null
  iq_score?: number | null
  iq_complete?: boolean
  vision_score?: number | null
  vision_read?: number | null
  vision_read_max?: number | null
  low_alert?: boolean
  note?: string
}

export interface EvaluationTokenInflation {
  status?: string
  input_inflation_pct?: number | null
  output_inflation_pct?: number | null
  rounds?: Array<{
    index?: number
    range?: string
    estimated_input?: number
    reported_input?: number
    input_inflation_pct?: number
    estimated_output?: number
    reported_output?: number
    output_inflation_pct?: number
  }>
}

export interface EvaluationVerdict {
  total?: EvaluationVerdictTotal
  capability?: EvaluationVerdictCapability
  token_inflation?: EvaluationTokenInflation | null
  fingerprint?: Record<string, unknown> | null
  injection?: Record<string, unknown> | null
  cache?: Record<string, unknown> | null
  tools?: Record<string, unknown> | null
  web?: Record<string, unknown> | null
  tokenizer?: Record<string, unknown> | null
  identity_signals?: Record<string, unknown> | null
  knowledge?: Record<string, unknown> | null
  thinking?: Record<string, unknown> | null
  deepseek_official?: Record<string, unknown> | null
  kimi_kvv?: Record<string, unknown> | null
  gpt_official?: Record<string, unknown> | null
  iq?: Record<string, unknown> | null
  vision?: Record<string, unknown> | null
  pelican?: Record<string, unknown> | null
  [key: string]: unknown
}

export interface EvaluationAuditRecord {
  id: number
  group_id: number
  audit_id: string
  report_id: string
  report_url: string
  status: EvaluationAuditStatus
  model: string
  protocol: EvaluationProtocol
  preset: EvaluationPreset
  sections: string[]
  skipped: EvaluationSkippedItem[]
  total_mode: '' | 'channel' | 'ability'
  total_score: number | null
  total_max: number | null
  capability_score: number | null
  capability_max: number | null
  verdict: EvaluationVerdict | null
  probes: EvaluationProbe[]
  cert: EvaluationCert | null
  error: string
  duration_ms: number
  expires_at: string | null
  created_at: string
  updated_at: string
}

export interface EvaluationDetail {
  group: EvaluationGroup
  records: EvaluationAuditRecord[]
}

export interface AdminEvaluationList {
  items: EvaluationConfig[]
  default_base_url: string
  chanshui_base_url: string
  rate_limit: EvaluationRateLimit
}

export interface AdminEvaluationDetail {
  group: EvaluationConfig
  records: EvaluationAuditRecord[]
  default_base_url: string
  chanshui_base_url: string
  rate_limit: EvaluationRateLimit
}

export interface VerifyReportResult {
  verified: boolean
  tampered: boolean
  superseded: boolean
  issuer: string
  cert_no: string
  report_id: string
  model: string
  score: number | null
  original_score: number | null
  mode: string
  scoring_version: string
  original_scoring_version: string
  rescored_at: string
  issued_at: string
  expires_at: number
  sig: string
  verify_url: string
  status: string
  error: string
}

export async function listEvaluationGroups(signal?: AbortSignal) {
  const { data } = await apiClient.get<{ items: EvaluationGroup[] }>('/group-evaluations', { signal })
  return data
}

export async function getEvaluationDetail(
  groupId: number,
  admin: true,
  signal?: AbortSignal,
): Promise<AdminEvaluationDetail>
export async function getEvaluationDetail(
  groupId: number,
  admin?: false,
  signal?: AbortSignal,
): Promise<EvaluationDetail>
export async function getEvaluationDetail(
  groupId: number,
  admin?: boolean,
  signal?: AbortSignal,
): Promise<EvaluationDetail | AdminEvaluationDetail>
export async function getEvaluationDetail(
  groupId: number,
  admin = false,
  signal?: AbortSignal,
): Promise<EvaluationDetail | AdminEvaluationDetail> {
  const { data } = await apiClient.get<EvaluationDetail | AdminEvaluationDetail>(
    `${admin ? '/admin' : ''}/group-evaluations/${groupId}`,
    { signal },
  )
  return data
}

export async function listEvaluationConfigs(signal?: AbortSignal) {
  const { data } = await apiClient.get<AdminEvaluationList>('/admin/group-evaluations', { signal })
  return data
}

export async function saveEvaluationConfig(groupId: number, config: EvaluationConfigInput) {
  const { data } = await apiClient.put<EvaluationConfig>(`/admin/group-evaluations/${groupId}`, config)
  return data
}

export async function runEvaluation(groupId: number, options?: RunEvaluationInput) {
  const hasOptions = Boolean(options && (options.preset || (options.sections && options.sections.length)))
  const { data } = hasOptions
    ? await apiClient.post<{ accepted: boolean }>(`/admin/group-evaluations/${groupId}/run`, options)
    : await apiClient.post<{ accepted: boolean }>(`/admin/group-evaluations/${groupId}/run`)
  return data
}

export async function verifyEvaluationRecord(
  groupId: number,
  recordId: number,
  admin = false,
  signal?: AbortSignal,
) {
  const { data } = await apiClient.get<VerifyReportResult>(
    `${admin ? '/admin' : ''}/group-evaluations/${groupId}/records/${recordId}/verify`,
    { signal },
  )
  return data
}
