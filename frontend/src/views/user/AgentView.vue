<template>
  <AppLayout>
    <div class="space-y-6">
      <div v-if="loading" class="flex justify-center py-12"><LoadingSpinner /></div>

      <div v-else-if="!overview" class="card">
        <EmptyState :title="t('agent.unavailable')" :description="loadError" :action-text="t('common.refresh')" :action-icon="false" @action="loadOverview" />
      </div>

      <template v-else>
        <div v-if="overview.status === 'disabled'" class="rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm text-amber-800 dark:border-amber-900/40 dark:bg-amber-900/20 dark:text-amber-200">
          {{ t('agent.disabledNotice') }}
        </div>

        <div class="flex w-full gap-1 overflow-x-auto rounded-xl bg-gray-100 p-1 dark:bg-dark-800 sm:w-fit" role="tablist">
          <button
            v-for="tab in tabs"
            :key="tab"
            role="tab"
            :aria-selected="activeTab === tab"
            class="tab whitespace-nowrap"
            :class="{ 'tab-active': activeTab === tab }"
            @click="activeTab = tab"
          >
            {{ t(`agent.tabs.${tab}`) }}
          </button>
        </div>

        <template v-if="activeTab === 'overview'">
          <div class="grid gap-4 lg:grid-cols-3">
            <div v-for="period in periods" :key="period.key" class="card p-5" :data-testid="`agent-${period.key}`">
              <p class="text-sm text-gray-500 dark:text-dark-400">{{ t(`agent.periods.${period.key}`) }}</p>
              <p class="mt-2 text-3xl font-semibold text-emerald-600 dark:text-emerald-400">{{ formatCurrency(period.totals.profit) }}</p>
              <dl class="mt-4 space-y-1.5 text-sm">
                <div class="flex justify-between gap-4">
                  <dt class="text-gray-500 dark:text-dark-400">{{ t('agent.revenue') }}</dt>
                  <dd class="tabular-nums text-gray-900 dark:text-white">{{ formatCurrency(period.totals.revenue) }}</dd>
                </div>
                <div class="flex justify-between gap-4">
                  <dt class="text-gray-500 dark:text-dark-400">{{ t('agent.cost') }}</dt>
                  <dd class="tabular-nums text-gray-900 dark:text-white">{{ formatCurrency(period.totals.cost) }}</dd>
                </div>
                <div class="flex justify-between gap-4">
                  <dt class="text-gray-500 dark:text-dark-400">{{ t('agent.margin') }}</dt>
                  <dd class="tabular-nums text-gray-900 dark:text-white">{{ marginPercent(period.totals) }}</dd>
                </div>
                <div v-if="overview.total.plan_profit > 0" class="flex justify-between gap-4">
                  <dt class="text-gray-500 dark:text-dark-400">{{ t('agent.planProfit') }}</dt>
                  <dd class="tabular-nums text-gray-900 dark:text-white">{{ formatCurrency(period.totals.plan_profit) }}</dd>
                </div>
              </dl>
            </div>
          </div>

          <div class="card p-6">
            <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('agent.balance.title') }}</h3>
            <div class="mt-4 grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
              <div v-for="item in balanceItems" :key="item.key">
                <p class="text-sm text-gray-500 dark:text-dark-400">{{ t(`agent.balance.${item.key}`) }}</p>
                <p class="mt-1 text-xl font-semibold tabular-nums text-gray-900 dark:text-white">{{ formatCurrency(item.amount) }}</p>
                <p v-if="overview.cash_rate" class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">≈ {{ toCash(item.amount) }}</p>
              </div>
            </div>
            <ul class="mt-4 space-y-1 text-xs text-gray-500 dark:text-dark-400">
              <li>{{ t('agent.balance.freezeHint', { days: overview.freeze_days }) }}</li>
              <li v-if="overview.cash_rate">{{ t('agent.balance.cashHint') }}</li>
              <li v-if="uncredited >= 0.01" class="text-amber-600 dark:text-amber-400">
                {{ t('agent.balance.uncreditedHint', { amount: formatCurrency(uncredited) }) }}
              </li>
            </ul>
          </div>

          <div class="card p-6">
            <h3 class="mb-4 text-base font-semibold text-gray-900 dark:text-white">{{ t('agent.trend.title') }}</h3>
            <AgentProfitChart :data="overview.trend" />
          </div>

          <div class="card p-6">
            <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('agent.promote.title') }}</h3>
            <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ t('agent.promote.description') }}</p>
            <div class="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2">
              <div v-for="link in links" :key="link.key" class="space-y-2">
                <p class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t(`agent.promote.${link.key}`) }}</p>
                <div class="flex items-center gap-2 rounded-xl border border-gray-200 bg-gray-50 px-3 py-2 dark:border-dark-700 dark:bg-dark-900">
                  <code class="min-w-0 flex-1 truncate text-sm text-gray-700 dark:text-gray-300">{{ link.url }}</code>
                  <button class="btn btn-secondary btn-sm shrink-0" @click="copyToClipboard(link.url, t('common.copiedToClipboard'))">
                    <Icon name="copy" size="sm" />
                    <span>{{ t('common.copy') }}</span>
                  </button>
                </div>
              </div>
            </div>
          </div>
        </template>

        <template v-else-if="activeTab === 'prices'">
          <AgentPriceTable :markup="overview.markup" :disabled="overview.status === 'disabled'" @saved="refreshOverview" />
          <AgentPlanTable />
        </template>

        <AgentDomainCard v-else-if="activeTab === 'domain'" :disabled="overview.status === 'disabled'" @activated="refreshOverview" />

        <AgentBrandCard v-else-if="activeTab === 'brand'" :domain="overview.domain" :disabled="overview.status === 'disabled'" />

        <div v-else-if="activeTab === 'customers'" class="card space-y-4 p-6">
          <DataTable :columns="customerColumns" :data="customers" :loading="customersLoading" row-key="user_id">
            <template #cell-email="{ row }">
              <div class="text-gray-900 dark:text-white">#{{ row.user_id }} {{ row.email }}</div>
              <div v-if="row.username" class="text-xs text-gray-500 dark:text-dark-400">{{ row.username }}</div>
            </template>
            <template #cell-joined_at="{ row }">{{ formatDateOnly(row.joined_at) }}</template>
            <template #cell-requests="{ row }">{{ row.requests.toLocaleString() }}</template>
            <template #cell-revenue="{ row }">{{ formatCurrency(row.revenue) }}</template>
            <template #cell-cost="{ row }">{{ formatCurrency(row.cost) }}</template>
            <template #cell-profit="{ row }">{{ formatCurrency(row.profit) }}</template>
            <template #cell-credited="{ row }">
              <span class="font-medium text-emerald-600 dark:text-emerald-400">{{ formatCurrency(row.credited) }}</span>
            </template>
          </DataTable>
          <Pagination
            v-if="customerPagination.total > 0"
            :page="customerPagination.page"
            :total="customerPagination.total"
            :page-size="customerPagination.page_size"
            @update:page="handleCustomerPage"
            @update:pageSize="handleCustomerPageSize"
          />
        </div>

        <div v-else class="card p-6">
          <AgentLedgerTable :fetch-page="listLedger" export-name="agent-ledger" />
        </div>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  getOverview,
  listCustomers,
  listLedger,
  type AgentCustomer,
  type AgentOverview,
  type AgentTotals,
} from '@/api/agent'
import AgentBrandCard from '@/components/agent/AgentBrandCard.vue'
import AgentDomainCard from '@/components/agent/AgentDomainCard.vue'
import AgentLedgerTable from '@/components/agent/AgentLedgerTable.vue'
import AgentPlanTable from '@/components/agent/AgentPlanTable.vue'
import AgentPriceTable from '@/components/agent/AgentPriceTable.vue'
import AgentProfitChart from '@/components/agent/AgentProfitChart.vue'
import DataTable from '@/components/common/DataTable.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Pagination from '@/components/common/Pagination.vue'
import type { Column } from '@/components/common/types'
import Icon from '@/components/icons/Icon.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useClipboard } from '@/composables/useClipboard'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { formatCurrency, formatDateOnly } from '@/utils/format'

const { t } = useI18n()
const appStore = useAppStore()
const { copyToClipboard } = useClipboard()

const tabs = ['overview', 'prices', 'domain', 'brand', 'customers', 'ledger'] as const
const activeTab = ref<(typeof tabs)[number]>('overview')

const loading = ref(true)
const loadError = ref('')
const overview = ref<AgentOverview | null>(null)

const customersLoading = ref(false)
const customers = ref<AgentCustomer[]>([])
const customerPagination = reactive({ page: 1, page_size: getPersistedPageSize(), total: 0 })

const periods = computed(() => {
  const o = overview.value
  if (!o) return []
  return [
    { key: 'today', totals: o.today },
    { key: 'month', totals: o.month },
    { key: 'total', totals: o.total },
  ]
})

const balanceItems = computed(() => {
  const b = overview.value?.balance
  if (!b) return []
  const items = [
    { key: 'available', amount: b.available },
    { key: 'frozen', amount: b.frozen },
    { key: 'paidOut', amount: b.paid_out },
    { key: 'credited', amount: b.credited },
  ]
  if (b.adjusted !== 0) items.push({ key: 'adjusted', amount: b.adjusted })
  return items
})

// 按用量算出来的差价里，客户花赠送余额的部分不入账
const uncredited = computed(() => (overview.value ? overview.value.total.profit - overview.value.balance.credited : 0))

const links = computed(() => {
  const o = overview.value
  if (!o) return []
  const origin = o.domain ? `https://${o.domain}` : window.location.origin
  return [
    { key: 'inviteLink', url: `${origin}/register?aff=${encodeURIComponent(o.aff_code)}` },
    { key: 'baseUrl', url: origin },
  ]
})

const customerColumns = computed<Column[]>(() => [
  { key: 'email', label: t('agent.customers.customer') },
  { key: 'joined_at', label: t('agent.customers.joinedAt') },
  { key: 'requests', label: t('agent.customers.requests') },
  { key: 'revenue', label: t('agent.revenue') },
  { key: 'cost', label: t('agent.cost') },
  { key: 'profit', label: t('agent.profit') },
  { key: 'credited', label: t('agent.balance.credited') },
])

function marginPercent(totals: AgentTotals): string {
  return totals.revenue > 0 ? `${((totals.profit / totals.revenue) * 100).toFixed(1)}%` : '-'
}

function toCash(amount: number): string {
  const rate = overview.value?.cash_rate
  return rate ? formatCurrency(amount * rate.per_credit, rate.currency) : ''
}

function errorMessage(error: unknown): string {
  return extractI18nErrorMessage(error, t, 'agent.errors', t('agent.loadFailed'))
}

async function loadOverview(): Promise<void> {
  loading.value = true
  try {
    overview.value = await getOverview()
  } catch (error) {
    loadError.value = errorMessage(error)
  } finally {
    loading.value = false
  }
}

/** 在标签页里改了倍率或域名后更新资料，不显示整页加载状态，避免打断操作 */
async function refreshOverview(): Promise<void> {
  try {
    overview.value = await getOverview()
  } catch (error) {
    appStore.showError(errorMessage(error))
  }
}

async function loadCustomers(): Promise<void> {
  customersLoading.value = true
  try {
    const res = await listCustomers(customerPagination.page, customerPagination.page_size)
    customers.value = res.items
    customerPagination.total = res.total
  } catch (error) {
    appStore.showError(errorMessage(error))
  } finally {
    customersLoading.value = false
  }
}

function handleCustomerPage(page: number): void {
  customerPagination.page = page
  void loadCustomers()
}

function handleCustomerPageSize(pageSize: number): void {
  customerPagination.page_size = pageSize
  handleCustomerPage(1)
}

watch(activeTab, (tab) => {
  if (tab === 'customers') void loadCustomers()
})

onMounted(loadOverview)
</script>
