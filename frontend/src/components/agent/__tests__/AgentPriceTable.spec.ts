import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import AgentPriceTable from '../AgentPriceTable.vue'

const { listPrices, setMarkup, showError } = vi.hoisted(() => ({
  listPrices: vi.fn(),
  setMarkup: vi.fn(),
  showError: vi.fn(),
}))

vi.mock('@/api/agent', () => ({ listPrices, setMarkup }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess: vi.fn() }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string, params?: Record<string, unknown>) => (params?.group ? `${key}:${params.group}` : key) }),
}))

const DataTableStub = {
  props: ['columns', 'data'],
  template: '<div><div v-for="row in data" :key="row.group_id" class="row"><div v-for="c in columns" :key="c.key" :data-col="c.key"><slot :name="`cell-${c.key}`" :row="row" /></div></div></div>',
}

async function mountTable(disabled = false) {
  const wrapper = mount(AgentPriceTable, {
    props: { markup: 1.2, disabled },
    global: { stubs: { DataTable: DataTableStub } },
  })
  await flushPromises()
  return wrapper
}

describe('AgentPriceTable', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setMarkup.mockResolvedValue(undefined)
    listPrices.mockResolvedValue([
      { group_id: 1, name: 'A', platform: 'openai', rate_multiplier: 0.5, cost_rate: 0.8, markup: 1.2, custom_markup: null },
      { group_id: 2, name: 'B', platform: 'openai', rate_multiplier: 1, cost_rate: 0.8, markup: 1.6, custom_markup: 1.6 },
    ])
  })

  it('按倍率算出客户售价和每消费 $1 赚的钱', async () => {
    const cells = (await mountTable()).findAll('.row').map((row) => ({
      sale: row.get('[data-col="sale"]').text(),
      cost: row.get('[data-col="cost"]').text(),
      earn: row.get('[data-col="earn"]').text(),
    }))
    expect(cells).toEqual([
      { sale: '0.6x', cost: '0.4x', earn: '$0.33' },
      { sale: '1.6x', cost: '0.8x', earn: '$0.50' },
    ])
  })

  it('改默认倍率、改分组倍率、恢复默认分别提交正确的参数', async () => {
    const wrapper = await mountTable()
    const [defaultForm, groupForm] = wrapper.findAll('form')

    await defaultForm.get('input').setValue('1.35')
    await defaultForm.trigger('submit')
    await flushPromises()
    expect(setMarkup).toHaveBeenLastCalledWith(null, 1.35)
    expect(wrapper.emitted('saved')).toHaveLength(1)

    await groupForm.get('input').setValue('2')
    await groupForm.trigger('submit')
    await flushPromises()
    expect(setMarkup).toHaveBeenLastCalledWith(1, 2)
    expect(wrapper.emitted('saved')).toHaveLength(1)

    const resets = wrapper.findAll('button').filter((b) => b.text() === 'agent.useDefault')
    expect(resets).toHaveLength(1)
    await resets[0].trigger('click')
    await flushPromises()
    expect(setMarkup).toHaveBeenLastCalledWith(2, null)
  })

  it('保存失败时提示错误，停用的代理不能修改', async () => {
    const wrapper = await mountTable()
    setMarkup.mockRejectedValue(new Error('x'))
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(showError).toHaveBeenCalledOnce()
    expect(wrapper.emitted('saved')).toBeUndefined()

    const inputs = (await mountTable(true)).findAll('input')
    expect(inputs.every((input) => input.attributes('disabled') !== undefined)).toBe(true)
  })
})
