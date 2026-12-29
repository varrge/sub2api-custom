<template>
  <div class="space-y-4">
    <div class="flex justify-end">
      <button class="btn btn-secondary btn-sm" :disabled="exporting || pagination.total === 0" @click="exportCSV">
        <Icon name="download" size="sm" />
        <span>{{ exporting ? t('agent.ledger.exporting') : t('agent.ledger.export') }}</span>
      </button>
    </div>
    <DataTable :columns="columns" :data="entries" :loading="loading" row-key="id">
      <template #cell-kind="{ row }">
        <span class="badge" :class="kindClass(row)">{{ kindLabel(row) }}</span>
      </template>
      <template #cell-amount="{ row }">
        <span class="font-medium tabular-nums text-gray-900 dark:text-white">{{ formatSigned(row.amount) }}</span>
      </template>
      <template #cell-customer_email="{ row }">{{ customerLabel(row) || '-' }}</template>
      <template #cell-note="{ row }">
        <span class="whitespace-pre-wrap break-words">{{ noteLabel(row) || '-' }}</span>
      </template>
    </DataTable>
    <Pagination
      v-if="pagination.total > 0"
      :page="pagination.page"
      :total="pagination.total"
      :page-size="pagination.page_size"
      @update:page="handlePageChange"
      @update:pageSize="handlePageSizeChange"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AgentLedgerEntry } from '@/api/agent'
import type { PaginatedResponse } from '@/types'
import type { Column } from '@/components/common/types'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { downloadCSV } from '@/utils/csv'
import { formatCurrency } from '@/utils/format'

const EXPORT_PAGE_SIZE = 1000

const props = defineProps<{
  fetchPage: (page: number, pageSize: number) => Promise<PaginatedResponse<AgentLedgerEntry>>
  exportName: string
}>()

const { t } = useI18n()
const appStore = useAppStore()

const entries = ref<AgentLedgerEntry[]>([])
const loading = ref(false)
const exporting = ref(false)
const pagination = reactive({ page: 1, page_size: getPersistedPageSize(), total: 0 })

const columns = computed<Column[]>(() => [
  { key: 'entry_date', label: t('agent.ledger.date') },
  { key: 'kind', label: t('agent.ledger.kind') },
  { key: 'amount', label: t('agent.ledger.amount') },
  { key: 'customer_email', label: t('agent.ledger.customer') },
  { key: 'note', label: t('agent.ledger.note') },
])

function kindLabel(row: AgentLedgerEntry): string {
  let kind: string = row.kind
  if (row.kind === 'margin' && row.amount < 0) kind = 'reversal'
  else if (row.order_id !== null) kind = 'plan'
  return t(`agent.ledger.kinds.${kind}`)
}

function noteLabel(row: AgentLedgerEntry): string {
  return row.order_id === null ? row.note : t('agent.ledger.planOrder', { id: row.order_id })
}

function kindClass(row: AgentLedgerEntry): string {
  if (row.kind === 'margin') return row.amount < 0 ? 'badge-danger' : 'badge-success'
  return row.kind === 'adjust' ? 'badge-warning' : 'badge-primary'
}

// 代理看到的邮箱是打码的，带上编号才分得清是哪个客户
function customerLabel(row: AgentLedgerEntry): string {
  return row.customer_id === null ? '' : `#${row.customer_id} ${row.customer_email}`.trim()
}

function formatSigned(amount: number): string {
  return `${amount < 0 ? '-' : '+'}${formatCurrency(Math.abs(amount))}`
}

async function load(): Promise<void> {
  loading.value = true
  try {
    const res = await props.fetchPage(pagination.page, pagination.page_size)
    entries.value = res.items
    pagination.total = res.total
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('agent.loadFailed')))
  } finally {
    loading.value = false
  }
}

function handlePageChange(page: number): void {
  pagination.page = page
  void load()
}

function handlePageSizeChange(pageSize: number): void {
  pagination.page_size = pageSize
  handlePageChange(1)
}

async function exportCSV(): Promise<void> {
  exporting.value = true
  try {
    const all: AgentLedgerEntry[] = []
    const pages = Math.ceil(pagination.total / EXPORT_PAGE_SIZE)
    for (let page = 1; page <= pages; page++) {
      all.push(...(await props.fetchPage(page, EXPORT_PAGE_SIZE)).items)
    }
    downloadCSV(
      `${props.exportName}.csv`,
      columns.value.map((column) => column.label),
      all.map((row) => [row.entry_date, kindLabel(row), row.amount, customerLabel(row), noteLabel(row)]),
    )
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('agent.ledger.exportFailed')))
  } finally {
    exporting.value = false
  }
}

onMounted(load)
</script>
