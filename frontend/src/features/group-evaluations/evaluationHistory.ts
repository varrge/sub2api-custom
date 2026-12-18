import {
  EVALUATION_SECTIONS,
  type EvaluationAuditRecord,
  type EvaluationGroup,
  type EvaluationSectionCategory,
  type EvaluationSectionId,
  type EvaluationSummary,
  type EvaluationVerdict,
} from '@/api/groupEvaluations'

export type GroupEvaluationState = 'running' | 'healthy' | 'review' | 'error' | 'idle'
export type ScoreTier = 'high' | 'medium' | 'low' | 'none'

export function emptyEvaluationSummary(): EvaluationSummary {
  return {
    total_runs: 0,
    completed_runs: 0,
    error_runs: 0,
    latest_status: '',
    latest_at: null,
    latest_mode: '',
    latest_score: null,
    latest_max: null,
    previous_score: null,
    latest_capability_score: null,
    latest_capability_max: null,
    latest_inflation_status: '',
    latest_input_inflation_pct: null,
    latest_output_inflation_pct: null,
    latest_has_cert: false,
    latest_cert_no: '',
    latest_preset: '',
    latest_report_url: '',
  }
}

export function isClaudeModel(model: string): boolean {
  return model.trim().toLowerCase().startsWith('claude-')
}

export function recentEvaluationRecords(records: EvaluationAuditRecord[] = []): EvaluationAuditRecord[] {
  return [...records]
    .sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at) || b.id - a.id)
    .slice(0, 10)
}

export function scorePercent(score?: number | null, max?: number | null): number | null {
  if (score == null || !Number.isFinite(score)) return null
  const denom = max != null && Number.isFinite(max) && max > 0 ? max : 100
  return Math.max(0, Math.min(100, Math.round((score / denom) * 100)))
}

export function resolveScoreTier(score?: number | null, max?: number | null): ScoreTier {
  const pct = scorePercent(score, max)
  if (pct === null) return 'none'
  if (pct >= 90) return 'high'
  if (pct >= 75) return 'medium'
  return 'low'
}

export function isHighInflationStatus(status?: string | null): boolean {
  const s = (status || '').trim().toLowerCase()
  return Boolean(s && !['normal', 'ok', 'pass', 'passed', 'none', 'low', 'good'].includes(s))
}

export function latestEvaluationAt(group: Pick<EvaluationGroup, 'last_run_at' | 'summary'>): string | null {
  const candidates = [group.summary?.latest_at ?? null, group.last_run_at].filter(
    (item): item is string => Boolean(item),
  )
  if (!candidates.length) return null
  return candidates.sort((a, b) => Date.parse(b) - Date.parse(a))[0]
}

export function resolveGroupEvaluationState(
  group: Pick<EvaluationGroup, 'running' | 'summary'>,
): GroupEvaluationState {
  const summary = group.summary
  if (group.running || summary?.latest_status === 'queued' || summary?.latest_status === 'running') {
    return 'running'
  }
  if (!summary || (!summary.total_runs && !summary.latest_status)) return 'idle'
  if (summary.latest_status === 'error' || summary.latest_status === 'cancelled') return 'error'
  const tier = resolveScoreTier(summary.latest_score, summary.latest_max)
  if (tier === 'low') return 'error'
  if (
    tier === 'medium' ||
    summary.latest_status === 'partial' ||
    isHighInflationStatus(summary.latest_inflation_status)
  ) {
    return 'review'
  }
  return summary.completed_runs > 0 || tier === 'high' ? 'healthy' : 'idle'
}

export function evaluationDot(state: GroupEvaluationState, idle = 'bg-gray-400'): string {
  switch (state) {
    case 'running':
      return 'bg-blue-500 animate-pulse'
    case 'healthy':
      return 'bg-emerald-500'
    case 'review':
      return 'bg-amber-500'
    case 'error':
      return 'bg-red-500'
    default:
      return idle
  }
}

export function scoreRingStrokeColor(state: GroupEvaluationState, score?: number | null, max?: number | null): string {
  if (state === 'running') return '#3b82f6'
  const tier = resolveScoreTier(score, max)
  if (tier === 'high') return '#10b981'
  if (tier === 'medium') return '#f59e0b'
  if (tier === 'low') return '#ef4444'
  if (state === 'error') return '#ef4444'
  return '#9ca3af'
}

export function formatEvaluationDuration(durationMs?: number | null): string {
  if (durationMs == null || !Number.isFinite(durationMs) || durationMs <= 0) return '—'
  if (durationMs < 1000) return `${Math.round(durationMs)} ms`
  if (durationMs < 60000) return `${(durationMs / 1000).toFixed(durationMs >= 10000 ? 1 : 2)} s`
  const mins = Math.floor(durationMs / 60000)
  const secs = Math.round((durationMs % 60000) / 1000)
  return `${mins}m ${secs}s`
}

export function formatSignedDelta(delta: number | null): string {
  if (delta == null || !Number.isFinite(delta)) return ''
  if (delta > 0) return `+${delta}`
  return String(delta)
}

export function formatInflationPct(value?: number | null): string {
  if (value == null || !Number.isFinite(value)) return '—'
  const rounded = Math.round(value * 10) / 10
  return `${rounded > 0 ? '+' : ''}${rounded.toFixed(1)}%`
}

export function scoreDeltaAt(records: EvaluationAuditRecord[], index: number): number | null {
  const current = records[index]
  if (!current || current.total_score == null) return null
  for (let i = index + 1; i < records.length; i++) {
    const prev = records[i]
    if ((prev.status === 'done' || prev.status === 'partial') && prev.total_score != null) {
      return current.total_score - prev.total_score
    }
  }
  return null
}

export function safeExternalReportUrl(raw?: string | null): string {
  if (!raw) return ''
  const trimmed = raw.trim()
  try {
    const parsed = new URL(trimmed)
    if (parsed.protocol === 'https:' || parsed.protocol === 'http:') {
      return parsed.toString()
    }
  } catch {
    return ''
  }
  return ''
}

export interface NormalizedTotalPart {
  key: string
  name: string
  score: number
  max: number
  percent: number
  status: 'pass' | 'warn' | 'fail' | 'neutral'
  note: string
}

export function extractTotalParts(verdict?: EvaluationVerdict | null): NormalizedTotalPart[] {
  const rawParts = verdict?.total?.parts
  if (!Array.isArray(rawParts)) return []
  const result: NormalizedTotalPart[] = []
  rawParts.forEach((raw, idx) => {
    if (!raw || typeof raw !== 'object') return
    if (raw.applicable === false) return
    let scoreVal = Number.NaN
    let maxVal = Number.NaN
    if (typeof raw.score === 'number') {
      scoreVal = raw.score
      maxVal = typeof raw.max === 'number'
        ? raw.max
        : typeof raw.weight === 'number'
          ? raw.weight
          : Number(raw.max ?? raw.weight ?? 0)
    } else if (typeof raw.contribution === 'number' && typeof raw.coefficient === 'number' && raw.coefficient > 0) {
      scoreVal = raw.contribution
      maxVal = raw.coefficient
    } else if (typeof raw.points === 'number' && typeof raw.max_points === 'number' && raw.max_points > 0) {
      scoreVal = raw.points
      maxVal = raw.max_points
    } else {
      scoreVal = Number(raw.score ?? raw.contribution ?? raw.points)
      maxVal = Number(raw.max ?? raw.coefficient ?? raw.max_points ?? raw.weight ?? 0)
    }
    if (!Number.isFinite(scoreVal) || !Number.isFinite(maxVal) || maxVal <= 0) return
    const key = String(raw.id || raw.section || raw.key || idx)
    const name = String(raw.name || raw.label || raw.title || raw.id || key)
    const note = String(raw.note || raw.summary || raw.reason || raw.detail || '')
    const percent = Math.max(0, Math.min(100, Math.round((scoreVal / maxVal) * 100)))
    const rawStatus = String(raw.status || '').toLowerCase()
    let status: NormalizedTotalPart['status'] = 'neutral'
    if (['pass', 'passed', 'ok', 'normal', 'healthy', 'done'].includes(rawStatus)) status = 'pass'
    else if (['warn', 'warning', 'degraded', 'partial'].includes(rawStatus)) status = 'warn'
    else if (['fail', 'failed', 'error', 'bad', 'critical'].includes(rawStatus)) status = 'fail'
    else if (raw.known === false) status = 'warn'
    else status = percent >= 85 ? 'pass' : percent >= 60 ? 'warn' : 'fail'
    result.push({ key, name, score: scoreVal, max: maxVal, percent, status, note })
  })
  return result
}

export interface ExtractedSectionCard {
  id: EvaluationSectionId
  category: EvaluationSectionCategory
  state: 'pass' | 'warn' | 'fail' | 'running' | 'skip' | 'info'
  brief: string
  ms?: number
}

function summarizeSectionPayload(id: EvaluationSectionId, payload: Record<string, unknown>): {
  state: ExtractedSectionCard['state']
  brief: string
} {
  const rawStatus = String(payload.status || payload.verdict || payload.result || '').toLowerCase()
  const pieces: string[] = []

  if (id === 'fingerprint') {
    const topModel = payload.top_model ?? payload.model
    const topProb = typeof payload.top_prob === 'number' ? payload.top_prob : null
    if (topModel) pieces.push(String(topModel))
    if (topProb != null && Number.isFinite(topProb)) {
      pieces.push(`${(topProb <= 1 ? topProb * 100 : topProb).toFixed(1)}%`)
    }
  } else if (id === 'token_inflation') {
    const inPct = typeof payload.input_inflation_pct === 'number' ? payload.input_inflation_pct : null
    const outPct = typeof payload.output_inflation_pct === 'number' ? payload.output_inflation_pct : null
    if (inPct != null) pieces.push(`IN ${formatInflationPct(inPct)}`)
    if (outPct != null) pieces.push(`OUT ${formatInflationPct(outPct)}`)
  } else if (id === 'knowledge') {
    const cutoff = payload.cutoff || payload.date || payload.knowledge_cutoff || payload.estimated_cutoff
    if (cutoff) pieces.push(String(cutoff))
  }

  for (const field of ['summary', 'note', 'reason', 'message', 'detail', 'label']) {
    const val = payload[field]
    if (typeof val === 'string' && val.trim()) {
      pieces.push(val.trim())
      break
    }
  }
  if (!pieces.length && typeof payload.score === 'number') {
    const max = typeof payload.max === 'number' ? ` / ${payload.max}` : ''
    pieces.push(`${payload.score}${max}`)
  }

  let state: ExtractedSectionCard['state'] = 'info'
  if (['pass', 'passed', 'ok', 'normal', 'official', 'verified', 'clean', 'true'].includes(rawStatus) || payload.passed === true || payload.ok === true) {
    state = 'pass'
  } else if (['warn', 'warning', 'partial', 'suspicious', 'fluctuating', 'degraded'].includes(rawStatus)) {
    state = 'warn'
  } else if (['fail', 'failed', 'error', 'tampered', 'bad', 'fake', 'inflated', 'injected', 'false'].includes(rawStatus) || payload.passed === false || payload.ok === false) {
    state = 'fail'
  } else if (id === 'fingerprint' && typeof payload.top_prob === 'number') {
    state = payload.top_prob >= 0.8 ? 'pass' : payload.top_prob >= 0.5 ? 'warn' : 'fail'
  } else if (id === 'knowledge') {
    state = 'info'
  } else if (typeof payload.score === 'number') {
    const max = typeof payload.max === 'number' && payload.max > 0 ? payload.max : 100
    const pct = (payload.score / max) * 100
    state = pct >= 85 ? 'pass' : pct >= 60 ? 'warn' : 'fail'
  }

  return {
    state,
    brief: pieces.join(' · '),
  }
}

export function extractSectionCards(record: EvaluationAuditRecord): ExtractedSectionCard[] {
  const verdict = record.verdict || {}
  const probeMap = new Map<string, { status?: string; ms?: number; error?: string }>()
  for (const probe of record.probes || []) {
    if (probe?.id) probeMap.set(probe.id, probe)
  }
  const skippedMap = new Map<string, string>()
  for (const item of record.skipped || []) {
    const sid = item?.id || item?.section
    if (sid) skippedMap.set(sid, item.reason || item.message || '')
  }

  const cards: ExtractedSectionCard[] = []
  for (const meta of EVALUATION_SECTIONS) {
    const payload = verdict[meta.id]
    const probe = probeMap.get(meta.id)
    const skipReason = skippedMap.get(meta.id)

    if (payload && typeof payload === 'object' && !Array.isArray(payload)) {
      const parsed = summarizeSectionPayload(meta.id, payload as Record<string, unknown>)
      cards.push({
        id: meta.id,
        category: meta.category,
        state: parsed.state,
        brief: parsed.brief || probe?.error || '',
        ms: probe?.ms,
      })
      continue
    }

    if (skipReason !== undefined) {
      cards.push({
        id: meta.id,
        category: meta.category,
        state: 'skip',
        brief: skipReason,
      })
      continue
    }

    if (probe) {
      const pStatus = (probe.status || '').toLowerCase()
      const mappedState: ExtractedSectionCard['state'] =
        pStatus === 'running' || pStatus === 'queued'
          ? 'running'
          : pStatus === 'done' || pStatus === 'passed' || pStatus === 'ok'
            ? 'pass'
            : pStatus === 'skipped'
              ? 'skip'
              : pStatus === 'error' || pStatus === 'failed'
                ? 'fail'
                : 'info'
      cards.push({
        id: meta.id,
        category: meta.category,
        state: mappedState,
        brief: probe.error || '',
        ms: probe.ms,
      })
    }
  }
  return cards
}

export function extractPelicanMarkup(verdict?: EvaluationVerdict | null): string {
  const pelican = verdict?.pelican
  if (!pelican || typeof pelican !== 'object') return ''
  for (const key of ['svg', 'html', 'markup', 'code', 'content']) {
    const val = pelican[key]
    if (typeof val === 'string') {
      const trimmed = val.trim()
      if (trimmed.startsWith('<svg') || trimmed.startsWith('<!doctype') || trimmed.startsWith('<html')) {
        return trimmed
      }
    }
  }
  return ''
}

export function extractRetryAfterSeconds(err: unknown): number | null {
  if (!err || typeof err !== 'object') return null
  const e = err as {
    status?: number
    code?: number
    metadata?: Record<string, string>
    response?: {
      status?: number
      headers?: Record<string, string>
      data?: { metadata?: Record<string, string> }
    }
  }
  const metaVal = e.metadata?.retry_after_seconds ?? e.response?.data?.metadata?.retry_after_seconds
  if (metaVal) {
    const parsed = Number.parseInt(metaVal, 10)
    if (Number.isFinite(parsed) && parsed > 0) return parsed
  }
  const headerVal = e.response?.headers?.['retry-after'] ?? e.response?.headers?.['Retry-After']
  if (headerVal) {
    const parsed = Number.parseInt(headerVal, 10)
    if (Number.isFinite(parsed) && parsed > 0) return parsed
  }
  return null
}
