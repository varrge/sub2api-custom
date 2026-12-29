import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

import type { AgentLedgerEntry } from '@/api/agent'
import AgentLedgerTable from '../AgentLedgerTable.vue'

vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: vi.fn() }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string, params?: { id?: number }) => (params?.id ? `${key}:${params.id}` : key) }),
}))

const DataTableStub = {
  props: ['columns', 'data'],
  template: '<div><div v-for="row in data" :key="row.id" class="row"><div v-for="c in columns" :key="c.key" :data-col="c.key"><slot :name="`cell-${c.key}`" :row="row" /></div></div></div>',
}

const entry = (id: number, fields: Partial<AgentLedgerEntry>): AgentLedgerEntry => ({
  id, kind: 'margin', amount: 1, entry_date: '2026-01-01', customer_id: 1, customer_email: 'a', order_id: null, note: '', created_at: '', ...fields,
})

describe('AgentLedgerTable', () => {
  it('区分按量差价、套餐差价和退款冲回，套餐带上订单号', async () => {
    const items = [
      entry(1, {}),
      entry(2, { order_id: 77 }),
      entry(3, { order_id: 77, amount: -1 }),
      entry(4, { kind: 'payout_offline', amount: -1, customer_id: null, note: '已转账' }),
    ]
    const wrapper = mount(AgentLedgerTable, {
      props: { fetchPage: vi.fn().mockResolvedValue({ items, total: 4, page: 1, page_size: 20, pages: 1 }), exportName: 'x' },
      global: { stubs: { DataTable: DataTableStub, Pagination: true } },
    })
    await flushPromises()
    expect(wrapper.findAll('.row').map((row) => [row.get('[data-col="kind"]').text(), row.get('[data-col="note"]').text()])).toEqual([
      ['agent.ledger.kinds.margin', '-'],
      ['agent.ledger.kinds.plan', 'agent.ledger.planOrder:77'],
      ['agent.ledger.kinds.reversal', 'agent.ledger.planOrder:77'],
      ['agent.ledger.kinds.payout_offline', '已转账'],
    ])
  })
})
