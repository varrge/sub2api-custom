<template>
  <div v-if="plans.length > 0" class="card space-y-4 p-6">
    <div>
      <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('agent.plans.title') }}</h3>
      <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ t('agent.plans.hint') }}</p>
    </div>

    <DataTable :columns="columns" :data="plans" :row-key="planRowKey">
      <template #cell-name="{ row }">
        <span class="font-medium text-gray-900 dark:text-white">{{ row.name }}</span>
        <span class="ml-2 text-xs text-gray-500 dark:text-dark-400">{{ row.group_name }}</span>
      </template>
      <template #cell-price="{ row }">{{ formatPrice(row, 1) }} / {{ planValiditySuffix(row, t) }}</template>
      <template #cell-cost="{ row }">{{ formatPrice(row, row.cost_rate) }}</template>
      <template #cell-earn="{ row }">
        <span class="font-medium text-emerald-600 dark:text-emerald-400">{{ formatPrice(row, 1 - row.cost_rate) }}</span>
      </template>
    </DataTable>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { listPlans, type AgentPlanPrice } from '@/api/agent'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import { formatPaymentAmount } from '@/components/payment/currency'
import { planValiditySuffix } from '@/components/payment/validity'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const appStore = useAppStore()

const plans = ref<AgentPlanPrice[]>([])

function planRowKey(plan: AgentPlanPrice): string {
  return `${plan.plan_type}:${plan.plan_id}`
}

const columns = computed<Column[]>(() => [
  { key: 'name', label: t('agent.plans.name') },
  { key: 'price', label: t('agent.prices.mainPrice') },
  { key: 'cost', label: t('agent.prices.myCost') },
  { key: 'earn', label: t('agent.plans.earn') },
])

// 套餐没填币种时按美元显示，和客户看到的购买页一致
function formatPrice(plan: AgentPlanPrice, share: number): string {
  return formatPaymentAmount(plan.price * share, plan.currency || 'USD')
}

onMounted(async () => {
  try {
    plans.value = await listPlans()
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('agent.loadFailed')))
  }
})
</script>
