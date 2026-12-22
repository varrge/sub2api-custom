import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import Pagination from '@/components/common/Pagination.vue'
import AdminGroupBuyView from '../AdminGroupBuyView.vue'
import AdminEntitlementsPanel from '../AdminEntitlementsPanel.vue'
import { adminGroupBuyAPI } from '@/api/groupBuy'
import zh from '@/i18n/locales/zh'

vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('@/components/common/BaseDialog.vue', () => ({ default: { props: ['show', 'title'], template: '<section v-if="show" role="dialog"><h2>{{ title }}</h2><slot /><slot name="footer" /></section>' } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn(), showError: vi.fn() }) }))
vi.mock('@/api/admin', () => ({ default: { groups: { getAll: vi.fn().mockResolvedValue([]) } } }))
vi.mock('vue-i18n', async () => ({ ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'), useI18n: () => ({ t: (key: string, params: Record<string, unknown> = {}) => {
  const message = key.split('.').reduce((obj: any, part) => obj?.[part], zh) || key
  return String(message).replace(/\{(\w+)\}/g, (_, name: string) => String(params[name] ?? ''))
} }) }))
vi.mock('@/api/groupBuy', () => ({ adminGroupBuyAPI: { products: vi.fn().mockResolvedValue([]), saveProduct: vi.fn().mockResolvedValue(undefined), entitlementTeams: vi.fn(), entitlementTeamCards: vi.fn(), team: vi.fn(), cancelTeam: vi.fn(), freezePolicy: vi.fn().mockResolvedValue({ enabled: false }), setFreezePolicy: vi.fn().mockResolvedValue(undefined) }, groupBuyAPI: {} }))
vi.mock('@/api/monthCardRules', () => ({ monthCardRulesAPI: { admin: vi.fn(), save: vi.fn(), publish: vi.fn(), get: vi.fn(), read: vi.fn() } }))
const team = { id: 1, code: 'TEAM-TO-CANCEL', product_id: 1, product: { id: 1, name: '98月卡', max_members: 10 }, member_count: 2, current_quota_usd: 400, status: 'recruiting', closes_at: '2099-01-01T00:00:00Z' }
const button = (view: ReturnType<typeof mount>, text: string) => view.findAll('button').find(b => b.text() === text)!

describe('admin freeze policy in Beijing time', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(adminGroupBuyAPI.freezePolicy).mockResolvedValue({
      enabled: true,
      starts_at: '2026-12-31T23:30:45Z',
      ends_at: '2027-01-02T07:30:45+08:00'
    })
  })

  async function openPolicy() {
    const view = mount(AdminGroupBuyView, { global: { stubs: { RouterLink: true } } })
    await flushPromises()
    expect(view.find('input[type="datetime-local"]').exists()).toBe(false)
    await view.get('[data-testid="freeze-policy-toggle"]').trigger('click')
    return view
  }

  it('retries a failed freeze policy independently while browsing team records', async () => {
    vi.mocked(adminGroupBuyAPI.freezePolicy).mockRejectedValueOnce(new Error('offline'))
    vi.mocked(adminGroupBuyAPI.entitlementTeams).mockResolvedValueOnce({ items: [team], total: 1 } as any)
    const view = mount(AdminGroupBuyView, { global: { stubs: { RouterLink: true } } })
    await flushPromises()
    await button(view, '拼团记录').trigger('click')
    await flushPromises()
    expect(view.get('[data-testid="freeze-policy-toggle"]').attributes('disabled')).toBeDefined()
    await view.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(view.find('[role="alert"]').exists()).toBe(false)
    expect(view.get('[data-testid="freeze-policy-toggle"]').attributes('disabled')).toBeUndefined()
    expect(adminGroupBuyAPI.entitlementTeams).toHaveBeenCalledTimes(1)
    expect(view.get('tbody').text()).toContain(team.code)
    view.unmount()
  })

  it('shows the actual freeze window, including its start and end boundaries', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-31T23:30:44Z'))
    const view = mount(AdminGroupBuyView, { global: { stubs: { RouterLink: true } } })
    try {
      await flushPromises()
      const toggle = view.get('[data-testid="freeze-policy-toggle"]')
      expect(toggle.text()).toContain('待开始')
      await vi.advanceTimersByTimeAsync(1000)
      expect(toggle.text()).toContain('已开启')
      vi.setSystemTime(new Date('2027-01-02T07:30:44+08:00'))
      await vi.advanceTimersByTimeAsync(1000)
      expect(toggle.text()).toContain('已结束')
    } finally {
      view.unmount()
      vi.useRealTimers()
    }
  })

  it('discards unsaved settings and rejects a reversed window inside the dialog', async () => {
    const view = await openPolicy()
    await view.get('input[type="checkbox"]').setValue(false)
    await button(view, '取消').trigger('click')
    await view.get('[data-testid="freeze-policy-toggle"]').trigger('click')
    expect(view.get<HTMLInputElement>('input[type="checkbox"]').element.checked).toBe(true)
    await view.get('input[type="datetime-local"]').setValue('2027-12-01T02:30')
    await button(view, zh.groupBuy.saveFreezePolicy).trigger('click')
    expect(view.get('[role="alert"]').text()).toBe(zh.groupBuy.freezeInvalidRange)
    expect(adminGroupBuyAPI.setFreezePolicy).not.toHaveBeenCalled()
    view.unmount()
  })

  it('loads and saves Beijing values without shifting the instant or dropping seconds', async () => {
    const view = await openPolicy()
    const inputs = view.findAll<HTMLInputElement>('input[type="datetime-local"]')
    expect(inputs.map(input => input.element.value)).toEqual(['2027-01-01T07:30:45.000', '2027-01-02T07:30:45.000'])
    expect(inputs.every(input => input.element.validity.valid)).toBe(true)
    await button(view, zh.groupBuy.saveFreezePolicy).trigger('click')
    await flushPromises()
    expect(adminGroupBuyAPI.setFreezePolicy).toHaveBeenCalledWith({
      enabled: true,
      starts_at: '2027-01-01T07:30:45+08:00',
      ends_at: '2027-01-02T07:30:45+08:00'
    })
    view.unmount()
  })

  it('saves edited Beijing times through a host DST gap and allows empty boundaries', async () => {
    const view = await openPolicy()
    const inputs = view.findAll('input[type="datetime-local"]')
    await inputs[0].setValue('2027-03-14T02:30:15')
    await inputs[1].setValue('2027-03-15T02:30:45')
    await button(view, zh.groupBuy.saveFreezePolicy).trigger('click')
    await flushPromises()
    expect(adminGroupBuyAPI.setFreezePolicy).toHaveBeenLastCalledWith({
      enabled: true,
      starts_at: '2027-03-14T02:30:15+08:00',
      ends_at: '2027-03-15T02:30:45+08:00'
    })
    expect(view.find('[role="dialog"]').exists()).toBe(false)
    await view.get('[data-testid="freeze-policy-toggle"]').trigger('click')
    for (const input of view.findAll('input[type="datetime-local"]')) await input.setValue('')
    await button(view, zh.groupBuy.saveFreezePolicy).trigger('click')
    await flushPromises()
    expect(adminGroupBuyAPI.setFreezePolicy).toHaveBeenLastCalledWith({ enabled: true, starts_at: null, ends_at: null })
    view.unmount()
  })

  it.each([0, 1])('rejects malformed nonempty boundary %i and allows correction', async index => {
    const view = await openPolicy()
    const input = view.findAll<HTMLInputElement>('input[type="datetime-local"]')[index]
    input.element.type = 'text'
    await input.setValue('2027-02-30T12:00')
    await button(view, zh.groupBuy.saveFreezePolicy).trigger('click')
    await flushPromises()
    expect(adminGroupBuyAPI.setFreezePolicy).not.toHaveBeenCalled()
    expect(view.get('[role="alert"]').text()).toBe(zh.groupBuy.freezePolicyFailed)
    expect(button(view, zh.groupBuy.saveFreezePolicy).attributes('disabled')).toBeUndefined()
    await input.setValue(index === 0 ? '2027-01-01T07:30' : '2027-01-02T07:30')
    await button(view, zh.groupBuy.saveFreezePolicy).trigger('click')
    await flushPromises()
    expect(adminGroupBuyAPI.setFreezePolicy).toHaveBeenCalledTimes(1)
    expect(view.find('[role="alert"]').exists()).toBe(false)
    view.unmount()
  })
})

describe('admin recruitment cancellation', () => {
  it('confirms the specific team and replaces its state without offering another cancellation', async () => {
    vi.mocked(adminGroupBuyAPI.entitlementTeams)
      .mockResolvedValueOnce({ items: [team], total: 1 } as any)
      .mockResolvedValueOnce({ items: [{ ...team, status: 'cancelled' }], total: 1 } as any)
    vi.mocked(adminGroupBuyAPI.cancelTeam).mockResolvedValue({ ...team, status: 'cancelled' } as any)
    const view = mount(AdminGroupBuyView, { global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } } })
    await flushPromises()
    await button(view, '拼团记录').trigger('click')
    await flushPromises()
    await button(view, '取消招募').trigger('click')
    const dialog = view.get('[role="dialog"]')
    expect(dialog.text()).toContain('TEAM-TO-CANCEL')
    expect(dialog.text()).toContain('已购月卡和已获得额度保留，不自动退款')
    expect(adminGroupBuyAPI.cancelTeam).not.toHaveBeenCalled()
    await dialog.findAll('button').find(b => b.text() === '取消招募')!.trigger('click')
    await flushPromises()
    expect(adminGroupBuyAPI.cancelTeam).toHaveBeenCalledWith('TEAM-TO-CANCEL')
    expect(view.find('[role="dialog"]').exists()).toBe(false)
    expect(view.get('tbody').text()).toContain('已取消招募')
    expect(button(view, '取消招募')).toBeUndefined()
    view.unmount()
  })

  it.each(['成员权益', '取消招募', '招募中'])('ignores a late team detail response after clicking %s', async action => {
    const detail = { ...team, product: { ...team.product, tiers: [] }, cards: [] } as Awaited<ReturnType<typeof adminGroupBuyAPI.team>>
    let resolveDetail!: (value: typeof detail) => void
    vi.mocked(adminGroupBuyAPI.team).mockReturnValueOnce(new Promise(resolve => { resolveDetail = resolve }))
    vi.mocked(adminGroupBuyAPI.entitlementTeams).mockResolvedValue({ items: [team], total: 1 } as any)
    vi.mocked(adminGroupBuyAPI.entitlementTeamCards).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20, pages: 0 })
    const view = mount(AdminGroupBuyView, { global: { stubs: { RouterLink: true } } })
    try {
      await flushPromises()
      await button(view, '拼团记录').trigger('click')
      await flushPromises()
      await button(view, '查看详情').trigger('click')
      await button(view, action).trigger('click')
      await flushPromises()
      expect(vi.mocked(adminGroupBuyAPI.team).mock.calls.at(-1)?.[1]?.aborted).toBe(true)
      resolveDetail(detail)
      await flushPromises()
      expect(view.findAll('[role="dialog"]')).toHaveLength(action === '招募中' ? 0 : 1)
      expect(view.text()).not.toContain(zh.groupBuy.frozenRules)
    } finally {
      view.unmount()
    }
  })
})

it('filters and pages all teams on the server and opens the selected team’s member list', async () => {
  vi.useFakeTimers()
  const records = vi.mocked(adminGroupBuyAPI.entitlementTeams)
  records.mockResolvedValue({ items: [team], total: 231, page: 1, page_size: 20, pages: 12 } as any)
  vi.mocked(adminGroupBuyAPI.entitlementTeamCards).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20, pages: 0 })
  const view = mount(AdminGroupBuyView, { global: { stubs: { RouterLink: true, Pagination: true } } })
  try {
    await flushPromises()
    await button(view, '拼团记录').trigger('click')
    await flushPromises()
    expect(view.getComponent(Pagination).props('total')).toBe(231)
    view.getComponent(Pagination).vm.$emit('update:page', 3)
    await flushPromises()
    const previous = records.mock.calls.at(-1)!
    expect(previous[0].page).toBe(3)
    await button(view, '招募中').trigger('click')
    await view.get('input[type="search"]').setValue('  TEAM-TO  ')
    await vi.advanceTimersByTimeAsync(260)
    expect(previous[1]?.aborted).toBe(true)
    expect(records.mock.calls.at(-1)![0]).toMatchObject({ team_status: 'recruiting', validity: 'all', page: 1, search: 'TEAM-TO' })
    const requests = records.mock.calls.length
    await button(view, '成员权益').trigger('click')
    await flushPromises()
    expect(adminGroupBuyAPI.entitlementTeamCards).toHaveBeenCalledWith(team.code, expect.objectContaining({ validity: 'all' }), expect.any(AbortSignal))
    expect(records).toHaveBeenCalledTimes(requests)
    view.getComponent(AdminEntitlementsPanel).vm.$emit('close')
    await flushPromises()
    expect(view.get<HTMLInputElement>('input[type="search"]').element.value).toBe('  TEAM-TO  ')
    expect(button(view, '招募中').attributes('aria-pressed')).toBe('true')
  } finally {
    view.unmount()
    vi.useRealTimers()
  }
})

it('saves a Beijing-time sales window and restrictions without altering the quota', async () => {
  vi.mocked(adminGroupBuyAPI.products).mockResolvedValueOnce([{
    ...team.product, group_id: 1, name: '圣诞雪橇卡', group_name: 'test', platform: 'openai', description: '',
    price_cny: 88, base_quota_usd: 465.64, max_members: 3, tiers: [{ members: 3, quota_usd: 475.64 }], recruitment_hours: 72, for_sale: true, sort_order: 0
  }])
  const view = mount(AdminGroupBuyView, { global: { stubs: { RouterLink: true } } })
  await flushPromises()
  await view.get('tbody button').trigger('click')
  await view.get('[data-testid="sale-start"]').setValue('2026-12-24T00:00')
  await view.get('[data-testid="sale-end"]').setValue('2026-12-23T00:00')
  await view.get('#group-buy-product-form').trigger('submit')
  expect(adminGroupBuyAPI.saveProduct).not.toHaveBeenCalled()
  await view.get('[data-testid="sale-end"]').setValue('2026-12-27T00:00')
  await view.get('[data-testid="block-join"]').setValue(true)
  await view.get('[data-testid="disable-coupons"]').setValue(true)
  await view.get('#group-buy-product-form').trigger('submit')
  await flushPromises()
  expect(adminGroupBuyAPI.saveProduct).toHaveBeenCalledWith(expect.objectContaining({
    sale_starts_at: '2026-12-24T00:00:00+08:00', sale_ends_at: '2026-12-27T00:00:00+08:00',
    disable_coupons: true, block_join_after_sale: true, base_quota_usd: 465.64
  }))
  view.unmount()
})
