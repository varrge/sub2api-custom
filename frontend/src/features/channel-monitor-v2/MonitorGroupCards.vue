<template>
  <div v-if="sections.size" class="monitor-groups space-y-6">
    <section v-for="[platform, groups] in sections" :key="platform">
      <h2 class="mb-3 flex items-center gap-2 text-sm font-semibold text-gray-600 dark:text-dark-200">
        {{ platformLabel(platform) }}
        <span class="rounded border border-gray-200 px-1.5 text-xs font-medium tabular-nums dark:border-dark-600">{{ groups.length }}</span>
      </h2>
      <div class="group-grid grid gap-4">
        <article
          v-for="row in groups"
          :key="row.group_id"
          class="flex min-w-0 flex-col gap-4 rounded-lg border border-gray-200 bg-white p-4 shadow-sm dark:border-dark-700 dark:bg-dark-800"
        >
          <header class="grid grid-cols-[auto_minmax(0,1fr)_auto] items-start gap-x-2.5 gap-y-1">
            <span class="row-span-2 flex h-11 w-11 items-center justify-center rounded-lg" :class="platformBadgeLightClass(platform)">
              <PlatformIcon :platform="platform as GroupPlatform" size="lg" />
            </span>
            <h3 class="text-base font-semibold leading-5 text-gray-900 [overflow-wrap:anywhere] dark:text-white" :class="{ 'col-span-2': !row.group_id || !audits.has(row.group_id) }">
              {{ row.group_name || `#${row.group_id}` }}
            </h3>
            <button
              v-if="row.group_id && audits.has(row.group_id)"
              type="button"
              :title="t('groupEvaluations.viewDetails')"
              class="inline-flex min-h-5 items-center gap-1 rounded-md text-xs font-medium text-gray-600 hover:text-primary-600 focus-visible:ring-2 dark:text-dark-200 dark:hover:text-primary-300"
              @click="emit('evaluate', row.group_id)"
            >
              <span class="h-1.5 w-1.5 rounded-full" :class="audits.get(row.group_id)?.dot" />
              {{ t('groupEvaluations.entryLabel') }} {{ audits.get(row.group_id)?.text }}
              <Icon name="chevronRight" size="xs" />
            </button>
            <div class="col-span-2 col-start-2 row-start-2 flex flex-wrap gap-1.5 text-xs">
              <span class="rounded px-1.5 py-0.5 font-medium" :class="platformBadgeLightClass(platform)">{{ platformLabel(platform) }}</span>
              <span
                v-if="row.group_id && rates.has(row.group_id)"
                class="rounded bg-gray-100 px-1.5 py-0.5 tabular-nums text-gray-700 dark:bg-dark-700 dark:text-dark-200"
                :title="t('channelMonitorV2.cards.rateHint')"
              >{{ t('channelMonitorV2.cards.rate') }} {{ rates.get(row.group_id) }}</span>
            </div>
          </header>
          <dl class="mt-auto grid grid-cols-3 divide-x divide-gray-200 rounded-md bg-gray-50 py-2.5 dark:divide-dark-700 dark:bg-dark-900/60">
            <div>
              <dt>{{ t('channelMonitorV2.metrics.cacheRate') }}</dt>
              <dd>{{ row.buckets?.length ? formatMonitorPercent(row.metrics.cache_rate) : '–' }}</dd>
            </div>
            <div>
              <dt>{{ t('channelMonitorV2.cards.availability') }}</dt>
              <dd :class="row.buckets?.length ? availabilityColor[row.health.error_rate] : ''">
                {{ row.buckets?.length ? formatMonitorSuccessRateFromError(row.metrics.error_rate) : '–' }}
              </dd>
            </div>
            <div :title="t('channelMonitorV2.metrics.ttftP50')">
              <dt>{{ t('channelMonitorV2.metrics.ttft') }}</dt>
              <dd>{{ row.buckets?.length && row.metrics.ttft.p50_ms != null ? formatMonitorMs(row.metrics.ttft.p50_ms) : '–' }}</dd>
            </div>
          </dl>
          <MonitorCardTimeline :buckets="row.buckets" :coverage="coverage" :starts="starts" />
        </article>
      </div>
    </section>
  </div>
  <div v-else class="empty-state py-10">
    <p class="empty-state-title">{{ t('channelMonitorV2.empty.title') }}</p>
    <p class="empty-state-description">{{ t('channelMonitorV2.empty.description') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Group, GroupPlatform } from '@/types'
import type { MonitorCoverage, MonitorMatrixRow } from '@/api/channelMonitorV2'
import type { EvaluationGroup } from '@/api/groupEvaluations'
import { evaluationDot, resolveGroupEvaluationState } from '@/features/group-evaluations/evaluationHistory'
import Icon from '@/components/icons/Icon.vue'
import { userGroupsAPI } from '@/api/groups'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { effectiveGroupRate, useTemporaryRateNow } from '@/utils/temporary-rate'
import { peakFactorAt } from '@/utils/peak-rate'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import { platformBadgeLightClass, platformLabel } from '@/utils/platformColors'
import { formatMonitorMs, formatMonitorPercent, formatMonitorSuccessRateFromError, monitorBucketStarts } from './monitorFormat'
import MonitorCardTimeline from './MonitorCardTimeline.vue'

const props = defineProps<{ rows: MonitorMatrixRow[]; coverage: MonitorCoverage; evaluations: EvaluationGroup[] }>()
const emit = defineEmits<{ evaluate: [id: number] }>()
const { t } = useI18n()
const starts = computed(() => monitorBucketStarts(props.coverage))
const audits = computed(() => {
  const result = new Map<number, { dot: string; text: string }>()
  for (const group of props.evaluations) {
    if (!group.enabled) continue
    const state = resolveGroupEvaluationState(group)
    const score = group.summary?.latest_score
    const status = group.summary?.latest_status
    const text = state === 'running' || status === 'error' || status === 'cancelled' || score == null
      ? t(`groupEvaluations.health.${state}`)
      : t('groupEvaluations.scoreUnit', { score })
    result.set(group.group_id, { dot: evaluationDot(state), text })
  }
  return result
})
const auth = useAuthStore()
const app = useAppStore()
const now = useTemporaryRateNow()
const prices = shallowRef<{
  groups: Group[]
  personal: Record<number, number>
  enterprise: Record<number, number>
} | null>(null)
let priceRequest = 0

async function refreshRates() {
  const request = ++priceRequest
  try {
    const [groups, personal, enterprise] = await Promise.all([
      userGroupsAPI.getAvailable(),
      userGroupsAPI.getUserGroupRates(),
      auth.isEnterprise ? userGroupsAPI.getEnterpriseGroupRates() : {},
    ])
    if (request === priceRequest) prices.value = { groups, personal, enterprise }
  } catch {
    // Incomplete override data must never be presented as the public price.
    if (request === priceRequest) prices.value = null
  }
}
watch([() => auth.user?.id, () => auth.isEnterprise], () => {
  prices.value = null
  void refreshRates()
}, { immediate: true })
defineExpose({ refreshRates })

const rateFormat = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 8, useGrouping: false })
const rates = computed(() => {
  const result = new Map<number, string>()
  if (!prices.value) return result
  const { groups, enterprise, personal } = prices.value
  for (const group of groups) {
    let rate = enterprise[group.id]
    if (rate == null) {
      const peak = peakFactorAt(group, now.value, app.cachedPublicSettings?.server_utc_offset)
      if (peak == null || (group.rate_multiplier == null && personal[group.id] == null)) continue
      rate = effectiveGroupRate(group, personal[group.id], now.value) * peak
    }
    if (Number.isFinite(rate)) result.set(group.id, `${rateFormat.format(rate)}x`)
  }
  return result
})
const availabilityColor = {
  healthy: 'text-emerald-700 dark:text-emerald-400',
  warning: 'text-amber-700 dark:text-amber-400',
  critical: 'text-red-600 dark:text-red-400',
  unknown: '',
}
const sections = computed(() => {
  const grouped = new Map<string, MonitorMatrixRow[]>()
  for (const row of props.rows) {
    const rows = grouped.get(row.platform) ?? []
    rows.push(row)
    grouped.set(row.platform, rows)
  }
  return grouped
})
</script>

<style scoped>
.monitor-groups { container-type: inline-size; }
@container (min-width: 39rem) {
  .group-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@container (min-width: 57rem) {
  .group-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
article { container-type: inline-size; }
dl > div { @apply px-3; }
dt { @apply text-xs text-gray-500 dark:text-dark-400; }
dd { @apply mt-1 text-xl font-semibold leading-6 tabular-nums; }
@container (max-width: 18rem) {
  header h3 { grid-column: 2 / -1; }
  header button { grid-area: 3 / 2 / auto / -1; }
  dl > div { @apply px-1.5; }
  dd { @apply text-base; }
}
</style>
