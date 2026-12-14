import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia } from 'pinia'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import zh from '@/i18n/locales/zh'
import MyGroupBuyView from '../MyGroupBuyView.vue'
import SubscriptionsView from '@/views/user/SubscriptionsView.vue'
import MonthCardCard from '../MonthCardCard.vue'
import MonthCardWallet from '../MonthCardWallet.vue'
import { groupBuyAPI } from '@/api/groupBuy'
import subscriptionsAPI from '@/api/subscriptions'
import type { MonthCard, ChargeAllocation } from '@/types/groupBuy'
import type { UserSubscription } from '@/types'

const mocks = vi.hoisted(() => ({ push: vi.fn(), showSuccess: vi.fn() }))
vi.mock('vue-i18n', async (importOriginal) => ({ ...await importOriginal<typeof import('vue-i18n')>(), useI18n: () => ({ locale: {value:'zh-CN'}, t: (key: string, params: Record<string, unknown> = {}) => { const message = key.split('.').reduce((obj: any, part) => obj?.[part], zh) || key; return String(message).replace(/\{(\w+)\}/g, (_, name: string) => String(params[name] ?? '')) } }) }))
vi.mock('vue-router', () => ({ useRouter: () => ({ push: mocks.push }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ cachedPublicSettings: { subscription_enabled: false, payment_enabled: true }, showError: vi.fn(), showSuccess: mocks.showSuccess }) }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: { id:1,balance: 0,username:'Tester',account_type:'personal' }, refreshUser: vi.fn().mockResolvedValue(undefined) }) }))
vi.mock('vue-draggable-plus', () => ({ VueDraggable: { props:['modelValue'], template:'<div><slot /></div>' } }))
vi.mock('@/api/groups', () => ({ userGroupsAPI: { getUserGroupRates: vi.fn().mockResolvedValue({}) } }))
vi.mock('@/api/subscriptions', () => ({ default: { getMySubscriptions: vi.fn() } }))
vi.mock('@/api/groupBuy', () => ({ groupBuyAPI: { cards: vi.fn(), orders: vi.fn(), allocations: vi.fn(), freezeCard: vi.fn(), setOrder: vi.fn().mockResolvedValue(undefined) } }))

const card: MonthCard = {
  id: 1, user_id: 1, group_id: 3, order_id: 9, code: 'CARD-1', group_name: 'OpenAI', platform: 'openai', product_name: '月卡商品', team_code: 'TEAM-1', team_id: 7,
  status: 'active', total_quota_usd: 100, total_used_usd: 1, weekly_quota_usd: 25, weekly_used_usd: 1,
  starts_at: '2099-01-01T00:00:00Z', expires_at: '2099-01-31T00:00:00Z', weekly_window_start: '2099-01-01T00:00:00Z', weekly_window_end: '2099-01-08T00:00:00Z', priority: 0,
}

describe('separate entitlement pages', () => {
  let wrapper: VueWrapper
  const global = () => ({ plugins: [createPinia()], stubs: { AppLayout: { template: '<div><slot /></div>' }, RouterLink: { props: ['to'], template: '<a :href="typeof to === \'string\' ? to : to.path"><slot /></a>' } } })
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(groupBuyAPI.cards).mockResolvedValue([card, { ...card, id: 2, code: 'SOLO-2', team_id: null, team_code: '' }])
    vi.mocked(groupBuyAPI.orders).mockResolvedValue([{ group_id: 3, items: [{ kind: 'legacy', id: 1 }, { kind: 'card', id: 1 }, { kind: 'card', id: 2 }] }])
    vi.mocked(groupBuyAPI.allocations).mockResolvedValue([])
  })
  afterEach(() => wrapper?.unmount())

  it('marks only the first currently usable card and keeps the price popup separate from selection', async () => {
    const active = { ...card, starts_at: '2025-01-01T00:00:00Z' }
    vi.mocked(groupBuyAPI.cards).mockResolvedValue([
      { ...active, status: 'frozen', remaining_seconds: 3600 },
      { ...active, id: 2, weekly_used_usd: active.weekly_quota_usd },
      { ...active, id: 3 },
    ])
    vi.mocked(groupBuyAPI.orders).mockResolvedValue([{ group_id: 3, items: [1, 2, 3].map(id => ({ kind: 'card' as const, id })) }])
    wrapper = mount(MyGroupBuyView, { global: global() })
    await flushPromises()
    expect(wrapper.findAll('.wallet-order-first')).toHaveLength(1)
    expect(wrapper.get('[data-testid="wallet-item-card:3"]').text()).toContain('优先使用')
    const price = wrapper.get('[data-testid="wallet-price-2"]')
    await price.trigger('click')
    expect(price.attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('[data-testid="month-card-face"]').attributes('data-card-id')).toBe('1')
    await wrapper.get('[data-testid="wallet-item-card:3"]').trigger('click')
    expect(price.attributes('aria-expanded')).toBe('false')
    expect(wrapper.get('[data-testid="month-card-face"]').attributes('data-card-id')).toBe('3')
  })

  it('marks the first usable card without changing the saved order, and omits the badge if none remain', async () => {
    const active = { ...card, starts_at: '2020-01-01T00:00:00Z' }
    const cards = [
      { ...active, id: 1, weekly_used_usd: active.weekly_quota_usd },
      { ...active, id: 2, total_used_usd: active.total_quota_usd },
      { ...active, id: 3, status: 'frozen' as const },
      { ...card, id: 4 },
      { ...active, id: 5 }
    ]
    vi.mocked(groupBuyAPI.cards).mockResolvedValue(cards)
    vi.mocked(groupBuyAPI.orders).mockResolvedValue([{ group_id: 3, items: cards.map(({ id }) => ({ kind: 'card', id })) }])
    wrapper = mount(MyGroupBuyView, { global: global() })
    await flushPromises()
    expect(wrapper.findAll('.wallet-order-first')).toHaveLength(1)
    expect(wrapper.get('[data-testid="wallet-item-card:5"]').text()).toContain('优先使用')
    vi.mocked(groupBuyAPI.cards).mockResolvedValue(cards.slice(0, 4))
    await wrapper.findAll('button').find(button => button.text() === zh.common.refresh)!.trigger('click')
    await flushPromises()
    expect(wrapper.find('.wallet-order-first').exists()).toBe(false)
    expect(groupBuyAPI.setOrder).not.toHaveBeenCalled()
  })

  it('shows a gift in the wallet without weekly reset or freeze controls', async () => {
    vi.mocked(groupBuyAPI.cards).mockResolvedValue([{ ...card, card_kind: 'gift', team_id: null, team_code: '', product_name: '狂蹬卡', order_id: 0, total_quota_usd: 15, weekly_quota_usd: 15, purchase_price_cny: 0, original_price_cny: 0 }])
    vi.mocked(groupBuyAPI.orders).mockResolvedValue([{ group_id: 3, items: [{ kind: 'card', id: 1 }] }])
    wrapper = mount(MyGroupBuyView, { global: global() })
    await flushPromises()
    expect(wrapper.text()).toContain('狂蹬卡')
    expect(wrapper.text()).toContain('一次性总额度，用完不重置')
    expect(wrapper.find('[data-testid="wallet-freeze"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('下次重置')
    await wrapper.get('[data-testid="wallet-details"]').trigger('click')
    expect(document.querySelector('[data-testid="wallet-details-panel"]')?.textContent).toContain('管理员赠送')
  })

  it('shows group and solo month cards and freezes them while official subscriptions are disabled', async () => {
    wrapper = mount(MyGroupBuyView, { global: global() })
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('我的月卡')
    expect(wrapper.getComponent(MonthCardWallet).props('cards')).toHaveLength(2)
    expect(wrapper.findAll('[data-testid^="wallet-select-"]')).toHaveLength(2)
    expect(wrapper.find('[href="/purchase?tab=group-buy"]').exists()).toBe(true)
    const frozen = { ...card, status: 'frozen' as const, remaining_seconds: 86400 }
    vi.mocked(groupBuyAPI.freezeCard).mockResolvedValue(frozen)
    vi.mocked(groupBuyAPI.cards).mockResolvedValue([frozen])
    await wrapper.get('[data-testid="wallet-freeze"]').trigger('click')
    await flushPromises()
    expect(groupBuyAPI.freezeCard).toHaveBeenCalledWith(1)
    expect(wrapper.text()).toContain('解冻套餐')
    expect(subscriptionsAPI.getMySubscriptions).not.toHaveBeenCalled()
  })

  it('switches from the compact control and the card body without reordering, and closes prices on a second click', async () => {
    wrapper = mount(MyGroupBuyView, { global: global() })
    await flushPromises()
    const face = () => wrapper.get('[data-testid="month-card-face"]').attributes('data-card-id')
    await wrapper.get('[data-testid="wallet-quick-switch"]').setValue('2')
    expect(face()).toBe('2')
    await wrapper.get('[data-testid="wallet-item-card:1"]').trigger('click')
    expect(face()).toBe('1')
    const price = wrapper.get('[data-testid="wallet-price-2"]')
    await price.trigger('click')
    expect(price.attributes('aria-expanded')).toBe('true')
    await price.trigger('click')
    expect(wrapper.find('[role="tooltip"]').exists()).toBe(false)
    expect(face()).toBe('1')
    expect(groupBuyAPI.setOrder).not.toHaveBeenCalled()
  })

  it('preserves subscription references when saving a card group consumption order', async () => {
    wrapper = mount(MyGroupBuyView, { global: global() })
    await flushPromises()
    expect(wrapper.text()).toContain('订阅 #1')
    await wrapper.findAll('.wallet-grip')[0].trigger('keydown', {key:'ArrowDown'})
    await flushPromises()
    expect(groupBuyAPI.setOrder).toHaveBeenCalledWith({ group_id: 3, items: [{ kind: 'card', id: 1 }, { kind: 'legacy', id: 1 }, { kind: 'card', id: 2 }] })
    expect(subscriptionsAPI.getMySubscriptions).not.toHaveBeenCalled()
  })

  it('preserves the shared billing history, including balance-only in-flight overage', async () => {
    const base = { api_key_id: 1, user_id: 1, group_id: 3, entitlement_id: 1, amount_usd: 1, weekly_window_start: null, started_at: card.starts_at, created_at: card.starts_at }
    const charges: ChargeAllocation[] = [
      { ...base, id: 1, request_id: 'mixed-call', kind: 'card' },
      { ...base, id: 2, request_id: 'mixed-call', kind: 'legacy' },
      { ...base, id: 3, request_id: 'mixed-call', kind: 'balance' },
      { ...base, id: 4, request_id: 'subscription-only-call', kind: 'legacy' },
      { ...base, id: 5, request_id: 'balance-only-overage', kind: 'balance' },
    ]
    vi.mocked(groupBuyAPI.allocations).mockResolvedValue(charges)
    wrapper = mount(MyGroupBuyView, { global: global() })
    await flushPromises()
    expect(wrapper.findAll('tbody tr')).toHaveLength(3)
    expect(wrapper.text()).toContain('mixed-call')
    expect(wrapper.text()).toContain('balance-only-overage')
    expect(wrapper.text()).toContain('已开始的调用也可能只产生余额补扣')
    expect(wrapper.findAll('tbody td')[3].text()).toBe('$3.00')
  })

  it('keeps the official subscription page and its renewal link free of month cards', async () => {
    vi.mocked(subscriptionsAPI.getMySubscriptions).mockResolvedValue([{ id: 7, group_id: 3, status: 'active', expires_at: '2099-01-01T00:00:00Z', group: { name: '官方套餐', platform: 'openai' } } as UserSubscription])
    wrapper = mount(SubscriptionsView, { global: global() })
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('我的订阅')
    expect(wrapper.text()).toContain('官方套餐')
    expect(wrapper.findComponent(MonthCardCard).exists()).toBe(false)
    expect(groupBuyAPI.cards).not.toHaveBeenCalled()
    const renew = wrapper.findAll('button').find(button => button.text() === '续费')!
    await renew.trigger('click')
    expect(mocks.push).toHaveBeenCalledWith({ path: '/purchase', query: { tab: 'subscription', group: '3' } })
  })
})
