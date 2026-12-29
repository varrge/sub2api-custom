import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import AgentPlanTable from '../AgentPlanTable.vue'

const { listPlans } = vi.hoisted(() => ({ listPlans: vi.fn() }))

vi.mock('@/api/agent', () => ({ listPlans }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: vi.fn() }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string) => key }),
}))

const DataTableStub = {
  props: ['columns', 'data', 'rowKey'],
  methods: {
    resolveKey(key: string | ((row: Record<string, unknown>) => string), row: Record<string, unknown>) {
      return typeof key === 'function' ? key(row) : row[key]
    },
  },
  template: '<div><div v-for="row in data" :key="resolveKey(rowKey, row)" :data-row-key="resolveKey(rowKey, row)" class="row"><div v-for="c in columns" :key="c.key" :data-col="c.key"><slot :name="`cell-${c.key}`" :row="row" /></div></div></div>',
}

async function mountTable() {
  const wrapper = mount(AgentPlanTable, { global: { stubs: { DataTable: DataTableStub } } })
  await flushPromises()
  return wrapper
}

describe('AgentPlanTable', () => {
  beforeEach(() => vi.clearAllMocks())

  it('按套餐标价的币种显示进货价和每份赚的钱', async () => {
    const plan = { plan_type: 'subscription', name: 'Pro', group_name: 'G', validity_days: 1, validity_unit: 'month' }
    listPlans.mockResolvedValue([
      { ...plan, plan_id: 1, price: 30, currency: 'CNY', cost_rate: 0.8 },
      { ...plan, plan_id: 2, price: 9.9, currency: '', cost_rate: 0.5 },
    ])
    const cells = (await mountTable()).findAll('.row').map((row) => ['price', 'cost', 'earn'].map((col) => row.get(`[data-col="${col}"]`).text()))
    expect(cells).toEqual([
      ['¥30.00 / payment.perMonth', '¥24.00', '¥6.00'],
      ['$9.90 / payment.perMonth', '$4.95', '$4.95'],
    ])
  })

  it('同 ID 的订阅套餐和月卡使用不同的行键', async () => {
    const plan = { plan_id: 7, group_name: 'G', price: 30, currency: 'CNY', cost_rate: 0.8 }
    listPlans.mockResolvedValue([
      { ...plan, plan_type: 'subscription', name: 'Pro', validity_days: 1, validity_unit: 'month' },
      { ...plan, plan_type: 'month_card', name: 'Plus', validity_days: 30, validity_unit: 'day' },
    ])
    const rows = (await mountTable()).findAll('.row')
    expect(rows.map(row => row.attributes('data-row-key'))).toEqual(['subscription:7', 'month_card:7'])
    expect(rows[1].get('[data-col="price"]').text()).toBe('¥30.00 / 30payment.days')
  })

  it('主站没有在售套餐时不显示', async () => {
    listPlans.mockResolvedValue([])
    expect((await mountTable()).find('.card').exists()).toBe(false)
  })
})
