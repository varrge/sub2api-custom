<template>
  <section
    v-if="(!inline && groups.length) || error"
    class="card my-4 !rounded-3xl !border-0 p-4 shadow-sm ring-1 ring-gray-900/5 dark:!bg-dark-800 dark:ring-dark-700 sm:p-5"
  >
    <div class="mb-3.5 flex flex-wrap items-center justify-between gap-3">
      <div class="flex min-w-0 items-center gap-2.5">
        <span
          class="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-primary-50 text-primary-600 dark:bg-primary-900/30 dark:text-primary-400"
        >
          <Icon name="shield" size="sm" />
        </span>
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2">
            <h2 class="text-sm font-bold text-gray-900 dark:text-white sm:text-base">
              {{ t('groupEvaluations.title') }}
            </h2>
            <span
              class="hidden rounded-full bg-gray-100 px-2 py-0.5 text-[11px] font-medium text-gray-500 dark:bg-dark-700 dark:text-dark-300 sm:inline-flex"
            >
              {{ t('groupEvaluations.poweredBy') }}
            </span>
          </div>
          <p class="mt-0.5 truncate text-xs text-gray-500 dark:text-dark-400">
            {{ t('groupEvaluations.description') }}
          </p>
        </div>
      </div>
      <button
        type="button"
        class="btn btn-ghost btn-sm"
        :disabled="loading"
        @click="load"
      >
        <Icon name="refresh" size="sm" />
        {{ t('common.refresh') }}
      </button>
    </div>

    <p v-if="error" class="text-sm text-gray-500" role="status">{{ error }}</p>

    <!-- Scheme A Status Page Cards -->
    <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
      <button
        v-for="group in groups"
        :key="group.group_id"
        type="button"
        data-testid="evaluation-entry-card"
        class="group flex flex-col justify-between gap-3 rounded-2xl border border-gray-100 bg-gray-50/50 p-4 text-left transition hover:border-primary-300 hover:bg-primary-50/30 focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:border-dark-700 dark:bg-dark-900/30 dark:hover:border-primary-700 dark:hover:bg-dark-700/60"
        :aria-label="`${group.group_name} · ${t('groupEvaluations.title')}`"
        @click="selected = group"
      >
        <!-- Top Row: Group Identity + Circular Score Ring -->
        <div class="flex w-full items-start justify-between gap-3">
          <div class="min-w-0 flex-1 space-y-1">
            <div class="flex items-center gap-1.5">
              <span class="h-2 w-2 shrink-0 rounded-full" :class="healthDotClass(group)" />
              <strong class="truncate text-sm font-bold text-gray-900 dark:text-white">
                {{ group.group_name }}
              </strong>
            </div>
            <div class="flex flex-wrap items-center gap-1.5 text-[11px] text-gray-500 dark:text-dark-400">
              <span
                v-if="group.model"
                class="truncate font-mono text-gray-600 dark:text-gray-300"
              >
                {{ group.model }}
              </span>
              <span
                v-if="group.group_platform"
                class="rounded bg-gray-100 px-1.5 py-0.5 font-medium uppercase text-gray-600 dark:bg-dark-700 dark:text-gray-300"
              >
                {{ group.group_platform }}
              </span>
            </div>
          </div>

          <!-- Circular Score Ring -->
          <div
            class="relative inline-flex h-12 w-12 shrink-0 items-center justify-center"
            :aria-label="ringAriaLabel(group)"
          >
            <svg viewBox="0 0 48 48" class="h-full w-full -rotate-90" aria-hidden="true">
              <circle
                cx="24"
                cy="24"
                r="19"
                fill="none"
                stroke-width="4"
                class="stroke-gray-200 dark:stroke-dark-700"
              />
              <circle
                cx="24"
                cy="24"
                r="19"
                fill="none"
                stroke-width="4"
                stroke-linecap="round"
                :stroke="ringColor(group)"
                :stroke-dasharray="RING_CIRCUMFERENCE"
                :stroke-dashoffset="ringDashOffset(group)"
                class="transition-all duration-300"
              />
            </svg>
            <span
              class="absolute text-xs font-black tabular-nums"
              :class="scoreTextClass(group)"
            >
              {{ ringScoreText(group) }}
            </span>
          </div>
        </div>

        <!-- Middle Row: Tier Verdict + Capability + Token Inflation + Preset -->
        <div class="flex flex-wrap items-center gap-1.5 text-[11px]">
          <span
            class="inline-flex items-center gap-1 rounded-lg px-2 py-0.5 font-semibold"
            :class="healthBadgeClass(group)"
          >
            {{ verdictLabel(group) }}
            <span
              v-if="scoreDeltaText(group)"
              class="font-mono text-[10px] opacity-85"
            >
              ({{ scoreDeltaText(group) }})
            </span>
          </span>

          <span
            v-if="group.summary?.latest_capability_score != null"
            class="inline-flex items-center gap-1 rounded-lg bg-white px-2 py-0.5 font-medium tabular-nums text-gray-700 ring-1 ring-gray-200/80 dark:bg-dark-800 dark:text-gray-200 dark:ring-dark-600"
          >
            {{ t('groupEvaluations.capabilityMetric', { score: group.summary.latest_capability_score }) }}
          </span>

          <span
            v-if="inflationText(group)"
            class="inline-flex items-center gap-1 rounded-lg px-2 py-0.5 font-medium tabular-nums"
            :class="inflationPillClass(group)"
          >
            {{ inflationText(group) }}
          </span>

          <span
            v-if="presetBadgeText(group)"
            class="rounded-lg bg-gray-100 px-1.5 py-0.5 font-mono text-[10px] uppercase text-gray-600 dark:bg-dark-700 dark:text-gray-300"
          >
            {{ presetBadgeText(group) }}
          </span>
        </div>

        <!-- Bottom Row: Cert Badge / Last Check Time + Open Scheme B Detail CTA -->
        <div
          class="flex w-full items-center justify-between gap-2 border-t border-gray-100 pt-2.5 text-[11px] text-gray-500 dark:border-dark-700/70 dark:text-dark-400"
        >
          <span
            v-if="group.show_report_link && group.summary?.latest_has_cert"
            class="inline-flex min-w-0 items-center gap-1 truncate font-medium text-emerald-700 dark:text-emerald-300"
          >
            <Icon name="badge" size="xs" class="shrink-0" />
            <span class="truncate font-mono">
              {{ group.summary.latest_cert_no || t('groupEvaluations.certAvailable') }}
            </span>
          </span>
          <span v-else class="truncate tabular-nums">
            {{ lastCheckText(group) }}
          </span>

          <span
            class="inline-flex shrink-0 items-center gap-0.5 font-semibold text-primary-600 transition group-hover:translate-x-0.5 dark:text-primary-400"
          >
            {{ group.running ? t('groupEvaluations.running') : t('groupEvaluations.viewDetails') }}
            <Icon name="chevronRight" size="xs" />
          </span>
        </div>
      </button>
    </div>
  </section>

  <GroupEvaluationDialog
    :show="selected !== null"
    :group-id="selected?.group_id ?? null"
    :group-name="selected?.group_name"
    @close="selected = null"
    @updated="applyDetail"
  />
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { listEvaluationGroups, type EvaluationGroup } from '@/api/groupEvaluations'
import { formatBeijingDateTime } from '@/utils/beijingDateTime'
import Icon from '@/components/icons/Icon.vue'
import GroupEvaluationDialog from './GroupEvaluationDialog.vue'
import {
  evaluationDot,
  formatInflationPct,
  formatSignedDelta,
  isHighInflationStatus,
  latestEvaluationAt,
  resolveGroupEvaluationState,
  resolveScoreTier,
  scorePercent,
  scoreRingStrokeColor,
} from './evaluationHistory'

const RING_RADIUS = 19
const RING_CIRCUMFERENCE = +(2 * Math.PI * RING_RADIUS).toFixed(2)

const { t, locale } = useI18n()
defineProps<{ inline?: boolean }>()
const emit = defineEmits<{ 'groups-loaded': [groups: EvaluationGroup[]] }>()
const groups = ref<EvaluationGroup[]>([])
const selected = ref<EvaluationGroup | null>(null)
const loading = ref(false)
const error = ref('')
let controller: AbortController | null = null

function openGroup(groupId: number) {
  const group = groups.value.find(item => item.group_id === groupId)
  if (group) selected.value = group
}
defineExpose({ openGroup, refresh: load })

function applyDetail(group: EvaluationGroup) {
  if (selected.value?.group_id !== group.group_id || !group.enabled) return
  groups.value = groups.value.map(item => (item.group_id === group.group_id ? group : item))
  selected.value = group
  emit('groups-loaded', groups.value)
  scheduleRefresh()
}

let poll: ReturnType<typeof setTimeout> | undefined
function scheduleRefresh() {
  clearTimeout(poll)
  if (groups.value.some(group => group.running || group.summary?.latest_status === 'running' || group.summary?.latest_status === 'queued')) {
    poll = setTimeout(() => void load(), 4000)
  }
}

function formatTime(value: string) {
  return formatBeijingDateTime(
    value,
    { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false },
    locale.value,
  )
}

function ringScoreText(group: EvaluationGroup) {
  if (group.summary?.latest_score != null) return String(group.summary.latest_score)
  return '—'
}

function ringAriaLabel(group: EvaluationGroup) {
  if (group.summary?.latest_score != null) {
    return t('groupEvaluations.scoreUnit', { score: group.summary.latest_score })
  }
  return t('groupEvaluations.neverRun')
}

function ringColor(group: EvaluationGroup) {
  return scoreRingStrokeColor(
    resolveGroupEvaluationState(group),
    group.summary?.latest_score,
    group.summary?.latest_max,
  )
}

function ringDashOffset(group: EvaluationGroup) {
  const pct = scorePercent(group.summary?.latest_score, group.summary?.latest_max)
  if (pct === null) return RING_CIRCUMFERENCE
  return +(RING_CIRCUMFERENCE * (1 - pct / 100)).toFixed(2)
}

function scoreTextClass(group: EvaluationGroup) {
  const state = resolveGroupEvaluationState(group)
  if (state === 'running') return 'text-blue-600 dark:text-blue-400'
  switch (resolveScoreTier(group.summary?.latest_score, group.summary?.latest_max)) {
    case 'high':
      return 'text-emerald-600 dark:text-emerald-400'
    case 'medium':
      return 'text-amber-600 dark:text-amber-400'
    case 'low':
      return 'text-red-600 dark:text-red-400'
    default:
      return 'text-gray-400 dark:text-dark-400'
  }
}

function verdictLabel(group: EvaluationGroup) {
  const state = resolveGroupEvaluationState(group)
  if (state === 'running') return t('groupEvaluations.running')
  if (group.summary?.latest_status === 'error') return t('groupEvaluations.health.error')
  const tier = resolveScoreTier(group.summary?.latest_score, group.summary?.latest_max)
  if (tier !== 'none') return t(`groupEvaluations.tier.${tier}`)
  return t(`groupEvaluations.health.${state}`)
}

function scoreDeltaText(group: EvaluationGroup) {
  const cur = group.summary?.latest_score
  const prev = group.summary?.previous_score
  if (cur == null || prev == null) return ''
  return formatSignedDelta(cur - prev)
}

function healthBadgeClass(group: EvaluationGroup) {
  switch (resolveGroupEvaluationState(group)) {
    case 'running':
      return 'bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-300'
    case 'healthy':
      return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
    case 'review':
      return 'bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
    case 'error':
      return 'bg-red-50 text-red-700 dark:bg-red-900/30 dark:text-red-300'
    default:
      return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
  }
}

function healthDotClass(group: EvaluationGroup) {
  return evaluationDot(resolveGroupEvaluationState(group))
}

function inflationText(group: EvaluationGroup) {
  const s = group.summary
  if (!s) return ''
  if (s.latest_output_inflation_pct != null) {
    if (isHighInflationStatus(s.latest_inflation_status)) {
      return t('groupEvaluations.inflationHigh', { pct: formatInflationPct(s.latest_output_inflation_pct) })
    }
    return `${t('groupEvaluations.inflationNormal')} ${formatInflationPct(s.latest_output_inflation_pct)}`
  }
  if (s.latest_inflation_status) {
    return isHighInflationStatus(s.latest_inflation_status)
      ? t('groupEvaluations.inflationHigh', { pct: s.latest_inflation_status })
      : t('groupEvaluations.inflationNormal')
  }
  return ''
}

function inflationPillClass(group: EvaluationGroup) {
  return isHighInflationStatus(group.summary?.latest_inflation_status)
    ? 'bg-amber-50 text-amber-700 dark:bg-amber-900/25 dark:text-amber-300'
    : 'bg-white text-gray-600 ring-1 ring-gray-200/80 dark:bg-dark-800 dark:text-gray-300 dark:ring-dark-600'
}

function presetBadgeText(group: EvaluationGroup) {
  const preset = group.summary?.latest_preset || group.preset
  return preset || (group.sections?.length ? 'custom' : '')
}

function lastCheckText(group: EvaluationGroup) {
  const at = latestEvaluationAt(group)
  return at ? t('groupEvaluations.lastChecked', { time: formatTime(at) }) : t('groupEvaluations.neverRun')
}

async function load() {
  clearTimeout(poll)
  controller?.abort()
  const current = new AbortController()
  controller = current
  loading.value = true
  error.value = ''
  try {
    const result = await listEvaluationGroups(current.signal)
    if (current.signal.aborted) return
    groups.value = result.items.filter(group => group.enabled)
    emit('groups-loaded', groups.value)
    if (selected.value && !groups.value.some(group => group.group_id === selected.value?.group_id)) {
      selected.value = null
    }
    scheduleRefresh()
  } catch (err) {
    if (!current.signal.aborted) {
      groups.value = []
      emit('groups-loaded', [])
      selected.value = null
      const status = (err as { status?: number })?.status
      if (status !== 403 && status !== 404) error.value = t('groupEvaluations.loadFailed')
    }
  } finally {
    if (controller === current) loading.value = false
  }
}

onMounted(() => void load())
onBeforeUnmount(() => {
  clearTimeout(poll)
  controller?.abort()
})
</script>
