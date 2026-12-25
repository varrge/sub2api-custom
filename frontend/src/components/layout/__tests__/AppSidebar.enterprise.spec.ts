import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, reactive } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'

import AppSidebar from '../AppSidebar.vue'
import { getBoxEntry } from '@/api/luckyBox'

vi.mock('@/api/luckyBox', () => ({ getBoxEntry: vi.fn() }))

const featureSettings = reactive({
  payment_enabled: true,
  support_ticket_enabled: true as boolean | undefined,
  custom_menu_items: [],
})

const state = vi.hoisted(() => ({
  isAdmin: false,
  isEnterprise: false,
  isSimpleMode: false,
  mobileOpen: false,
}))

vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/usage' }),
  useRouter: () => ({ push: vi.fn() }),
}))

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

vi.mock('@/stores', () => ({
  useAppStore: () => ({
    backendModeEnabled: false,
    cachedPublicSettings: featureSettings,
    contactInfo: '',
    get mobileOpen() { return state.mobileOpen },
    publicSettingsLoaded: true,
    setMobileOpen: vi.fn(),
    setSidebarCollapsed: vi.fn(),
    sidebarCollapsed: false,
    sidebarScrollTop: 0,
    siteLogo: '',
    siteName: 'Sub2API',
    siteVersion: '1.0.0',
  }),
  useAuthStore: () => ({
    get isAdmin() { return state.isAdmin },
    get isEnterprise() { return state.isEnterprise },
    get isSimpleMode() { return state.isSimpleMode },
    logout: vi.fn().mockResolvedValue(undefined),
    get user() {
      return {
        id: 42,
        avatar_url: '',
        email: 'user@example.com',
        role: state.isAdmin ? 'admin' : 'user',
        username: 'User',
        account_type: state.isEnterprise ? 'enterprise' : 'standard',
      }
    },
  }),
  useAdminSettingsStore: () => ({
    customMenuItems: [],
    fetch: vi.fn(),
    opsMonitoringEnabled: true,
    paymentEnabled: true,
  }),
  useOnboardingStore: () => ({
    isCurrentStep: vi.fn(() => false),
    nextStep: vi.fn(),
    replay: vi.fn(),
  }),
  useSupportTicketStore: () => ({ adminUnreadCount: 0, userUnreadCount: 0 }),
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ cachedPublicSettings: featureSettings }),
}))

vi.mock('@/composables/useBatchImageAccess', () => ({
  useBatchImageAccess: () => ({
    canUseBatchImage: { value: true },
    refreshBatchImageAccess: vi.fn().mockResolvedValue(true),
  }),
  useImageGenerationAccess: () => ({ canUseImageGeneration: { value: true } }),
}))

const RouterLinkStub = defineComponent({
  props: ['to'],
  setup(props, { attrs, slots }) {
    return () => h('a', { ...attrs, 'data-to': String(props.to) }, slots.default?.())
  },
})

let wrapper: VueWrapper | undefined
let host: HTMLElement | undefined

function mountSidebar() {
  host = document.createElement('div')
  document.body.appendChild(host)
  wrapper = mount(AppSidebar, {
    attachTo: host,
    global: {
      mocks: { $t: (key: string) => key },
      stubs: {
        Icon: { template: '<i />' },
        RouterLink: RouterLinkStub,
        VersionBadge: true,
      },
    },
  })
  return wrapper
}

function navPaths(view: VueWrapper): string[] {
  return view.findAll('nav .sidebar-section a').map((a) => a.attributes('data-to'))
}

describe('AppSidebar enterprise navigation', () => {
  beforeEach(() => {
    state.isAdmin = false
    state.isEnterprise = false
    state.isSimpleMode = false
    state.mobileOpen = false
    featureSettings.payment_enabled = true
    featureSettings.support_ticket_enabled = true
    vi.clearAllMocks()
    vi.mocked(getBoxEntry).mockReset().mockResolvedValue({ visible: false, serverTime: '2026-12-23T00:00:00+08:00' })
  })

  afterEach(() => {
    wrapper?.unmount()
    vi.useRealTimers()
    host?.remove()
    wrapper = undefined
    host = undefined
  })

  it('shows enterprise recipients a one-time notification per batch', async () => {
    state.isEnterprise = true
    const expiresAt = '2026-12-26T00:00:00+08:00'
    vi.mocked(getBoxEntry).mockResolvedValue({
      serverTime: '2026-12-25T12:00:00+08:00', endsAt: expiresAt, visible: true,
      grants: [{ batchId: 'notice1', cardTier: 'medium', remaining: 3, expiresAt }]
    })
    const view = mountSidebar()
    await flushPromises()
    expect(document.querySelector('[data-testid="grant-notice"]')?.textContent).toContain('3')
    const later = document.querySelector<HTMLButtonElement>('[data-testid="grant-later"]')
    later!.click()
    await nextTick()
    view.unmount()
    host?.remove()
    mountSidebar()
    await flushPromises()
    expect(document.querySelector('[data-testid="grant-notice"]')).toBeNull()
  })

  it.each([true, false])('shows an automatic box entry only during its window (enterprise %s)', async (enterprise) => {
    vi.useFakeTimers()
    state.isEnterprise = enterprise
    const startsAt = '2026-12-24T00:00:00+08:00'
    const endsAt = '2026-12-24T00:00:02+08:00'
    vi.mocked(getBoxEntry)
      .mockResolvedValueOnce({ visible: false, serverTime: '2026-12-23T23:59:59+08:00', startsAt, endsAt })
      .mockResolvedValueOnce({ visible: true, serverTime: startsAt, startsAt, endsAt })
      .mockRejectedValueOnce(new Error('offline'))
    const view = mountSidebar()
    await flushPromises()
    expect(view.find('[data-to="/activities/box"]').exists()).toBe(false)
    await vi.advanceTimersByTimeAsync(1000)
    expect(view.find('[data-to="/activities/box"]').exists()).toBe(true)
    await vi.advanceTimersByTimeAsync(2000)
    expect(view.find('[data-to="/activities/box"]').exists()).toBe(false)
  })

  it('renders enterprise invitation and existing first-level entries in order when payment and tickets are enabled', () => {
    state.isEnterprise = true
    const view = mountSidebar()

    expect(view.find('[data-testid="enterprise-nav-section"]').exists()).toBe(true)
    expect(navPaths(view)).toEqual(['/usage', '/monitor', '/keys', '/purchase', '/invitations', '/profile', '/tickets'])
  })

  it('excludes orders, model plaza, dashboard and admin entries for enterprise users', () => {
    state.isEnterprise = true
    const view = mountSidebar()
    const paths = navPaths(view)

    expect(paths).not.toContain('/orders')
    expect(paths).not.toContain('/model-plaza')
    expect(paths).not.toContain('/dashboard')
    expect(paths.some((p) => p.startsWith('/admin'))).toBe(false)
    expect(view.find('#sidebar-channel-manage').exists()).toBe(false)
    expect(view.find('#sidebar-group-manage').exists()).toBe(false)
    expect(view.find('#sidebar-wallet').exists()).toBe(false)
  })

  it('keeps the enterprise nav fixed regardless of run mode', () => {
    state.isEnterprise = true
    state.isSimpleMode = true
    const view = mountSidebar()

    expect(navPaths(view)).toEqual(['/usage', '/monitor', '/keys', '/purchase', '/invitations', '/profile', '/tickets'])
  })

  it.each([
    [false, true, ['/usage', '/monitor', '/keys', '/invitations', '/profile', '/tickets']],
    [true, false, ['/usage', '/monitor', '/keys', '/purchase', '/invitations', '/profile']],
    [false, false, ['/usage', '/monitor', '/keys', '/invitations', '/profile']],
    [true, undefined, ['/usage', '/monitor', '/keys', '/purchase', '/invitations', '/profile']],
  ])('filters enterprise navigation for payment=%s and tickets=%s', (payment, tickets, expected) => {
    state.isEnterprise = true
    featureSettings.payment_enabled = payment as boolean
    featureSettings.support_ticket_enabled = tickets as boolean | undefined

    expect(navPaths(mountSidebar())).toEqual(expected)
  })

  it('updates enterprise entries when public feature settings change after mount', async () => {
    state.isEnterprise = true
    state.isSimpleMode = true
    const view = mountSidebar()

    featureSettings.payment_enabled = false
    featureSettings.support_ticket_enabled = false
    await nextTick()
    expect(navPaths(view)).toEqual(['/usage', '/monitor', '/keys', '/invitations', '/profile'])

    featureSettings.payment_enabled = true
    featureSettings.support_ticket_enabled = true
    await nextTick()
    expect(navPaths(view)).toEqual(['/usage', '/monitor', '/keys', '/purchase', '/invitations', '/profile', '/tickets'])
  })

  it('does not render the enterprise nav for regular users', () => {
    state.isEnterprise = false
    const view = mountSidebar()

    expect(view.find('[data-testid="enterprise-nav-section"]').exists()).toBe(false)
    const paths = navPaths(view)
    expect(paths).toContain('/dashboard')
    expect(paths).toContain('/keys')
  })

  it('keeps the admin navigation unchanged for admins (admin branch takes precedence)', () => {
    state.isAdmin = true
    state.isEnterprise = true
    const view = mountSidebar()

    expect(view.find('[data-testid="enterprise-nav-section"]').exists()).toBe(false)
    const paths = navPaths(view)
    expect(paths).toContain('/admin/dashboard')
    expect(paths).toContain('/admin/accounts')
  })
})
