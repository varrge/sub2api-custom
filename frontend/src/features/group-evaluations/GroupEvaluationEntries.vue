<template>
  <section
    v-if="groups.length || error"
    class="card my-4 !rounded-3xl !border-0 p-4 shadow-sm ring-1 ring-gray-900/5 dark:!bg-dark-800 dark:ring-dark-700 sm:p-5"
  >
    <div class="mb-3.5 flex flex-wrap items-center justify-between gap-3">
      <div class="flex min-w-0 items-center gap-2.5">
        <span
          class="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-primary-50 text-primary-600 dark:bg-primary-900/30 dark:text-primary-400"
        >
          <Icon name="beaker" size="sm" />
        </span>
        <div class="min-w-0">
          <h2 class="text-sm font-bold text-gray-900 dark:text-white sm:text-base">
            {{ t('groupEvaluations.title') }}
          </h2>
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

    <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
      <button
        v-for="group in groups"
        :key="group.group_id"
        type="button"
        data-testid="evaluation-entry-card"
        class="group flex flex-col justify-between gap-2.5 rounded-2xl border border-gray-100 bg-gray-50/40 p-3.5 text-left transition hover:border-primary-300 hover:bg-primary-50/40 focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:border-dark-700 dark:bg-dark-900/25 dark:hover:border-primary-700 dark:hover:bg-dark-700/60"
        :aria-label="`${group.group_name} · ${t('groupEvaluations.title')}`"
        @click="selected = group"
      >
        <!-- Top Row: Group Name + Health Status Badge -->
        <div class="flex w-full items-center justify-between gap-2">
          <strong class="min-w-0 flex-1 truncate text-sm font-semibold text-gray-900 dark:text-white">
            {{ group.group_name }}
          </strong>
          <span
            class="inline-flex shrink-0 items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[11px] font-semibold"
            :class="healthBadgeClass(group)"
          >
            <span class="h-1.5 w-1.5 rounded-full" :class="healthDotClass(group)" />
            {{ healthLabel(group) }}
          </span>
        </div>

        <!-- Middle Row: Direct Accuracy / Generation Summary Pills (No Blind Box) -->
        <div class="flex flex-wrap items-center gap-1.5 text-xs">
          <span
            v-if="group.candy_enabled"
            class="inline-flex items-center gap-1 rounded-lg px-2 py-0.5 font-medium tabular-nums"
            :class="candyPillClass(group)"
          >
            <Icon name="beaker" size="xs" />
            {{ candyMetricText(group) }}
          </span>
          <span
            v-if="group.pelican_enabled"
            class="inline-flex items-center gap-1 rounded-lg px-2 py-0.5 font-medium"
            :class="pelicanPillClass(group)"
          >
            <Icon name="sparkles" size="xs" />
            {{ pelicanMetricText(group) }}
          </span>
          <span
            v-if="group.model"
            class="truncate rounded-lg bg-gray-100 px-2 py-0.5 font-mono text-[11px] text-gray-600 dark:bg-dark-700 dark:text-gray-300"
          >
            {{ group.model }} · {{ group.effort }}
          </span>
        </div>

        <!-- Bottom Row: Latest Check Time + Cadence + Details Link -->
        <div class="flex w-full items-center justify-between gap-2 border-t border-gray-100 pt-2 text-[11px] text-gray-500 dark:border-dark-700/70 dark:text-dark-400">
          <span class="truncate tabular-nums">
            {{ lastCheckText(group) }}
          </span>
          <span class="inline-flex shrink-0 items-center gap-0.5 font-medium text-primary-600 transition group-hover:translate-x-0.5 dark:text-primary-400">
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
  candyAccuracyPercent,
  latestEvaluationAt,
  evaluationDot,
  resolveGroupEvaluationState,
} from './evaluationHistory'

const { t, locale } = useI18n()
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
  groups.value = groups.value.map(item => item.group_id === group.group_id ? group : item)
  selected.value = group
  emit('groups-loaded', groups.value)
  scheduleRefresh()
}

let poll: ReturnType<typeof setTimeout> | undefined
function scheduleRefresh() {
  clearTimeout(poll)
  if (groups.value.some(group => group.running)) poll = setTimeout(() => void load(), 5000)
}

function formatTime(value: string) {
  return formatBeijingDateTime(
    value,
    { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false },
    locale.value,
  )
}

function healthLabel(group: EvaluationGroup) {
  const state = resolveGroupEvaluationState(group)
  return t(`groupEvaluations.health.${state}`)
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

function candyMetricText(group: EvaluationGroup) {
  if (group.summary?.candy_errors) {
    return t('groupEvaluations.cardCandyFailures', {
      passed: group.summary.candy_passed, total: group.summary.candy_total, failed: group.summary.candy_errors,
    })
  }
  const rate = candyAccuracyPercent(group.summary)
  if (rate !== null && group.summary) {
    return t('groupEvaluations.cardCandyMetric', {
      rate,
      passed: group.summary.candy_passed,
      total: group.summary.candy_evaluated,
    })
  }
  return t('groupEvaluations.cardCandyEmpty')
}

function candyPillClass(group: EvaluationGroup) {
  if (group.summary?.candy_errors) return 'bg-amber-50 text-amber-700 dark:bg-amber-900/25 dark:text-amber-300'
  const rate = candyAccuracyPercent(group.summary)
  if (rate === null) return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
  return rate === 100
    ? 'bg-emerald-50/90 text-emerald-700 dark:bg-emerald-900/25 dark:text-emerald-300'
    : 'bg-amber-50/90 text-amber-700 dark:bg-amber-900/25 dark:text-amber-300'
}

function pelicanMetricText(group: EvaluationGroup) {
  const last = group.summary?.pelican_last_status
  if (last === 'generated' || (group.summary && group.summary.pelican_generated > 0 && last !== 'error')) {
    return t('groupEvaluations.cardPelicanReady')
  }
  if (last === 'error' || (group.summary && group.summary.pelican_errors > 0)) {
    return t('groupEvaluations.cardPelicanError')
  }
  return t('groupEvaluations.cardPelicanEmpty')
}

function pelicanPillClass(group: EvaluationGroup) {
  const last = group.summary?.pelican_last_status
  if (last === 'generated' || (group.summary && group.summary.pelican_generated > 0 && last !== 'error')) {
    return 'bg-purple-50 text-purple-700 dark:bg-purple-900/25 dark:text-purple-300'
  }
  if (last === 'error') {
    return 'bg-red-50 text-red-700 dark:bg-red-900/25 dark:text-red-300'
  }
  return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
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
    groups.value = result.items.filter(group => group.enabled && (group.candy_enabled || group.pelican_enabled))
    emit('groups-loaded', groups.value)
    if (selected.value && !groups.value.some(group => group.group_id === selected.value?.group_id)) selected.value = null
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
