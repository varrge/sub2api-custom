<template>
  <BaseDialog show :title="t('admin.agents.rates.title', { email: agent.email })" width="extra-wide" @close="emit('close')">
    <div class="space-y-5">
      <p class="text-sm text-gray-500 dark:text-dark-400">{{ t('admin.agents.rates.hint') }}</p>

      <div>
        <p class="input-label">{{ t('admin.agents.rates.defaultRate') }}</p>
        <RateInput
          :value="toPercent(defaultRate)"
          :label="t('admin.agents.rates.defaultRate')"
          :min="0.01"
          :max="100"
          :disabled="saving"
          @save="save(null, $event)"
        />
      </div>

      <DataTable :columns="columns" :data="rows" :loading="loading" row-key="group_id">
        <template #cell-name="{ row }">
          <span class="font-medium text-gray-900 dark:text-white">{{ row.name }}</span>
          <span class="ml-2 text-xs text-gray-500 dark:text-dark-400">{{ row.platform }} · {{ row.subscription ? t('admin.agents.rates.plan') : `${row.rate_multiplier}x` }}</span>
        </template>
        <template #cell-account="{ row }">
          <span v-if="row.breakEven === null">-</span>
          <template v-else>
            {{ formatPercent(row.breakEven) }}
            <span v-if="row.cost_rate < row.breakEven" class="badge badge-danger ml-2">
              <Icon name="exclamationTriangle" size="xs" />{{ t('admin.agents.rates.belowCost') }}
            </span>
          </template>
        </template>
        <template #cell-revenue="{ row }">{{ formatCurrency(row.revenue) }}</template>
        <template #cell-markup="{ row }">{{ row.subscription ? '-' : `${row.markup}x` }}</template>
        <template #cell-cost_rate="{ row }">
          <RateInput
            :value="toPercent(row.cost_rate)"
            :label="t('admin.agents.rates.groupRate', { group: row.name })"
            :min="0.01"
            :max="100"
            :disabled="saving"
            :overridden="row.custom_cost_rate !== null"
            @save="save(row.group_id, $event)"
          />
        </template>
      </DataTable>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import agentsAPI, { type AgentAdminSummary, type AgentGroupStats } from '@/api/admin/agents'
import RateInput from '@/components/agent/RateInput.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { formatCurrency } from '@/utils/format'

const props = defineProps<{ agent: AgentAdminSummary }>()
const emit = defineEmits<{ close: []; saved: [] }>()

const { t } = useI18n()
const appStore = useAppStore()

const groups = ref<AgentGroupStats[]>([])
const defaultRate = ref(props.agent.default_cost_rate)
const loading = ref(false)
const saving = ref(false)

const columns = computed<Column[]>(() => [
  { key: 'name', label: t('admin.agents.rates.group') },
  { key: 'revenue', label: t('admin.agents.columns.revenue') },
  { key: 'markup', label: t('admin.agents.rates.markup') },
  { key: 'account', label: t('admin.agents.rates.accountCost') },
  { key: 'cost_rate', label: t('admin.agents.rates.rate') },
])

// 进货折扣按主站售价算，所以低于"真实账号成本 ÷ 按主站售价计的金额"时，主站每卖一单都在亏
const rows = computed(() =>
  groups.value.map((group) => ({ ...group, breakEven: group.base_revenue > 0 ? group.account_cost / group.base_revenue : null })),
)

function toPercent(rate: number): number {
  return parseFloat((rate * 100).toFixed(2))
}

function formatPercent(rate: number): string {
  return `${toPercent(rate)}%`
}

async function load(): Promise<void> {
  loading.value = true
  try {
    groups.value = await agentsAPI.listGroups(props.agent.user_id)
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('agent.loadFailed')))
  } finally {
    loading.value = false
  }
}

async function save(groupId: number | null, percent: number | null): Promise<void> {
  saving.value = true
  try {
    const rate = percent === null ? null : percent / 100
    await agentsAPI.setCostRate(props.agent.user_id, groupId, rate)
    if (groupId === null && rate !== null) defaultRate.value = rate
    appStore.showSuccess(t('admin.agents.saved'))
    emit('saved')
    await load()
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('admin.agents.saveFailed')))
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>
