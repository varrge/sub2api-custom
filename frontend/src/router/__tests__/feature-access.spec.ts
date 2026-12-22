import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'

type NavigationGuard = (
  to: Record<string, any>,
  from: Record<string, any>,
  next: ReturnType<typeof vi.fn>
) => Promise<void>

const routerHarness = vi.hoisted(() => ({
  guard: null as NavigationGuard | null,
  routes: [] as Array<{ path: string; meta?: Record<string, unknown> }>,
}))

const authStore = vi.hoisted(() => ({
  checkAuth: vi.fn(),
  isAuthenticated: true,
  isAdmin: false,
  isEnterprise: false,
  userRefreshStatus: 'success',
  isSimpleMode: false,
  hasPendingAuthSession: false,
}))

const appStore = vi.hoisted(() => ({
  siteName: 'Sub2API',
  backendModeEnabled: false,
  publicSettingsLoaded: false,
  cachedPublicSettings: null as null | {
    payment_enabled?: boolean
    subscription_enabled?: boolean
    risk_control_enabled?: boolean
    image_generation_enabled?: boolean
    support_ticket_enabled?: boolean
    voting_enabled?: boolean
    tutorial_enabled?: boolean
    custom_menu_items?: []
  },
  fetchPublicSettings: vi.fn(),
  showWarning: vi.fn(),
}))

vi.mock('vue-router', () => ({
  createWebHistory: vi.fn(() => ({})),
  createRouter: vi.fn((options) => {
    routerHarness.routes = options.routes
    return ({
    beforeEach: vi.fn((guard: NavigationGuard) => {
      routerHarness.guard = guard
    }),
    afterEach: vi.fn(),
    onError: vi.fn(),
  }) }),
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

vi.mock('@/stores/adminSettings', () => ({
  useAdminSettingsStore: () => ({ customMenuItems: [] }),
}))

vi.mock('@/stores/adminCompliance', () => ({
  useAdminComplianceStore: () => ({
    initialized: true,
    fetchStatus: vi.fn(),
    requireAcknowledgement: vi.fn(),
  }),
}))

vi.mock('@/i18n', () => ({
  i18n: { global: { t: () => 'Support tickets are not enabled.' } },
}))

vi.mock('@/composables/useNavigationLoading', () => ({
  useNavigationLoadingState: () => ({
    startNavigation: vi.fn(),
    endNavigation: vi.fn(),
    isLoading: { value: false },
  }),
}))

vi.mock('@/composables/useRoutePrefetch', () => ({
  useRoutePrefetch: () => ({
    triggerPrefetch: vi.fn(),
    cancelPendingPrefetch: vi.fn(),
    resetPrefetchState: vi.fn(),
  }),
}))

function createDeferred<T>() {
  let resolve!: (value: T | PromiseLike<T>) => void
  const promise = new Promise<T>((resolvePromise) => {
    resolve = resolvePromise
  })
  return { promise, resolve }
}

function runGuard(meta: Record<string, unknown>, path: string) {
  if (!routerHarness.guard) {
    throw new Error('router guard was not registered')
  }

  const next = vi.fn()
  const navigation = routerHarness.guard(
    {
      path,
      fullPath: path,
      name: 'FeatureRoute',
      params: {},
      meta: { requiresAuth: true, ...meta },
    },
    {},
    next
  )
  return { navigation, next }
}

describe('feature route guard', () => {
  beforeAll(async () => {
    await import('@/router')
  })

  beforeEach(() => {
    authStore.isAuthenticated = true
    authStore.isAdmin = false
    authStore.isEnterprise = false
    authStore.isSimpleMode = false
    appStore.publicSettingsLoaded = false
    appStore.cachedPublicSettings = null
    appStore.fetchPublicSettings.mockReset()
    appStore.showWarning.mockReset()
  })

  it('keeps only the administrator voting page; user voting is in the header', () => {
    expect(routerHarness.routes.find(r => r.path === '/voting')).toBeUndefined()
    expect(routerHarness.routes.find(r => r.path === '/admin/voting')?.meta).toMatchObject({ requiresAdmin: true })
  })

  it('waits for the first public-settings request before deciding payment access', async () => {
    const deferred = createDeferred<{ payment_enabled: boolean }>()
    appStore.fetchPublicSettings.mockImplementation(async () => {
      const settings = await deferred.promise
      appStore.cachedPublicSettings = settings
      appStore.publicSettingsLoaded = true
      return settings
    })

    const { navigation, next } = runGuard({ requiresPayment: true }, '/purchase')

    await vi.waitFor(() => expect(appStore.fetchPublicSettings).toHaveBeenCalledTimes(1))
    expect(next).not.toHaveBeenCalled()

    deferred.resolve({ payment_enabled: true })
    await navigation
    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith()
  })

  it.each([
    ['payment', { requiresPayment: true }, '/purchase'],
    ['risk control', { requiresRiskControl: true }, '/admin/risk-control'],
  ])('does not treat a failed %s settings load as explicitly disabled', async (_name, meta, path) => {
    authStore.isAdmin = meta.requiresRiskControl === true
    appStore.fetchPublicSettings.mockResolvedValue(null)

    const { navigation, next } = runGuard(meta, path)
    await navigation

    expect(appStore.publicSettingsLoaded).toBe(false)
    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith()
  })

  it.each([
    ['payment', { requiresPayment: true }, { payment_enabled: false }, '/dashboard'],
    [
      'risk control',
      { requiresRiskControl: true },
      { risk_control_enabled: false },
      '/admin/settings',
    ],
  ])('redirects when loaded settings explicitly disable %s', async (_name, meta, settings, target) => {
    authStore.isAdmin = meta.requiresRiskControl === true
    appStore.cachedPublicSettings = settings
    appStore.publicSettingsLoaded = true

    const { navigation, next } = runGuard(meta, '/feature')
    await navigation

    expect(appStore.fetchPublicSettings).not.toHaveBeenCalled()
    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith(target)
  })

  it('redirects when loaded settings explicitly disable image generation', async () => {
    appStore.cachedPublicSettings = { image_generation_enabled: false }
    appStore.publicSettingsLoaded = true

    const { navigation, next } = runGuard(
      { requiresImageGeneration: true },
      '/image-generation',
    )
    await navigation

    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith('/dashboard')
  })

  it('gates tutorials while keeping administration available', async () => {
    appStore.publicSettingsLoaded = true
    appStore.cachedPublicSettings = { tutorial_enabled: false }
    const disabled = runGuard({ requiresTutorial: true }, '/tutorial')
    await disabled.navigation
    expect(disabled.next).toHaveBeenCalledWith('/dashboard')
    appStore.cachedPublicSettings = { tutorial_enabled: true }
    const enabled = runGuard({ requiresTutorial: true }, '/tutorial')
    await enabled.navigation
    expect(enabled.next).toHaveBeenCalledWith()
    authStore.isAdmin = true
    appStore.cachedPublicSettings = { tutorial_enabled: false }
    const admin = runGuard({ requiresAdmin: true }, '/admin/tutorial')
    await admin.navigation
    expect(admin.next).toHaveBeenCalledWith()
    expect(routerHarness.routes.find(r => r.path === '/tutorial')?.meta).toMatchObject({ requiresTutorial: true })
    expect(routerHarness.routes.find(r => r.path === '/admin/tutorial')?.meta).toMatchObject({ requiresAdmin: true })
  })

  it('fails closed with a localized notice when support-ticket settings cannot load', async () => {
    appStore.fetchPublicSettings.mockRejectedValue(new Error('offline'))

    const { navigation, next } = runGuard({ requiresSupportTicket: true }, '/tickets/42')
    await navigation

    expect(appStore.fetchPublicSettings).toHaveBeenCalledOnce()
    expect(appStore.showWarning).toHaveBeenCalledWith('Support tickets are not enabled.')
    expect(next).toHaveBeenCalledWith('/dashboard')
  })

  it('allows enabled user ticket routes and keeps admin ticket routes independent of the flag', async () => {
    appStore.publicSettingsLoaded = true
    appStore.cachedPublicSettings = { support_ticket_enabled: true }

    const enabled = runGuard({ requiresSupportTicket: true }, '/tickets/new')
    await enabled.navigation
    expect(enabled.next).toHaveBeenCalledWith()

    authStore.isAdmin = true
    appStore.cachedPublicSettings = { support_ticket_enabled: false }
    const admin = runGuard({ requiresAdmin: true }, '/admin/tickets')
    await admin.navigation
    expect(admin.next).toHaveBeenCalledWith()
    expect(appStore.showWarning).not.toHaveBeenCalled()
  })
  it.each(['/dashboard','/subscriptions','/group-buy','/my-group-buy','/activities','/activities/leaderboard','/redeem','/affiliate','/admin/users','/image-generation'])('redirects enterprise requests for %s to usage',async(path)=>{
    authStore.isEnterprise=true
    const {navigation,next}=runGuard({},path)
    await navigation
    expect(next).toHaveBeenCalledWith('/usage')
  })

  it.each(['/usage','/monitor','/keys','/purchase','/profile','/tickets/42','/orders','/payment/result','/model-plaza','/invitations','/activities/box'])('preserves enterprise navigation and auxiliary flow %s',async(path)=>{
    authStore.isEnterprise=true
    const {navigation,next}=runGuard({},path)
    await navigation
    expect(next).toHaveBeenCalledWith()
  })

})

describe('subscription route guard (opt-out flag)', () => {
  beforeEach(() => {
    authStore.isAdmin = false
    authStore.isEnterprise = false
    authStore.isSimpleMode = false
    appStore.publicSettingsLoaded = true
    appStore.fetchPublicSettings.mockReset()
  })

  it.each([
    ['missing key', {}],
    ['explicit true', { subscription_enabled: true }],
  ])('lets /subscriptions through when the flag is %s', async (_name, settings) => {
    appStore.cachedPublicSettings = settings

    const { navigation, next } = runGuard({ requiresSubscription: true }, '/subscriptions')
    await navigation

    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith()
  })

  it('sends admins to the admin dashboard when subscriptions are disabled', async () => {
    authStore.isAdmin = true
    appStore.cachedPublicSettings = { subscription_enabled: false }

    const { navigation, next } = runGuard({ requiresSubscription: true }, '/subscriptions')
    await navigation

    expect(next).toHaveBeenCalledWith('/admin/dashboard')
  })
  it.each(['/group-buy', '/my-group-buy'])('allows %s when official subscriptions are disabled', async path => {
    appStore.cachedPublicSettings = { subscription_enabled: false, payment_enabled: true }
    const route = routerHarness.routes.find(route => route.path === path)!
    expect(route).toBeDefined()
    expect(route.meta?.requiresSubscription).toBeUndefined()
    const { navigation, next } = runGuard(route.meta!, path)
    await navigation
    expect(next).toHaveBeenCalledWith()
  })

  it('keeps owned month cards accessible when purchases are disabled too', async () => {
    appStore.cachedPublicSettings = { subscription_enabled: false, payment_enabled: false }
    const route = routerHarness.routes.find(route => route.path === '/my-group-buy')!
    const { navigation, next } = runGuard(route.meta!, route.path)
    await navigation
    expect(next).toHaveBeenCalledWith()
  })

})
