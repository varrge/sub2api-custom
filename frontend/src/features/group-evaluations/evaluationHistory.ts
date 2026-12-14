import type { EvaluationGroup, EvaluationRecord, EvaluationSummary } from '@/api/groupEvaluations'

export type GroupEvaluationState = 'running' | 'healthy' | 'review' | 'error' | 'idle'

export function emptyEvaluationSummary(): EvaluationSummary {
  return {
    candy_total: 0,
    candy_evaluated: 0,
    candy_passed: 0,
    candy_errors: 0,
    candy_last_status: '',
    candy_last_at: null,
    pelican_total: 0,
    pelican_generated: 0,
    pelican_errors: 0,
    pelican_last_status: '',
    pelican_last_at: null,
  }
}

export function recentEvaluationRecords(records: EvaluationRecord[] = []) {
  return [...records]
    .sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at) || b.id - a.id)
    .slice(0, 10)
}

export function candyAccuracyPercent(summary?: EvaluationSummary | null): number | null {
  if (!summary || summary.candy_evaluated <= 0) return null
  return Math.round((summary.candy_passed / summary.candy_evaluated) * 100)
}

export function latestEvaluationAt(group: Pick<EvaluationGroup, 'last_run_at' | 'summary'>): string | null {
  const candidates = [
    group.last_run_at,
    group.summary?.candy_last_at ?? null,
    group.summary?.pelican_last_at ?? null,
  ].filter((item): item is string => Boolean(item))
  if (!candidates.length) return null
  return candidates.sort((a, b) => Date.parse(b) - Date.parse(a))[0]
}

export function resolveGroupEvaluationState(
  group: Pick<EvaluationGroup, 'running' | 'candy_enabled' | 'pelican_enabled' | 'summary'>,
  admin = false,
): GroupEvaluationState {
  if (group.running) return 'running'
  const summary = group.summary
  if (!summary) return 'idle'
  const considerCandy = admin || group.candy_enabled
  const considerPelican = admin || group.pelican_enabled
  const candyEvaluated = considerCandy ? summary.candy_evaluated : 0
  const candyPassed = considerCandy ? summary.candy_passed : 0
  const candyErrors = considerCandy ? summary.candy_errors : 0
  const pelicanGenerated = considerPelican ? summary.pelican_generated : 0
  const pelicanErrors = considerPelican ? summary.pelican_errors : 0
  if ((considerCandy && summary.candy_last_status === 'error') ||
      (considerPelican && summary.pelican_last_status === 'error') ||
      (candyErrors > 0 && candyErrors >= candyEvaluated) ||
      (pelicanErrors > 0 && pelicanErrors >= pelicanGenerated)) return 'error'
  if (candyErrors || pelicanErrors || candyPassed < candyEvaluated) return 'review'
  return candyEvaluated || pelicanGenerated ? 'healthy' : 'idle'
}

export function evaluationDot(state: GroupEvaluationState, idle = 'bg-gray-400') {
  switch (state) {
    case 'running': return 'bg-blue-500 animate-pulse'
    case 'healthy': return 'bg-emerald-500'
    case 'review': return 'bg-amber-500'
    case 'error': return 'bg-red-500'
    default: return idle
  }
}

export function formatEvaluationDuration(durationMs?: number | null): string {
  if (durationMs == null || !Number.isFinite(durationMs) || durationMs <= 0) return '—'
  if (durationMs < 1000) return `${Math.round(durationMs)} ms`
  return `${(durationMs / 1000).toFixed(durationMs >= 10000 ? 1 : 2)} s`
}
