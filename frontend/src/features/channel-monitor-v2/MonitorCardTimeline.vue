<template>
  <div class="relative text-xs text-gray-500 dark:text-dark-400">
    <div class="flex items-center justify-between gap-1 tabular-nums">
      <span>{{ buckets?.length ? t('channelMonitorV2.cards.history') : t('channelMonitorV2.cards.noData') }}</span>
      <span>{{ interval }}</span>
    </div>
    <div
      class="relative mt-1 flex h-8 items-end"
      role="group"
      :aria-label="t('channelMonitorV2.cards.history')"
      @mouseleave="active = null"
      @focusout="active = null"
      @keydown.esc="active = null"
    >
      <button
        v-for="(slot, index) in slots"
        :key="slot.start"
        type="button"
        class="bar flex h-full min-w-0 flex-1 items-end rounded-sm pb-1 focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary-500"
        :aria-label="slot.label"
        :tabindex="index === (active ?? 0) ? 0 : -1"
        @mouseenter="active = index"
        @focus="active = index"
        @click="active = index"
        @keydown.left.prevent="move($event, -1)"
        @keydown.right.prevent="move($event, 1)"
      >
        <span
          class="w-full rounded-[3px]"
          :class="[slot.color, active !== null && active !== index && 'opacity-50']"
          :style="{ height: `${slot.height}px` }"
        />
      </button>
      <span
        v-if="active != null && slots[active]"
        role="tooltip"
        class="pointer-events-none absolute inset-x-0 bottom-full z-10 mx-auto w-fit max-w-full whitespace-pre-line rounded-lg bg-gray-900 px-3 py-2 text-xs leading-5 text-white shadow-lg dark:bg-dark-600"
      >{{ slots[active].label }}</span>
    </div>
    <div v-if="slots.length" class="mt-0.5 flex justify-between text-[11px] tabular-nums">
      <span>{{ slots[0].axis }}</span>
      <span>{{ t('channelMonitorV2.cards.now') }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitorCoverage, MonitorMatrixBucket } from '@/api/channelMonitorV2'
import { formatMonitorMs, formatMonitorPercent, formatMonitorSuccessRateFromError } from './monitorFormat'

const props = defineProps<{ buckets: MonitorMatrixBucket[]; coverage: MonitorCoverage; starts: string[] }>()
const { t, locale } = useI18n()
const active = ref<number | null>(null)
const interval = computed(() => {
  const minutes = props.coverage.bucket_seconds / 60
  if (minutes < 60) return t('channelMonitorV2.bucket.minutes', { count: minutes })
  if (minutes < 1440) return t('channelMonitorV2.bucket.hours', { count: minutes / 60 })
  return t('channelMonitorV2.bucket.days', { count: minutes / 1440 })
})
const slots = computed(() => {
  const data = new Map((props.buckets || []).map(bucket => [Date.parse(bucket.bucket_start), bucket]))
  const step = props.coverage.bucket_seconds * 1000
  const clock = new Intl.DateTimeFormat(locale.value, {
    timeZone: 'Asia/Shanghai', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
    ...(step >= 3600_000 ? { month: '2-digit', day: '2-digit' } as const : {}),
  })
  return props.starts.map(start => {
    const time = Date.parse(start)
    const point = data.get(time)
    const axis = clock.format(time)
    const range = `${axis} – ${clock.format(time + step)}`
    if (!point) {
      const pending = time < Date.parse(props.coverage.coverage_start) || time >= Date.parse(props.coverage.data_through)
      const label = `${range}\n${t(pending ? 'channelMonitorV2.cards.pending' : 'channelMonitorV2.matrix.noTraffic')}`
      return { start, axis, label, color: 'bg-gray-200 dark:bg-dark-600', height: 5 }
    }
    const { metrics, health } = point
    const score = health.score
    const color = score == null ? 'bg-gray-400 dark:bg-dark-400'
      : score >= 80 ? 'bg-emerald-600 dark:bg-emerald-400'
        : score >= 50 ? 'bg-amber-500' : 'bg-red-500'
    const label = [
      range,
      t('channelMonitorV2.matrix.scoreLine', { score: score == null ? '–' : Math.round(score) }),
      `${t('channelMonitorV2.cards.availability')} ${formatMonitorSuccessRateFromError(metrics.error_rate)}`,
      t('channelMonitorV2.metrics.cacheRateValue', { value: formatMonitorPercent(metrics.cache_rate) }),
      t('channelMonitorV2.metrics.ttftValue', { value: formatMonitorMs(metrics.ttft.p50_ms) }),
    ].join('\n')
    return { start, axis, label, color, height: score == null ? 10 : 7 + Math.round(score * 0.18) }
  })
})

function move(event: KeyboardEvent, delta: number) {
  const button = event.currentTarget as HTMLButtonElement
  const next = delta > 0 ? button.nextElementSibling : button.previousElementSibling
  if (next instanceof HTMLButtonElement) next.focus()
}
</script>

<style scoped>
.bar { padding-inline: min(2px, 0.35%); }
</style>
