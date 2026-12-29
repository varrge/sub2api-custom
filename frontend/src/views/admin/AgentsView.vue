<template>
  <AppLayout>
    <TablePageLayout>
      <template #filters>
        <div class="flex flex-wrap items-center justify-between gap-3">
          <p class="text-sm text-gray-500 dark:text-dark-400">{{ t('admin.agents.hint') }}</p>
          <div class="flex items-center gap-3">
            <button class="btn btn-secondary px-2 md:px-3" :disabled="loading" :title="t('common.refresh')" @click="load">
              <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
            </button>
            <button v-if="brandReviews.length" class="btn btn-secondary" @click="dialog = 'brandReviews'">
              {{ t('admin.agents.brandReview.title') }}
              <span class="badge badge-danger ml-2">{{ brandReviews.length }}</span>
            </button>
            <button class="btn btn-secondary" @click="dialog = 'domainTarget'">{{ t('admin.agents.domainTarget.title') }}</button>
            <button class="btn btn-primary" @click="openForm(null)">
              <Icon name="plus" size="md" />
              <span>{{ t('admin.agents.create') }}</span>
            </button>
          </div>
        </div>
      </template>

      <template #table>
        <DataTable :columns="columns" :data="agents" :loading="loading" row-key="user_id">
          <template #cell-email="{ row }">
            <div class="text-gray-900 dark:text-white">{{ row.email || '-' }}</div>
            <div class="text-xs text-gray-500 dark:text-dark-400">{{ agentDetail(row) }}</div>
          </template>
          <template #cell-status="{ row }">
            <span class="badge" :class="row.status === 'active' ? 'badge-success' : 'badge-gray'">
              {{ t(`admin.agents.statuses.${row.status}`) }}
            </span>
          </template>
          <template #cell-default_cost_rate="{ row }">{{ formatRate(row.default_cost_rate) }}</template>
          <template #cell-customer_count="{ row }">{{ row.customer_count.toLocaleString() }}</template>
          <template #cell-revenue="{ row }">{{ formatCurrency(row.recent.revenue) }}</template>
          <template #cell-net="{ row }">
            <span :class="netProfit(row) < 0 ? 'font-medium text-red-600 dark:text-red-400' : 'text-gray-900 dark:text-white'">
              {{ formatCurrency(netProfit(row)) }}
            </span>
            <span v-if="netProfit(row) < 0" class="badge badge-danger ml-2">
              <Icon name="exclamationTriangle" size="xs" />{{ t('admin.agents.losing') }}
            </span>
          </template>
          <template #cell-balance="{ row }">
            <div class="font-medium text-gray-900 dark:text-white">{{ formatCurrency(row.balance.available) }}</div>
            <div v-if="row.balance.frozen > 0" class="text-xs text-gray-500 dark:text-dark-400">
              {{ t('admin.agents.frozenAmount', { amount: formatCurrency(row.balance.frozen) }) }}
            </div>
          </template>
          <template #cell-actions="{ row }">
            <div class="flex flex-wrap items-center gap-2">
              <button class="btn btn-secondary btn-sm" @click="open('rates', row)">{{ t('admin.agents.costRates') }}</button>
              <button class="btn btn-secondary btn-sm" @click="open('settle', row)">{{ t('admin.agents.settle') }}</button>
              <button class="btn btn-secondary btn-sm" @click="open('ledger', row)">{{ t('admin.agents.ledger') }}</button>
              <button class="btn btn-secondary btn-sm" @click="openForm(row)">{{ t('common.edit') }}</button>
              <button class="btn btn-secondary btn-sm" @click="open('status', row)">
                {{ row.status === 'active' ? t('admin.agents.disable') : t('admin.agents.enable') }}
              </button>
            </div>
          </template>
        </DataTable>
      </template>
    </TablePageLayout>

    <AgentFormDialog v-if="dialog === 'form'" :agent="selected" @close="closeDialog" @saved="handleSaved" />
    <AgentBrandReviewDialog v-if="dialog === 'brandReviews'" :reviews="brandReviews" @close="closeDialog" @reviewed="handleReviewed" />
    <AgentDomainTargetDialog v-if="dialog === 'domainTarget'" @close="closeDialog" />
    <AgentCostRatesDialog v-if="dialog === 'rates' && selected" :agent="selected" @close="closeDialog" @saved="load" />
    <AgentSettleDialog v-if="dialog === 'settle' && selected" :agent="selected" @close="closeDialog" @saved="handleSaved" />
    <BaseDialog
      v-if="dialog === 'ledger' && selected"
      show
      :title="t('admin.agents.ledgerTitle', { email: selected.email })"
      width="extra-wide"
      @close="closeDialog"
    >
      <AgentLedgerTable :fetch-page="fetchLedger" :export-name="`agent-${selected.user_id}-ledger`" />
    </BaseDialog>
    <ConfirmDialog
      v-if="selected"
      :show="dialog === 'status'"
      :title="selected.status === 'active' ? t('admin.agents.disable') : t('admin.agents.enable')"
      :message="t(selected.status === 'active' ? 'admin.agents.disableConfirm' : 'admin.agents.enableConfirm', { email: selected.email })"
      :danger="selected.status === 'active'"
      @confirm="toggleStatus"
      @cancel="closeDialog"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import agentsAPI, { type AgentAdminSummary, type AgentBrandReview } from '@/api/admin/agents'
import AgentBrandReviewDialog from '@/components/admin/agent/AgentBrandReviewDialog.vue'
import AgentCostRatesDialog from '@/components/admin/agent/AgentCostRatesDialog.vue'
import AgentDomainTargetDialog from '@/components/admin/agent/AgentDomainTargetDialog.vue'
import AgentFormDialog from '@/components/admin/agent/AgentFormDialog.vue'
import AgentSettleDialog from '@/components/admin/agent/AgentSettleDialog.vue'
import AgentLedgerTable from '@/components/agent/AgentLedgerTable.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import Icon from '@/components/icons/Icon.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { formatCurrency } from '@/utils/format'

type DialogName = 'form' | 'rates' | 'settle' | 'ledger' | 'status' | 'domainTarget' | 'brandReviews'

const { t } = useI18n()
const appStore = useAppStore()

const agents = ref<AgentAdminSummary[]>([])
const brandReviews = ref<AgentBrandReview[]>([])
const loading = ref(false)
const dialog = ref<DialogName | null>(null)
const selected = ref<AgentAdminSummary | null>(null)

const columns = computed<Column[]>(() => [
  { key: 'email', label: t('admin.agents.columns.agent') },
  { key: 'status', label: t('common.status') },
  { key: 'net', label: t('admin.agents.columns.net') },
  { key: 'balance', label: t('admin.agents.columns.available') },
  { key: 'revenue', label: t('admin.agents.columns.revenue') },
  { key: 'default_cost_rate', label: t('admin.agents.columns.costRate') },
  { key: 'customer_count', label: t('admin.agents.columns.customers') },
  { key: 'actions', label: t('common.actions') },
])

function agentDetail(row: AgentAdminSummary): string {
  return [`#${row.user_id}`, row.username, row.domain].filter(Boolean).join(' · ')
}

/** 主站净利 = 代理的进货成本（主站实收）− 主站真实账号成本 */
function netProfit(row: AgentAdminSummary): number {
  return row.recent.cost - row.recent_account_cost
}

function formatRate(rate: number): string {
  return `${parseFloat((rate * 100).toFixed(2))}%`
}

function open(name: DialogName, row: AgentAdminSummary): void {
  selected.value = row
  dialog.value = name
}

function openForm(row: AgentAdminSummary | null): void {
  selected.value = row
  dialog.value = 'form'
}

function closeDialog(): void {
  dialog.value = null
}

function handleSaved(): void {
  closeDialog()
  void load()
}

async function handleReviewed(): Promise<void> {
  await load()
  if (!brandReviews.value.length) closeDialog()
}

const fetchLedger = (page: number, pageSize: number) => agentsAPI.listLedger(selected.value!.user_id, page, pageSize)

async function load(): Promise<void> {
  loading.value = true
  try {
    [agents.value, brandReviews.value] = await Promise.all([agentsAPI.list(), agentsAPI.listBrandReviews()])
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('agent.loadFailed')))
  } finally {
    loading.value = false
  }
}

async function toggleStatus(): Promise<void> {
  const agent = selected.value
  if (!agent) return
  closeDialog()
  try {
    await agentsAPI.update(agent.user_id, { status: agent.status === 'active' ? 'disabled' : 'active' })
    appStore.showSuccess(t('admin.agents.saved'))
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('admin.agents.saveFailed')))
  }
  await load()
}

onMounted(load)
</script>
