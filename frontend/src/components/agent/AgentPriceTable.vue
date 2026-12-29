<template>
  <div class="card space-y-5 p-6">
    <div>
      <p class="input-label">{{ t('agent.prices.defaultMarkup') }}</p>
      <RateInput
        :value="markup"
        :label="t('agent.prices.defaultMarkup')"
        :min="1"
        :max="10"
        :disabled="disabled || saving"
        @save="save(null, $event)"
      />
      <p class="mt-2 text-sm text-gray-500 dark:text-dark-400">{{ t('agent.prices.hint') }}</p>
    </div>

    <DataTable :columns="columns" :data="prices" :loading="loading" row-key="group_id">
      <template #cell-name="{ row }">
        <span class="font-medium text-gray-900 dark:text-white">{{ row.name }}</span>
        <span class="ml-2 text-xs text-gray-500 dark:text-dark-400">{{ row.platform }}</span>
      </template>
      <template #cell-rate_multiplier="{ row }">{{ formatMultiplier(row.rate_multiplier) }}</template>
      <template #cell-cost="{ row }">{{ formatMultiplier(row.rate_multiplier * row.cost_rate) }}</template>
      <template #cell-markup="{ row }">
        <RateInput
          :value="row.markup"
          :label="t('agent.prices.groupMarkup', { group: row.name })"
          :min="1"
          :max="10"
          :disabled="disabled || saving"
          :overridden="row.custom_markup !== null"
          @save="save(row.group_id, $event)"
        />
      </template>
      <template #cell-sale="{ row }">
        <span class="font-medium text-gray-900 dark:text-white">{{ formatMultiplier(row.rate_multiplier * row.markup) }}</span>
      </template>
      <template #cell-earn="{ row }">
        <span class="font-medium text-emerald-600 dark:text-emerald-400">{{ formatCurrency(1 - row.cost_rate / row.markup) }}</span>
      </template>
    </DataTable>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { listPrices, setMarkup, type AgentGroupPrice } from '@/api/agent'
import RateInput from '@/components/agent/RateInput.vue'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { formatCurrency } from '@/utils/format'

defineProps<{ markup: number; disabled: boolean }>()
/** 默认倍率由父组件传入，保存后通知父组件重新取 */
const emit = defineEmits<{ saved: [] }>()

const { t } = useI18n()
const appStore = useAppStore()

const prices = ref<AgentGroupPrice[]>([])
const loading = ref(false)
const saving = ref(false)

const columns = computed<Column[]>(() => [
  { key: 'name', label: t('agent.prices.group') },
  { key: 'rate_multiplier', label: t('agent.prices.mainPrice') },
  { key: 'cost', label: t('agent.prices.myCost') },
  { key: 'markup', label: t('agent.prices.myMarkup') },
  { key: 'sale', label: t('agent.prices.mySale') },
  { key: 'earn', label: t('agent.prices.earn') },
])

function formatMultiplier(value: number): string {
  return `${parseFloat(value.toFixed(4))}x`
}

async function load(): Promise<void> {
  loading.value = true
  try {
    prices.value = await listPrices()
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('agent.loadFailed')))
  } finally {
    loading.value = false
  }
}

async function save(groupId: number | null, markup: number | null): Promise<void> {
  saving.value = true
  try {
    await setMarkup(groupId, markup)
    if (groupId === null) emit('saved')
    appStore.showSuccess(t('agent.prices.saved'))
    await load()
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('agent.saveFailed')))
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>
