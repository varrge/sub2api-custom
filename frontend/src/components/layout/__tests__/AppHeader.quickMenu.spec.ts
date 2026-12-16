import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'

import AppHeader from '../AppHeader.vue'
import { getActivityLeaderboardConfig } from '@/api/activityLeaderboard'

const state = vi.hoisted(() => ({
  routePath: '/dashboard',
  routeName: 'Dashboard',
  routeMeta: {} as Record<string, string>,
  isAdmin: false,
  accountType: 'personal' as 'personal' | 'enterprise',
  imageGenerationEnabled: true,
  modelPlazaEnabled: true,
  supportTicketsEnabled: true,
  paymentEnabled: true,
  userUnread: 7,
  adminUnread: 3,
  balance: 42.5 as number | undefined,
  frozenBalance: 7.5,
  userRefreshStatus: 'success' as 'idle' | 'loading' | 'success' | 'error',
  settings: {
    top_quick_menu_items: [] as string[],
    custom_menu_items: [],
    subscription_enabled: true,
    voting_enabled: false,
    payment_balance_disabled: false,
  },
}))

vi.mock('@/api/activityLeaderboard', () => ({
  getActivityLeaderboard: vi.fn(),
  getActivityLeaderboardConfig: vi.fn(() => Promise.resolve({
    enabled: true,
    title: '中秋国庆双节消费榜',
    subtitle: '月满算力，双节开工！',
    reward_description: '前三名获得活动奖励，具体奖励另行公布。',
    starts_at: '2026-09-25T00:00:00+08:00',
    ends_at: '2026-10-08T00:00:00+08:00',
    demo_expires_at: null,
    campaign_id: 'double-festival-2026',
    status: 'active',
  })),
}))

const routerPush = vi.hoisted(() => vi.fn())

vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({
  user: { id: 1 },
  get isAdmin() { return state.isAdmin },
}) }))
vi.mock('@/api/admin/activityLeaderboard', () => ({ getAdminActivityLeaderboard: vi.fn(), exportActivityLeaderboard: vi.fn() }))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: routerPush }),
  useRoute: () => ({
    get path() { return state.routePath },
    get name() { return state.routeName },
    params: {},
    get meta() { return state.routeMeta },
  }),
}))

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key, locale: { value: 'zh' } }),
}))

vi.mock('@/stores', () => ({
  useAppStore: () => ({
    contactInfo: '',
    docUrl: '',
    cachedPublicSettings: state.settings,
    toggleMobileSidebar: vi.fn(),
  }),
  useAuthStore: () => ({
    user: {
      id: 1,
      email: 'user@example.com',
      account_type: state.accountType,
      role: state.isAdmin ? 'admin' : 'user',
      balance: state.balance,
      frozen_balance: state.frozenBalance,
    },
    get userRefreshStatus() { return state.userRefreshStatus },
    get isAdmin() { return state.isAdmin },
    isSimpleMode: false,
    logout: vi.fn(),
  }),
  useOnboardingStore: () => ({ replay: vi.fn() }),
}))

vi.mock('@/stores/adminSettings', () => ({
  useAdminSettingsStore: () => ({ customMenuItems: [] }),
}))

vi.mock('@/stores/supportTickets', () => ({
  useSupportTicketStore: () => ({
    get userUnreadCount() { return state.userUnread },
    get adminUnreadCount() { return state.adminUnread },
  }),
}))

vi.mock('@/utils/featureFlags', async (importOriginal) => ({
  ...await importOriginal<typeof import('@/utils/featureFlags')>(),
  isFeatureFlagEnabled: (flag: { key: string }) => {
    switch (flag.key) {
      case 'subscription_enabled': return state.settings.subscription_enabled
      case 'voting_enabled': return state.settings.voting_enabled
      case 'image_generation_enabled': return state.imageGenerationEnabled
      case 'model_plaza_enabled': return state.modelPlazaEnabled
      case 'payment_enabled': return state.paymentEnabled
      case 'support_ticket_enabled': return state.supportTicketsEnabled
      default: return false
    }
  },
}))

const RouterLinkStub = defineComponent({
  props: ['to'],
  setup(props, { attrs, slots }) {
    return () => h('a', { ...attrs, 'data-to': JSON.stringify(props.to) }, slots.default?.())
  },
})

let wrapper: VueWrapper | undefined

function mountHeader() {
  wrapper = mount(AppHeader, {
    global: {
      stubs: {
        RouterLink: RouterLinkStub,
        AnnouncementBell: true,
        VotingPopover: { template: '<button data-testid="header-voting" aria-haspopup="dialog" />' },
        LocaleSwitcher: true,
        SubscriptionProgressMini: true,
        SharedCreditMini: true,
        Icon: { template: '<i />' },
      },
    },
  })
  return wrapper
}

describe('AppHeader top quick menu', () => {
  beforeEach(() => {
    state.routePath = '/dashboard'
    state.routeName = 'Dashboard'
    state.routeMeta = {}
    state.settings.subscription_enabled = true
    state.settings.voting_enabled = false
    state.settings.payment_balance_disabled = false
    state.isAdmin = false
    state.accountType = 'personal'
    state.imageGenerationEnabled = true
    state.modelPlazaEnabled = true
    state.supportTicketsEnabled = true
    state.paymentEnabled = true
    state.balance = 42.5
    state.frozenBalance = 7.5
    state.userRefreshStatus = 'success'
    state.settings.top_quick_menu_items = []
    routerPush.mockReset()
    vi.mocked(getActivityLeaderboardConfig).mockClear()
    localStorage.clear()
    document.documentElement.classList.remove('dark')
  })

  afterEach(() => {
    wrapper?.unmount()
    vi.unstubAllGlobals()
    document.documentElement.classList.remove('dark')
  })

  it('places the leaderboard directly between theme and balance', async () => {
    const view = mountHeader()
    await flushPromises()
    const ids = view.findAll('[data-testid]').map((node) => node.attributes('data-testid'))
    const theme = ids.indexOf('header-theme-toggle')
    expect(ids.slice(theme, theme + 3)).toEqual(['header-theme-toggle', 'header-activity-leaderboard', 'header-balance'])
  })

  it('places voting immediately before the visible leaderboard', async () => {
    state.settings.voting_enabled = true
    const view = mountHeader()
    await flushPromises()
    const ids = view.findAll('[data-testid]').map(node => node.attributes('data-testid'))
    const at = ids.indexOf('header-voting')
    expect(at).toBeGreaterThan(0)
    expect(ids[at + 1]).toBe('header-activity-leaderboard')
    expect(view.get('[data-testid="header-voting"]').element.tagName).toBe('BUTTON')
  })

  it('keeps voting in the leaderboard slot when the leaderboard is hidden', async () => {
    state.settings.voting_enabled = true
    state.accountType = 'enterprise'
    const view = mountHeader()
    await flushPromises()
    const ids = view.findAll('[data-testid]').map(node => node.attributes('data-testid'))
    const at = ids.indexOf('header-theme-toggle')
    expect(ids.slice(at, at + 3)).toEqual(['header-theme-toggle', 'header-voting', 'header-balance'])
  })

  it('hides the voting entry when disabled', () => {
    expect(mountHeader().find('[data-testid="header-voting"]').exists()).toBe(false)
  })

  it('does not mount or request the activity leaderboard for enterprise accounts', async () => {
    state.accountType = 'enterprise'
    const view = mountHeader()
    await flushPromises()
    expect(view.find('[data-testid="header-activity-leaderboard"]').exists()).toBe(false)
    expect(view.find('subscription-progress-mini-stub').exists()).toBe(false)
    expect(getActivityLeaderboardConfig).not.toHaveBeenCalled()
  })

  it('uses the recharge-only purchase heading for enterprise users even when subscriptions are enabled', () => {
    state.accountType = 'enterprise'
    state.routePath = '/purchase'
    state.routeName = 'PurchaseSubscription'
    state.routeMeta = { titleKey: 'payment.title', descriptionKey: 'payment.description' }
    const view = mountHeader()
    expect(view.text()).toContain('nav.recharge')
    expect(view.text()).toContain('purchase.rechargeDescription')
    expect(view.text()).not.toContain('payment.description')
  })

  it.each([
    [false, false, 'nav.recharge', 'purchase.rechargeDescription'],
    [true, true, 'nav.subscribe', 'purchase.subscriptionDescription'],
  ])('renders the purchase heading for subscription=%s and balanceDisabled=%s', (subscription, balanceDisabled, title, description) => {
    state.routePath = '/purchase'
    state.routeName = 'PurchaseSubscription'
    state.routeMeta = { titleKey: 'payment.title', descriptionKey: 'payment.description' }
    state.settings.subscription_enabled = subscription
    state.settings.payment_balance_disabled = balanceDisabled
    const view = mountHeader()
    expect(view.text()).toContain(title)
    expect(view.text()).toContain(description)
    expect(view.find('subscription-progress-mini-stub').exists()).toBe(subscription)
  })

  it('renders configured items in order and moves model plaza out of its legacy slot', () => {
    state.settings.top_quick_menu_items = ['model_plaza', 'support_tickets', 'api_keys']
    const view = mountHeader()

    expect(view.find('[data-testid="model-plaza-legacy-entry"]').exists()).toBe(false)
    expect(
      view.findAll('[data-testid^="top-quick-menu-"]').map((node) => node.attributes('data-testid')),
    ).toEqual([
      'top-quick-menu-dashboard',
      'top-quick-menu-model_plaza',
      'top-quick-menu-support_tickets',
      'top-quick-menu-api_keys',
    ])
    expect(view.get('[data-testid="top-quick-menu-support_tickets"]').text()).toContain('7')
  })

  it('keeps all shortcuts in one horizontal scroller, including the mobile model plaza entry', () => {
    state.settings.top_quick_menu_items = ['image_generation', 'api_keys', 'model_plaza']
    const view = mountHeader()
    const menu = view.get('[data-testid="top-quick-menu"]')
    const scroll = menu.get('.overflow-x-auto')

    expect(scroll.findAll('a').map(link => link.attributes('data-to'))).toEqual([
      '"/dashboard"',
      '"/image-generation"',
      '"/keys"',
      '{"path":"/model-plaza","query":{"embedded":"1"}}',
    ])
    expect(view.find('[data-testid="model-plaza-mobile-entry"]').exists()).toBe(false)
  })

  it('offers scroll controls only when the links exceed the available width', async () => {
    const sizes = new Map<Element, (width: number) => void>()
    vi.stubGlobal('ResizeObserver', class {
      constructor(private callback: ResizeObserverCallback) {}
      observe(target: Element) {
        sizes.set(target, width => this.callback(
          [{ target, contentRect: { width } } as ResizeObserverEntry],
          this as unknown as ResizeObserver,
        ))
      }
      disconnect() {}
    })
    state.settings.top_quick_menu_items = ['image_generation', 'api_keys', 'model_plaza']
    const menu = mountHeader().get('[data-testid="top-quick-menu"]')
    await flushPromises()
    const scroll = menu.get('.overflow-x-auto').element
    const resize = sizes.get(menu.get('.quick-menu-pill').element)!
    const scrollBy = vi.fn()
    Object.defineProperties(scroll, {
      clientWidth: { value: 180 },
      scrollWidth: { value: 340 },
      scrollBy: { value: scrollBy },
    })
    sizes.get(scroll.firstElementChild!)!(340)
    resize(230)
    await flushPromises()

    const [left, right] = menu.findAll('button')
    expect(left.element.disabled).toBe(true)
    await right.trigger('click')
    expect(scrollBy.mock.calls[0][0].left).toBeGreaterThan(0)
    scroll.scrollLeft = 160
    await menu.get('.overflow-x-auto').trigger('scroll')
    expect(right.element.disabled).toBe(true)
    await left.trigger('click')
    expect(scrollBy.mock.calls[1][0].left).toBeLessThan(0)

    resize(340)
    await flushPromises()
    expect(menu.findAll('button')).toHaveLength(0)
  })

  it('uses admin routes and highlights ticket child pages', () => {
    state.isAdmin = true
    state.routePath = '/admin/tickets/42'
    state.settings.top_quick_menu_items = ['support_tickets', 'usage']
    const view = mountHeader()

    const dashboard = view.get('[data-testid="top-quick-menu-dashboard"]')
    const tickets = view.get('[data-testid="top-quick-menu-support_tickets"]')
    const usage = view.get('[data-testid="top-quick-menu-usage"]')
    expect(dashboard.attributes('data-to')).toBe('"/admin/dashboard"')
    expect(tickets.attributes('data-to')).toBe('"/admin/tickets"')
    expect(tickets.attributes('aria-current')).toBe('page')
    expect(tickets.text()).toContain('3')
    expect(usage.attributes('data-to')).toBe('"/admin/usage"')
  })

  it('hides disabled configured features and retains the legacy model plaza entry when unselected', () => {
    state.supportTicketsEnabled = false
    state.settings.top_quick_menu_items = ['support_tickets', 'api_keys']
    const view = mountHeader()

    expect(view.find('[data-testid="top-quick-menu-support_tickets"]').exists()).toBe(false)
    expect(view.find('[data-testid="top-quick-menu-api_keys"]').exists()).toBe(true)
    expect(view.find('[data-testid="model-plaza-legacy-entry"]').exists()).toBe(true)
  })

  it('hides image generation from the quick menu when the feature is disabled', () => {
    state.imageGenerationEnabled = false
    state.settings.top_quick_menu_items = ['image_generation', 'api_keys']
    const view = mountHeader()

    expect(view.find('[data-testid="top-quick-menu-image_generation"]').exists()).toBe(false)
    expect(view.find('[data-testid="top-quick-menu-api_keys"]').exists()).toBe(true)
  })

  it.each([
    ['/docs/image-generation', 'ImageGeneration', 'image_generation'],
    ['/docs/batch-image', 'BatchImageGuide', 'batch_image'],
  ])('highlights %s through its legacy alias', (path, routeName, itemID) => {
    state.routePath = path
    state.routeName = routeName
    state.settings.top_quick_menu_items = ['image_generation', 'batch_image']
    const view = mountHeader()

    expect(view.get(`[data-testid="top-quick-menu-${itemID}"]`).attributes('aria-current')).toBe('page')
  })

  it('ends the header actions with announcement, theme, leaderboard, and available balance', async () => {
    const view = mountHeader()

    await flushPromises()
    expect(
      view.findAll('[data-testid^="header-"]').slice(0, 4).map((node) => node.attributes('data-testid')),
    ).toEqual(['header-announcement', 'header-theme-toggle', 'header-activity-leaderboard', 'header-balance'])
    expect(view.get('[data-testid="header-balance"]').classes()).not.toContain('hidden')
    expect(view.get('[data-testid="header-balance"]').text()).toContain('$42.50')

    await view.get('[data-testid="header-balance"]').trigger('click')
    expect(routerPush).toHaveBeenCalledWith('/purchase')
  })

  it('keeps balance visible but inert when payment is disabled', async () => {
    state.paymentEnabled = false
    const view = mountHeader()
    const balance = view.get('[data-testid="header-balance"]')

    expect(balance.attributes('aria-disabled')).toBe('true')
    expect(balance.text()).toContain('$42.50')
    await balance.trigger('click')
    expect(routerPush).not.toHaveBeenCalled()
  })

  it('formats a real zero balance as $0.00', () => {
    state.balance = 0
    const view = mountHeader()

    expect(view.get('[data-testid="header-balance"]').text()).toContain('$0.00')
  })

  it('uses a skeleton during refresh even with cached balance and $-- after failure', () => {
    state.userRefreshStatus = 'loading'
    const loadingView = mountHeader()
    expect(loadingView.get('[data-testid="header-balance"]').find('.animate-pulse').exists()).toBe(true)
    expect(loadingView.find('[data-testid="header-balance-details"]').exists()).toBe(false)
    loadingView.unmount()

    state.balance = undefined
    state.userRefreshStatus = 'error'
    const errorView = mountHeader()
    expect(errorView.get('[data-testid="header-balance"]').text()).toContain('$--')
  })

  it('toggles and persists the theme from the header', async () => {
    const view = mountHeader()

    await view.get('[data-testid="header-theme-toggle"]').trigger('click')

    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(localStorage.getItem('theme')).toBe('dark')
  })
})
