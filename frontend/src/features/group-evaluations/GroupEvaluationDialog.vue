<template>
  <BaseDialog
    :show="show"
    :title="`${detail?.group.group_name || groupName} · ${t('groupEvaluations.title')}`"
    width="extra-wide"
    @close="handleClose"
  >
    <div class="space-y-4">
      <p class="text-xs leading-relaxed text-gray-500 dark:text-dark-400">
        {{ t('groupEvaluations.description') }}
      </p>

      <p
        v-if="error"
        class="rounded-2xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-800/50 dark:bg-red-900/20 dark:text-red-300"
        role="alert"
      >
        {{ error }}
      </p>

      <p
        v-if="loading && !detail"
        class="py-12 text-center text-sm text-gray-500"
        role="status"
      >
        {{ t('common.loading') }}
      </p>

      <template v-if="detail">
        <!-- Schedule & Visibility Status Bar -->
        <div
          class="flex flex-wrap items-center justify-between gap-2.5 rounded-2xl border border-gray-100 bg-gray-50/80 px-4 py-3 text-xs text-gray-600 dark:border-dark-700 dark:bg-dark-800/80 dark:text-dark-300"
        >
          <div class="flex flex-wrap items-center gap-2">
            <span class="inline-flex items-center gap-1.5 font-medium text-gray-700 dark:text-gray-200">
              <Icon name="clock" size="xs" />
              {{
                detail.group.automatic
                  ? t('groupEvaluations.intervalSummary', { seconds: detail.group.interval_seconds })
                  : t('groupEvaluations.manualOnly')
              }}
            </span>
            <span
              v-if="detail.group.model"
              class="rounded-md bg-white px-2 py-0.5 font-mono text-[11px] text-gray-700 ring-1 ring-gray-200 dark:bg-dark-700 dark:text-gray-200 dark:ring-dark-600"
            >
              {{ detail.group.model }} · {{ detail.group.effort }}
            </span>
            <span
              v-if="admin"
              class="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium"
              :class="
                detail.group.enabled
                  ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
                  : 'bg-gray-200/80 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
              "
            >
              <Icon :name="detail.group.enabled ? 'eye' : 'eyeOff'" size="xs" />
              {{ detail.group.enabled ? t('groupEvaluations.publicBadge') : t('groupEvaluations.internalBadge') }}
            </span>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <span
              v-if="detail.group.running"
              role="status"
              class="inline-flex items-center gap-1.5 rounded-full bg-blue-50 px-2.5 py-0.5 font-semibold text-blue-700 dark:bg-blue-900/30 dark:text-blue-300"
            >
              <span class="h-1.5 w-1.5 animate-pulse rounded-full bg-blue-500" />
              {{ t('groupEvaluations.running') }}
            </span>
            <span v-else-if="detail.group.automatic && detail.group.next_run_at" class="tabular-nums">
              {{ t('groupEvaluations.nextRun', { time: formatTime(detail.group.next_run_at) }) }}
            </span>
            <span v-else-if="detail.group.last_run_at" class="tabular-nums">
              {{ t('groupEvaluations.lastChecked', { time: formatTime(detail.group.last_run_at) }) }}
            </span>
          </div>
        </div>

        <!-- Check Kind Switcher -->
        <div
          v-if="kinds.length > 1"
          class="tabs inline-flex"
          role="tablist"
          :aria-label="t('groupEvaluations.tests')"
        >
          <button
            v-for="kind in kinds"
            :key="kind"
            type="button"
            role="tab"
            class="tab inline-flex items-center gap-1.5"
            :class="activeKind === kind ? 'tab-active' : ''"
            :aria-selected="activeKind === kind"
            @click="switchKind(kind)"
          >
            <Icon :name="kind === 'candy' ? 'beaker' : 'sparkles'" size="sm" />
            {{ t(`groupEvaluations.${kind}`) }}
          </button>
        </div>
        <h4
          v-else-if="kinds.length"
          class="inline-flex items-center gap-1.5 text-sm font-bold text-gray-900 dark:text-white"
        >
          <Icon :name="kinds[0] === 'candy' ? 'beaker' : 'sparkles'" size="sm" class="text-primary-500" />
          {{ t(`groupEvaluations.${kinds[0]}`) }}
        </h4>

        <p v-if="!kinds.length" class="py-10 text-center text-sm text-gray-500">
          {{ t('groupEvaluations.unavailable') }}
        </p>
        <p v-else-if="!records.length" class="py-10 text-center text-sm text-gray-500">
          {{ t('groupEvaluations.noResults') }}
        </p>

        <template v-else>
          <!-- Candy Test View -->
          <template v-if="activeKind === 'candy'">
            <div
              class="grid gap-4 rounded-2xl border border-gray-100 bg-gray-50/40 p-4 dark:border-dark-700 dark:bg-dark-800/40 sm:grid-cols-[minmax(0,1fr)_18rem] sm:items-center"
            >
              <div class="space-y-2">
                <p class="text-xs font-medium text-gray-500 dark:text-dark-400">
                  {{ t('groupEvaluations.accuracy', { count: evaluated }) }}
                </p>
                <div class="flex flex-wrap items-baseline gap-3">
                  <strong
                    class="text-3xl font-black tabular-nums"
                    :class="
                      !evaluated
                        ? 'text-gray-900 dark:text-white'
                        : passed === evaluated && !failed
                          ? 'text-emerald-600 dark:text-emerald-400'
                          : 'text-amber-600 dark:text-amber-400'
                    "
                  >
                    {{ evaluated ? `${accuracyPercent}%` : '—' }}
                  </strong>
                  <span class="text-xs font-medium text-gray-600 dark:text-dark-300">
                    {{ t('groupEvaluations.passedCount', { passed, count: evaluated }) }}
                  </span>
                  <span
                    v-if="averageDurationLabel !== '—'"
                    class="rounded-md bg-gray-100 px-2 py-0.5 text-[11px] tabular-nums text-gray-600 dark:bg-dark-700 dark:text-gray-300"
                  >
                    {{ t('groupEvaluations.avgDuration', { duration: averageDurationLabel }) }}
                  </span>
                </div>
                <div
                  v-if="evaluated > 0"
                  class="h-1.5 w-full max-w-xs overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700"
                >
                  <div
                    class="h-full rounded-full transition-all duration-300"
                    :class="passed === evaluated && !failed ? 'bg-emerald-500' : 'bg-amber-500'"
                    :style="{ width: `${accuracyPercent}%` }"
                  />
                </div>
                <p class="text-xs text-gray-500 dark:text-dark-400">
                  {{ t('groupEvaluations.errorCount', { count: failed }) }}
                </p>
              </div>
              <p class="text-xs leading-relaxed text-gray-500 dark:text-dark-400">
                {{ t('groupEvaluations.referenceHint') }}
              </p>
            </div>

            <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
              <h4 class="text-sm font-bold text-gray-900 dark:text-white">
                {{ t('groupEvaluations.recent', { kind: t('groupEvaluations.candy') }) }}
              </h4>
              <span class="text-xs tabular-nums text-gray-500">
                {{ t('groupEvaluations.recordCount', { count: records.length }) }}
              </span>
            </div>

            <div class="overflow-x-auto rounded-2xl border border-gray-100 dark:border-dark-700">
              <table class="w-full text-left text-sm">
                <thead class="bg-gray-50 text-xs font-semibold text-gray-500 dark:bg-dark-800 dark:text-dark-300">
                  <tr>
                    <th class="w-16 px-3.5 py-2.5">{{ t('groupEvaluations.orderCol') }}</th>
                    <th class="px-3.5 py-2.5">{{ t('groupEvaluations.timeModel') }}</th>
                    <th class="px-3.5 py-2.5">{{ t('groupEvaluations.answer') }}</th>
                    <th class="px-3.5 py-2.5">{{ t('groupEvaluations.duration') }}</th>
                    <th class="px-3.5 py-2.5">{{ t('groupEvaluations.result') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
                  <tr
                    v-for="(record, index) in records"
                    :key="record.id"
                    data-testid="candy-record"
                    class="transition hover:bg-gray-50/60 dark:hover:bg-dark-800/40"
                  >
                    <td class="px-3.5 py-3 align-top">
                      <span
                        v-if="index === 0"
                        class="inline-flex rounded-md bg-primary-50 px-1.5 py-0.5 text-[11px] font-semibold text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
                      >
                        {{ t('groupEvaluations.latestBadge') }}
                      </span>
                      <span v-else class="font-mono text-xs text-gray-400">
                        {{ String(index + 1).padStart(2, '0') }}
                      </span>
                    </td>
                    <td class="px-3.5 py-3 align-top">
                      <time class="block text-xs font-medium tabular-nums text-gray-900 dark:text-gray-100">
                        {{ formatTime(record.created_at) }}
                      </time>
                      <small class="mt-0.5 block font-mono text-[11px] text-gray-500 dark:text-dark-400">
                        {{ record.model }} · {{ record.effort }}
                      </small>
                    </td>
                    <td class="max-w-xs whitespace-pre-wrap break-words px-3.5 py-3 align-top">
                      <code
                        class="inline-block rounded-md bg-gray-100 px-2 py-0.5 font-mono text-xs font-semibold text-gray-900 dark:bg-dark-700 dark:text-white"
                      >
                        {{ record.answer || '—' }}
                      </code>
                      <small v-if="record.expected_answer" class="mt-1 block text-[11px] text-gray-500 dark:text-dark-400">
                        {{ t('groupEvaluations.referenceAnswer') }} {{ record.expected_answer }}
                      </small>
                    </td>
                    <td class="px-3.5 py-3 align-top font-mono text-xs tabular-nums text-gray-600 dark:text-gray-300">
                      {{ formatEvaluationDuration(record.duration_ms) }}
                    </td>
                    <td class="px-3.5 py-3 align-top">
                      <span
                        class="inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-semibold"
                        :class="recordStatusBadgeClass(record.status)"
                      >
                        {{ t(`groupEvaluations.status.${record.status}`) }}
                      </span>
                      <small v-if="record.error" class="mt-1 block text-xs text-gray-500 dark:text-dark-400">
                        {{ record.error }}
                      </small>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </template>

          <!-- Pelican Test View: Left-Right Split Pane + Fullscreen Expand -->
          <template v-else>
            <div class="flex flex-wrap items-center justify-between gap-2">
              <h4 class="text-sm font-bold text-gray-900 dark:text-white">
                {{ t('groupEvaluations.recent', { kind: t('groupEvaluations.pelican') }) }}
              </h4>
              <span class="text-xs tabular-nums text-gray-500">
                {{ t('groupEvaluations.recordCount', { count: records.length }) }}
              </span>
            </div>

            <div class="grid items-start gap-4 lg:grid-cols-[17rem_minmax(0,1fr)]">
              <!-- Left Column: Latest 10 Pelican Records -->
              <div
                class="max-h-[440px] space-y-2 overflow-y-auto pr-1"
                :aria-label="t('groupEvaluations.pelicanHistory')"
              >
                <button
                  v-for="(record, index) in records"
                  :key="record.id"
                  type="button"
                  data-testid="pelican-record"
                  class="flex w-full flex-col gap-1.5 rounded-2xl border p-3 text-left transition focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500"
                  :class="
                    selectedPelican?.id === record.id
                      ? 'border-primary-500 bg-primary-50/70 shadow-sm dark:border-primary-500 dark:bg-primary-900/20'
                      : 'border-gray-100 bg-white hover:border-gray-200 hover:bg-gray-50/70 dark:border-dark-700 dark:bg-dark-800/40 dark:hover:bg-dark-700/50'
                  "
                  :aria-pressed="selectedPelican?.id === record.id"
                  @click="selectedPelicanId = record.id"
                >
                  <div class="flex w-full items-center justify-between gap-2">
                    <div class="flex min-w-0 items-center gap-1.5">
                      <span
                        v-if="index === 0"
                        class="rounded bg-primary-100 px-1.5 py-0.5 text-[10px] font-semibold text-primary-700 dark:bg-primary-900/40 dark:text-primary-300"
                      >
                        {{ t('groupEvaluations.latestBadge') }}
                      </span>
                      <span v-else class="font-mono text-[11px] text-gray-400">
                        {{ String(index + 1).padStart(2, '0') }}
                      </span>
                      <time class="truncate text-xs font-semibold tabular-nums text-gray-900 dark:text-white">
                        {{ formatTime(record.created_at) }}
                      </time>
                    </div>
                    <span
                      class="shrink-0 rounded-full px-2 py-0.5 text-[10px] font-semibold"
                      :class="recordStatusBadgeClass(record.status)"
                    >
                      {{ t(`groupEvaluations.status.${record.status}`) }}
                    </span>
                  </div>
                  <div class="flex w-full items-center justify-between gap-2 text-[11px] text-gray-500 dark:text-dark-400">
                    <span class="truncate font-mono">{{ record.model }} · {{ record.effort }}</span>
                    <span class="shrink-0 font-mono tabular-nums">
                      {{ formatEvaluationDuration(record.duration_ms) }}
                    </span>
                  </div>
                </button>
              </div>

              <!-- Right Column: Isolated Sandboxed Artwork Preview -->
              <div
                v-if="selectedPelican"
                class="flex flex-col gap-3 rounded-2xl border border-gray-100 bg-gray-50/50 p-3.5 dark:border-dark-700 dark:bg-dark-800/40"
              >
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="flex flex-wrap items-center gap-2 text-xs">
                    <span class="font-semibold text-gray-800 dark:text-gray-100">
                      {{ t('groupEvaluations.selectedRecord', { time: formatTime(selectedPelican.created_at) }) }}
                    </span>
                    <span class="rounded-md bg-white px-2 py-0.5 font-mono text-[11px] text-gray-600 ring-1 ring-gray-200 dark:bg-dark-700 dark:text-gray-300 dark:ring-dark-600">
                      {{ selectedPelican.model }} · {{ selectedPelican.effort }}
                    </span>
                    <span class="rounded-md bg-gray-100 px-2 py-0.5 font-mono text-[11px] tabular-nums text-gray-600 dark:bg-dark-700 dark:text-gray-300">
                      {{ formatEvaluationDuration(selectedPelican.duration_ms) }}
                    </span>
                  </div>

                  <button
                    v-if="preview"
                    type="button"
                    data-testid="expand-pelican-btn"
                    class="btn btn-secondary btn-sm !py-1 !text-xs"
                    @click="expandedPreview = true"
                  >
                    <Icon name="externalLink" size="xs" />
                    {{ t('groupEvaluations.expandPreview') }}
                  </button>
                </div>

                <p
                  v-if="selectedPelican.error"
                  class="rounded-xl bg-amber-50 px-3 py-2 text-xs text-amber-800 dark:bg-amber-900/20 dark:text-amber-300"
                  role="status"
                >
                  {{ selectedPelican.error }}
                </p>

                <iframe
                  v-if="preview"
                  :key="selectedPelican.id"
                  :srcdoc="preview"
                  sandbox=""
                  referrerpolicy="no-referrer"
                  :title="t('groupEvaluations.previewTitle')"
                  class="h-[400px] w-full rounded-xl border border-gray-200 bg-white dark:border-dark-700"
                />
                <div
                  v-else
                  class="flex h-64 items-center justify-center rounded-xl border border-dashed border-gray-200 bg-white/60 text-sm text-gray-500 dark:border-dark-700 dark:bg-dark-900/30"
                >
                  {{ t('groupEvaluations.noPreview') }}
                </div>

                <p class="text-[11px] text-gray-500 dark:text-dark-400">
                  {{ t('groupEvaluations.staticPreview') }}
                </p>
              </div>
            </div>
          </template>
        </template>

        <p class="rounded-2xl bg-blue-50/80 px-4 py-3 text-xs leading-relaxed text-blue-800 dark:bg-blue-900/20 dark:text-blue-200">
          {{ t('groupEvaluations.diagnosticNotice') }}
        </p>
      </template>
    </div>

    <template #footer>
      <div class="flex w-full flex-wrap items-center justify-between gap-3">
        <span class="text-xs text-gray-500">{{ t('groupEvaluations.readOnly') }}</span>
        <button type="button" class="btn btn-secondary" :disabled="loading" @click="load()">
          <Icon name="refresh" size="sm" />
          {{ t('common.refresh') }}
        </button>
      </div>
    </template>
  </BaseDialog>

  <!-- Fullscreen Pelican Preview Modal -->
  <BaseDialog
    :show="show && expandedPreview && activeKind === 'pelican' && Boolean(selectedPelican)"
    :title="`${detail?.group.group_name || groupName} · ${t('groupEvaluations.pelican')}`"
    width="full"
    :z-index="60"
    close-on-click-outside
    @close="expandedPreview = false"
  >
    <div v-if="selectedPelican" class="space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-gray-50 px-4 py-2.5 text-xs dark:bg-dark-800">
        <div class="flex flex-wrap items-center gap-2">
          <span class="font-semibold text-gray-900 dark:text-white">
            {{ String(selectedPelicanIndex + 1).padStart(2, '0') }} / {{ String(records.length).padStart(2, '0') }}
          </span>
          <span class="tabular-nums text-gray-600 dark:text-gray-300">
            {{ formatTime(selectedPelican.created_at) }}
          </span>
          <span class="rounded bg-white px-2 py-0.5 font-mono text-[11px] text-gray-700 ring-1 ring-gray-200 dark:bg-dark-700 dark:text-gray-200 dark:ring-dark-600">
            {{ selectedPelican.model }} · {{ selectedPelican.effort }}
          </span>
          <span class="font-mono text-gray-500">
            {{ formatEvaluationDuration(selectedPelican.duration_ms) }}
          </span>
        </div>
        <div class="flex items-center gap-2">
          <button
            type="button"
            class="btn btn-secondary btn-sm !py-1 !text-xs"
            :disabled="selectedPelicanIndex <= 0"
            @click="stepPelican(-1)"
          >
            {{ t('groupEvaluations.prevRecord') }}
          </button>
          <button
            type="button"
            class="btn btn-secondary btn-sm !py-1 !text-xs"
            :disabled="selectedPelicanIndex < 0 || selectedPelicanIndex >= records.length - 1"
            @click="stepPelican(1)"
          >
            {{ t('groupEvaluations.nextRecord') }}
          </button>
          <button
            type="button"
            class="btn btn-ghost btn-sm !py-1 !text-xs"
            @click="expandedPreview = false"
          >
            {{ t('groupEvaluations.closeExpand') }}
          </button>
        </div>
      </div>

      <iframe
        v-if="preview"
        :key="`expanded-${selectedPelican.id}`"
        data-testid="expanded-pelican-iframe"
        :srcdoc="preview"
        sandbox=""
        referrerpolicy="no-referrer"
        :title="t('groupEvaluations.previewTitle')"
        class="h-[72vh] w-full rounded-2xl border border-gray-200 bg-white dark:border-dark-700"
      />
      <div
        v-else
        data-testid="expanded-pelican-empty"
        class="flex min-h-[40vh] items-center justify-center rounded-2xl bg-gray-50 p-6 text-sm text-gray-600 dark:bg-dark-900 dark:text-gray-300"
        role="status"
      >
        {{ selectedPelican.error || t('groupEvaluations.noPreview') }}
      </div>
      <p v-if="preview" class="text-xs text-gray-500">{{ t('groupEvaluations.staticPreview') }}</p>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import {
  getEvaluationDetail,
  type EvaluationDetail,
  type EvaluationKind,
  type EvaluationGroup,
  type EvaluationRecord,
} from '@/api/groupEvaluations'
import { formatBeijingDateTime } from '@/utils/beijingDateTime'
import { formatEvaluationDuration, recentEvaluationRecords } from './evaluationHistory'
import { buildSafePreview } from './safePreview'

const props = withDefaults(
  defineProps<{ show: boolean; groupId: number | null; groupName?: string; admin?: boolean; initialKind?: EvaluationKind }>(),
  { groupName: '', admin: false },
)
const emit = defineEmits<{ close: []; updated: [group: EvaluationGroup] }>()
const { t, locale } = useI18n()
const detail = ref<EvaluationDetail | null>(null)
const loading = ref(false)
const error = ref('')
const activeKind = ref<EvaluationKind>('candy')
const selectedPelicanId = ref<number | null>(null)
const expandedPreview = ref(false)
let controller: AbortController | null = null
let poll: ReturnType<typeof setTimeout> | undefined

const kinds = computed<EvaluationKind[]>(() => {
  const group = detail.value?.group
  if (!group) return []
  if (!props.admin && !group.enabled) return []
  return (['candy', 'pelican'] as const).filter(kind => {
    if (group[`${kind}_enabled`] || (props.admin && props.initialKind === kind && group.running)) return true
    return props.admin && (detail.value?.records[kind]?.length ?? 0) > 0
  })
})

const records = computed(() =>
  kinds.value.includes(activeKind.value) ? recentEvaluationRecords(detail.value?.records[activeKind.value]) : [],
)
const passed = computed(() => records.value.filter(record => record.status === 'passed').length)
const evaluated = computed(() =>
  records.value.filter(record => record.status === 'passed' || record.status === 'mismatch').length,
)
const failed = computed(() => records.value.filter(record => record.status === 'error').length)
const accuracyPercent = computed(() => (evaluated.value ? Math.round((passed.value / evaluated.value) * 100) : 0))
const averageDurationLabel = computed(() => {
  const durations = records.value.map(r => r.duration_ms).filter(ms => ms > 0)
  if (!durations.length) return '—'
  const avg = durations.reduce((acc, item) => acc + item, 0) / durations.length
  return formatEvaluationDuration(avg)
})

const selectedPelican = computed(
  () => records.value.find(record => record.id === selectedPelicanId.value) || records.value[0],
)
const selectedPelicanIndex = computed(() =>
  selectedPelican.value ? records.value.findIndex(item => item.id === selectedPelican.value?.id) : -1,
)
const preview = computed(() =>
  activeKind.value === 'pelican' && selectedPelican.value?.html ? buildSafePreview(selectedPelican.value.html) : '',
)

function switchKind(kind: EvaluationKind) {
  activeKind.value = kind
  expandedPreview.value = false
}

function stepPelican(delta: number) {
  const next = records.value[selectedPelicanIndex.value + delta]
  if (next) selectedPelicanId.value = next.id
}

function handleClose() {
  expandedPreview.value = false
  emit('close')
}

function recordStatusBadgeClass(status: EvaluationRecord['status']) {
  switch (status) {
    case 'passed':
    case 'generated':
      return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
    case 'mismatch':
      return 'bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
    default:
      return 'bg-red-50 text-red-700 dark:bg-red-900/30 dark:text-red-300'
  }
}

function formatTime(value: string) {
  return formatBeijingDateTime(
    value,
    { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false },
    locale.value,
  )
}

function stop() {
  controller?.abort()
  controller = null
  clearTimeout(poll)
  loading.value = false
}

async function load() {
  if (!props.show || props.groupId === null) return
  stop()
  const current = new AbortController()
  controller = current
  loading.value = true
  error.value = ''
  try {
    const result = await getEvaluationDetail(props.groupId, props.admin, current.signal)
    if (current.signal.aborted) return
    detail.value = result
    if (!kinds.value.includes(activeKind.value)) activeKind.value = kinds.value[0] || 'candy'
    if (!selectedPelican.value || activeKind.value !== 'pelican') expandedPreview.value = false
    emit('updated', result.group)
    if (result.group.running) poll = setTimeout(() => void load(), 2500)
  } catch {
    if (!current.signal.aborted) {
      detail.value = null
      expandedPreview.value = false
      error.value = t('groupEvaluations.loadFailed')
    }
  } finally {
    if (controller === current) loading.value = false
  }
}

watch(
  () => [props.show, props.groupId, props.admin],
  () => {
    stop()
    detail.value = null
    selectedPelicanId.value = null
    expandedPreview.value = false
    activeKind.value = props.initialKind ?? 'candy'
    if (props.show) void load()
  },
  { immediate: true },
)
onBeforeUnmount(stop)
</script>
