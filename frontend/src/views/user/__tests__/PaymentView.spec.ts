import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import PaymentView from '../PaymentView.vue'
import { PAYMENT_RECOVERY_STORAGE_KEY } from '@/components/payment/paymentFlow'
import { formatPaymentAmount } from '@/components/payment/currency'
import AmountInput from '@/components/payment/AmountInput.vue'
import PaymentMethodSelector from '@/components/payment/PaymentMethodSelector.vue'
import SubscriptionPlanCard from '@/components/payment/SubscriptionPlanCard.vue'
import ProductCatalog from '@/features/group-buy/ProductCatalog.vue'
import CouponEntry from '@/features/group-buy/CouponEntry.vue'
import QuotaLadder from '@/features/group-buy/QuotaLadder.vue'
import PurchaseRulesConsent from '@/features/group-buy/PurchaseRulesConsent.vue'
import type { GroupBuyProduct, GroupBuyTeam } from '@/types/groupBuy'
import en from '@/i18n/locales/en'
import zh from '@/i18n/locales/zh'
import type { CheckoutInfoResponse, MethodLimit, SubscriptionPlan } from '@/types/payment'

const routeState = vi.hoisted(() => ({
  path: '/purchase',
  query: {} as Record<string, unknown>,
}))

const routerReplace = vi.hoisted(() => vi.fn())
const routerPush = vi.hoisted(() => vi.fn())
const routerResolve = vi.hoisted(() => vi.fn(() => ({ href: '/payment/stripe?mock=1' })))
const createOrder = vi.hoisted(() => vi.fn())
const refreshUser = vi.hoisted(() => vi.fn())
const fetchMonthCards = vi.hoisted(() => vi.fn().mockResolvedValue(undefined))
vi.mock('@/stores/groupBuy', () => ({ useGroupBuyStore: () => ({ fetchMonthCards }) }))
const fetchActiveSubscriptions = vi.hoisted(() => vi.fn().mockResolvedValue(undefined))
const showError = vi.hoisted(() => vi.fn())
const showInfo = vi.hoisted(() => vi.fn())
const showWarning = vi.hoisted(() => vi.fn())
const getCheckoutInfo = vi.hoisted(() => vi.fn())
const getGroupBuyProducts = vi.hoisted(() => vi.fn().mockResolvedValue([]))
const getGroupBuyTeam = vi.hoisted(() => vi.fn())
const getMonthCardRules = vi.hoisted(() => vi.fn())
vi.mock('@/api/monthCardRules', () => ({ monthCardRulesAPI: { get: getMonthCardRules, read: vi.fn() } }))
vi.mock('@/api/groupBuy', () => ({ groupBuyAPI: { products: getGroupBuyProducts, team: getGroupBuyTeam } }))
const getUserGroupRates = vi.hoisted(() => vi.fn())
const bridgeInvoke = vi.hoisted(() => vi.fn())
const translate = vi.hoisted(() => vi.fn((key: string) => key))

// Public settings live in a reactive holder so tests can flip feature flags after mount
// and exercise the watchers that react to them.
const appStoreState = vi.hoisted(() => ({
  setPublicSettings: (_value: Record<string, unknown> | undefined) => {},
}))

vi.mock('vue-router', async () => {
  const actual = await vi.importActual<typeof import('vue-router')>('vue-router')
  return {
    ...actual,
    useRoute: () => routeState,
    useRouter: () => ({
      replace: routerReplace,
      push: routerPush,
      resolve: routerResolve,
    }),
  }
})

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: translate,
    }),
  }
})

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    user: {
      username: 'demo-user',
      balance: 0,
    },
    refreshUser,
  }),
}))

vi.mock('@/stores/payment', () => ({
  usePaymentStore: () => ({
    createOrder,
  }),
}))

vi.mock('@/stores/subscriptions', () => ({
  useSubscriptionStore: () => ({
    activeSubscriptions: [],
    fetchActiveSubscriptions,
  }),
}))

vi.mock('@/stores', async () => {
  const { reactive } = await import('vue')
  const state = reactive({ cachedPublicSettings: undefined as Record<string, unknown> | undefined })
  appStoreState.setPublicSettings = (value) => {
    state.cachedPublicSettings = value
  }
  return {
    useAppStore: () => ({
      showError,
      showInfo,
      showWarning,
      get cachedPublicSettings() {
        return state.cachedPublicSettings
      },
    }),
  }
})

vi.mock('@/api/payment', () => ({
  paymentAPI: {
    getCheckoutInfo,
  },
}))

vi.mock('@/api/groups', () => ({
  userGroupsAPI: {
    getUserGroupRates,
  },
}))

vi.mock('@/utils/device', () => ({
  isMobileDevice: () => true,
}))

beforeEach(() => {
  getMonthCardRules.mockReset().mockResolvedValue({ publication: 1, documents: [{ id: 'a', title: 'Rules', content: 'text', version: 'v1', read_at: '2026-09-23' }] })
  getUserGroupRates.mockReset().mockResolvedValue({})
})

function checkoutInfoFixture(overrides: Partial<CheckoutInfoResponse> = {}) {
  const wxpayMethod: MethodLimit = {
    daily_limit: 0,
    daily_used: 0,
    daily_remaining: 0,
    single_min: 0,
    single_max: 0,
    fee_rate: 0,
    available: true,
  }
  const data: CheckoutInfoResponse = {
    methods: {
      wxpay: wxpayMethod,
    },
    global_min: 0,
    global_max: 0,
    plans: [],
    balance_disabled: false,
    balance_recharge_multiplier: 1,
    subscription_usd_to_cny_rate: 0,
    recharge_fee_rate: 0,
    help_text: '',
    help_image_url: '',
    stripe_publishable_key: '',
  }

  return {
    data: { ...data, ...overrides },
  }
}

function checkoutInfoWithPlansFixture(options: {
  checkout?: Partial<CheckoutInfoResponse>
  method?: Partial<MethodLimit>
  plan?: Partial<SubscriptionPlan>
} = {}) {
  const base = checkoutInfoFixture(options.checkout).data
  const plan: SubscriptionPlan = {
    id: 7,
    group_id: 3,
    name: 'Starter',
    description: '',
    price: 128,
    original_price: 0,
    validity_days: 30,
    validity_unit: 'day',
    rate_multiplier: 1,
    daily_limit_usd: null,
    weekly_limit_usd: null,
    monthly_limit_usd: null,
    features: [],
    group_platform: 'openai',
    sort_order: 1,
    for_sale: true,
    group_name: 'OpenAI',
    ...options.plan,
  }

  return {
    data: {
      ...base,
      methods: {
        ...base.methods,
        wxpay: {
          ...base.methods.wxpay,
          ...options.method,
        },
      },
      plans: [plan],
    },
  }
}

function jsapiOrderFixture(resumeToken: string) {
  return {
    order_id: 123,
    amount: 88,
    pay_amount: 88,
    fee_rate: 0,
    expires_at: '2099-01-01T00:10:00.000Z',
    payment_type: 'wxpay',
    out_trade_no: 'sub2_jsapi_123',
    result_type: 'jsapi_ready' as const,
    resume_token: resumeToken,
    jsapi: {
      appId: 'wx123',
      timeStamp: '1712345678',
      nonceStr: 'nonce',
      package: 'prepay_id=wx123',
      signType: 'RSA',
      paySign: 'signed',
    },
  }
}

function oauthOrderFixture() {
  return {
    order_id: 456,
    amount: 128,
    pay_amount: 128,
    fee_rate: 0,
    expires_at: '2099-01-01T00:10:00.000Z',
    payment_type: 'wxpay',
    result_type: 'oauth_required' as const,
    oauth: {
      authorize_url: '/api/v1/auth/oauth/wechat/payment/start?payment_type=wxpay&redirect=%2Fpurchase%3Ffrom%3Dwechat',
      appid: 'wx123',
      scope: 'snsapi_base',
      redirect_url: '/auth/wechat/payment/callback',
    },
  }
}

async function mountSubscriptionConfirm(options: Parameters<typeof checkoutInfoWithPlansFixture>[0] = {}) {
  vi.useRealTimers()
  routeState.path = '/purchase'
  routeState.query = {
    tab: 'subscription',
    group: '3',
  }
  routerReplace.mockReset().mockResolvedValue(undefined)
  routerPush.mockReset().mockResolvedValue(undefined)
  routerResolve.mockClear()
  createOrder.mockReset()
  refreshUser.mockReset()
  fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
  showError.mockReset()
  showInfo.mockReset()
  showWarning.mockReset()
  getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoWithPlansFixture(options))
  bridgeInvoke.mockReset()
  window.localStorage.clear()
  ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined

  const wrapper = shallowMount(PaymentView, {
    global: {
      stubs: {
        AppLayout: {
          template: '<div><slot /></div>',
        },
        Teleport: true,
        Transition: false,
      },
    },
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

async function mountSubscriptionPlanList(planCount: number, rates: Record<number, number> | Error = {}, tab = 'subscription', renderQuotaLadder = false) {
  vi.useRealTimers()
  routeState.path = '/purchase'
  routeState.query = { tab }
  routerReplace.mockReset().mockResolvedValue(undefined)
  routerPush.mockReset().mockResolvedValue(undefined)
  routerResolve.mockClear()
  createOrder.mockReset()
  refreshUser.mockReset()
  fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
  showError.mockReset()
  showInfo.mockReset()
  showWarning.mockReset()
  const basePlan = checkoutInfoWithPlansFixture().data.plans[0]
  const plans = Array.from({ length: planCount }, (_, index) => ({
    ...basePlan,
    id: index + 1,
    name: `Plan ${index + 1}`,
  }))
  getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoFixture({ plans }))
  if (rates instanceof Error) {
    getUserGroupRates.mockRejectedValue(rates)
  } else {
    getUserGroupRates.mockResolvedValue(rates)
  }
  bridgeInvoke.mockReset()
  window.localStorage.clear()
  ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined

  const wrapper = shallowMount(PaymentView, {
    global: {
      stubs: {
        AppLayout: {
          template: '<div><slot /></div>',
        },
        Teleport: true,
        Transition: false,
        RouterLink: true,
        ...(renderQuotaLadder ? { QuotaLadder: false } : {}),
      },
    },
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

describe('PaymentView help text', () => {
  beforeEach(() => {
    vi.useRealTimers()
    routeState.path = '/purchase'
    routeState.query = {}
    createOrder.mockReset()
    window.localStorage.clear()
  })

  async function mountHelp(help_text: string, help_image_url = '') {
    getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoFixture({ help_text, help_image_url }))
    const wrapper = shallowMount(PaymentView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    return wrapper
  }

  it('renders headings, emphasis, links, and lists in payment help without starting checkout', async () => {
    const wrapper = await mountHelp('## Recharge help\n\n**Read first**\n\n- [Contact support](https://example.com/help)')
    const help = wrapper.get('.markdown-body')
    expect(help.get('h2').text()).toBe('Recharge help')
    expect(help.get('strong').text()).toBe('Read first')
    expect(help.get('li a').attributes('href')).toBe('https://example.com/help')
    expect(createOrder).not.toHaveBeenCalled()
  })

  it('removes scripts, event handlers, and unsafe URLs from rendered help', async () => {
    const wrapper = await mountHelp([
      '<script>alert(1)</script>',
      '<img src="https://example.com/help.png" onerror="alert(1)">',
      '[Unsafe](javascript:alert%281%29)',
      '[Support](https://example.com/help)',
    ].join('\n\n'))
    const help = wrapper.get('.markdown-body')
    expect(help.find('script').exists()).toBe(false)
    expect(help.get('img').attributes('onerror')).toBeUndefined()
    expect(help.findAll('a').map(link => link.attributes('href'))).toEqual([undefined, 'https://example.com/help'])
  })

  it('keeps plain-text soft line breaks and the separate help image preview', async () => {
    const wrapper = await mountHelp('First line\nSecond line', 'https://example.com/help.png')
    const help = wrapper.get('.markdown-body')
    expect(help.get('p').text()).toBe('First line\nSecond line')
    expect(help.find('br').exists()).toBe(false)
    await wrapper.get('img').trigger('click')
    expect(wrapper.findAll('img')).toHaveLength(2)
    expect(wrapper.findAll('img')[1].attributes('src')).toBe('https://example.com/help.png')
  })

  it('keeps image-only help without an empty Markdown container', async () => {
    const wrapper = await mountHelp('', 'https://example.com/help.png')
    expect(wrapper.find('.markdown-body').exists()).toBe(false)
    expect(wrapper.get('img').attributes('src')).toBe('https://example.com/help.png')
  })
})

describe('PaymentView subscription plan grid', () => {
  it.each([3, 4, 6])('keeps %i plans on the existing mobile/tablet/desktop grid', async (planCount) => {
    const wrapper = await mountSubscriptionPlanList(planCount)
    const cards = wrapper.findAllComponents(SubscriptionPlanCard)

    expect(cards).toHaveLength(planCount)
    expect([...(cards[0].element.parentElement?.classList ?? [])]).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-1',
      'sm:grid-cols-2',
      'lg:grid-cols-3',
    ]))
  })

  it('passes the current user group rate to each plan card', async () => {
    const wrapper = await mountSubscriptionPlanList(1, { 3: 0.7 })

    expect(wrapper.getComponent(SubscriptionPlanCard).props('userRateMultiplier')).toBe(0.7)
  })

  it('still renders plans when the optional user-rate request fails', async () => {
    const wrapper = await mountSubscriptionPlanList(1, new Error('temporary rates failure'))

    expect(wrapper.findAllComponents(SubscriptionPlanCard)).toHaveLength(1)
  })
})

describe('PaymentView recharge rate preview', () => {
  it('uses the selected payment method currency in both locale templates', async () => {
    translate.mockClear()
    routeState.path = '/purchase'
    routeState.query = {}
    getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoFixture({
      balance_recharge_multiplier: 0.5,
      methods: {
        stripe: {
          ...checkoutInfoFixture().data.methods.wxpay,
          currency: 'USD',
        },
      },
    }))

    const wrapper = shallowMount(PaymentView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    wrapper.getComponent(AmountInput).vm.$emit('update:modelValue', 10)
    await flushPromises()

    expect(translate).toHaveBeenCalledWith('payment.rechargeRatePreview', {
      currency: 'USD',
      usd: '0.50',
    })
    expect(en.payment.rechargeRatePreview).toBe('Current rate: 1 {currency} = {usd} USD')
    expect(zh.payment.rechargeRatePreview).toBe('当前倍率：1 {currency} = {usd} USD')
  })
})

describe('PaymentView subscription confirmation amounts', () => {
  it('shows converted CNY pay amount using the subscription rate, not the balance multiplier', async () => {
    const wrapper = await mountSubscriptionConfirm({
      checkout: {
        balance_recharge_multiplier: 0.14,
        subscription_usd_to_cny_rate: 7.15,
      },
      method: {
        currency: 'CNY',
      },
      plan: {
        price: 9.99,
        original_price: 12.99,
      },
    })

    const text = wrapper.text()
    const convertedPrice = formatPaymentAmount(71.43, 'CNY')
    const convertedOriginalPrice = formatPaymentAmount(92.88, 'CNY')

    expect(text).toContain(convertedPrice)
    expect(text).toContain(convertedOriginalPrice)
    expect(text).not.toContain(formatPaymentAmount(9.99, 'CNY'))
    // 换算必须使用订阅汇率（×7.15），而不是余额倍率（÷0.14 = 71.36）
    expect(text).not.toContain(formatPaymentAmount(71.36, 'CNY'))
    expect(wrapper.findAll('button').some(button => button.text().includes(convertedPrice))).toBe(true)
  })

  it('keeps plan price when the subscription rate is not configured or payment currency is not CNY', async () => {
    // opt-in 回归锁：即使余额倍率已配置，未配置订阅汇率时 CNY 订阅仍按 price 直付
    const cnyWrapper = await mountSubscriptionConfirm({
      checkout: {
        balance_recharge_multiplier: 0.14,
        subscription_usd_to_cny_rate: 0,
      },
      method: {
        currency: 'CNY',
      },
      plan: {
        price: 7.99,
      },
    })

    expect(cnyWrapper.text()).toContain(formatPaymentAmount(7.99, 'CNY'))
    expect(cnyWrapper.text()).not.toContain(formatPaymentAmount(57.07, 'CNY'))
    expect(cnyWrapper.text()).not.toContain(formatPaymentAmount(57.13, 'CNY'))

    const usdWrapper = await mountSubscriptionConfirm({
      checkout: {
        subscription_usd_to_cny_rate: 7.15,
      },
      method: {
        currency: 'USD',
      },
      plan: {
        price: 7.99,
        original_price: 9.99,
      },
    })

    expect(usdWrapper.text()).toContain(formatPaymentAmount(7.99, 'USD'))
    expect(usdWrapper.text()).toContain(formatPaymentAmount(9.99, 'USD'))
  })

  it('adds fee rate after CNY rate conversion to match backend pay_amount', async () => {
    const wrapper = await mountSubscriptionConfirm({
      checkout: {
        subscription_usd_to_cny_rate: 7.15,
        recharge_fee_rate: 2.5,
      },
      method: {
        currency: 'CNY',
      },
      plan: {
        price: 9.99,
      },
    })

    const text = wrapper.text()
    const convertedPrice = formatPaymentAmount(71.43, 'CNY')
    const fee = formatPaymentAmount(1.79, 'CNY')
    const total = formatPaymentAmount(73.22, 'CNY')

    expect(text).toContain(convertedPrice)
    expect(text).toContain(fee)
    expect(text).toContain(total)
    expect(wrapper.findAll('button').some(button => button.text().includes(total))).toBe(true)
  })
})

describe('PaymentView payment recovery', () => {
  beforeEach(() => {
    vi.useRealTimers()
    routeState.path = '/purchase'
    routeState.query = {}
    routerReplace.mockReset().mockResolvedValue(undefined)
    routerPush.mockReset().mockResolvedValue(undefined)
    routerResolve.mockClear()
    createOrder.mockReset()
    refreshUser.mockReset()
    fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
    showError.mockReset()
    showInfo.mockReset()
    showWarning.mockReset()
    bridgeInvoke.mockReset()
    window.localStorage.clear()
    ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined
  })

  it('restores a custom EasyPay method as the selected payment method', async () => {
    getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({
      methods: {
        wxpay: checkoutInfoFixture().data.methods.wxpay,
        ldc: {
          daily_limit: 0,
          daily_used: 0,
          daily_remaining: 0,
          single_min: 0,
          single_max: 0,
          fee_rate: 0,
          available: true,
          display_name: 'LDC Pay',
        },
      },
    }))
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, JSON.stringify({
      orderId: 888,
      amount: 66,
      qrCode: 'ldc-qr',
      expiresAt: '2099-01-01T00:10:00.000Z',
      paymentType: 'ldc',
      payUrl: 'https://pay.example.com/ldc',
      outTradeNo: 'sub2_ldc_888',
      clientSecret: '',
      intentId: '',
      currency: '',
      countryCode: '',
      paymentEnv: '',
      payAmount: 66,
      orderType: 'balance',
      paymentMode: 'popup',
      resumeToken: '',
      createdAt: Date.now(),
    }))

    const wrapper = shallowMount(PaymentView, {
      global: {
        stubs: {
          AppLayout: {
            template: '<div><slot /></div>',
          },
          PaymentStatusPanel: {
            template: '<button data-test="payment-done" @click="$emit(\'done\')" />',
          },
          PaymentMethodSelector: {
            props: ['selected'],
            template: '<div data-test="method-selector">{{ selected }}</div>',
          },
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()
    await wrapper.find('[data-test="payment-done"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="method-selector"]').text()).toBe('ldc')
  })
})

describe('PaymentView WeChat JSAPI flow', () => {
  beforeEach(() => {
    routeState.path = '/purchase'
    routeState.query = {
      wechat_resume: '1',
      wechat_resume_token: 'resume-token-123',
    }
    routerReplace.mockReset().mockResolvedValue(undefined)
    routerPush.mockReset().mockResolvedValue(undefined)
    routerResolve.mockClear()
    createOrder.mockReset()
    refreshUser.mockReset()
    fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
    showError.mockReset()
    showInfo.mockReset()
    showWarning.mockReset()
    getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoFixture())
    bridgeInvoke.mockReset()
    window.localStorage.clear()
    ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = {
      invoke: bridgeInvoke,
    }
  })

  it('resets payment state and redirects to /payment/result after JSAPI reports success', async () => {
    createOrder.mockResolvedValue(jsapiOrderFixture('resume-token-123'))
    bridgeInvoke.mockImplementation((_action, _payload, callback) => {
      callback({ err_msg: 'get_brand_wcpay_request:ok' })
    })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(routerReplace).toHaveBeenCalledWith({ path: '/purchase', query: {} })
    expect(routerPush).toHaveBeenCalledWith({
      path: '/payment/result',
      query: {
        order_id: '123',
        out_trade_no: 'sub2_jsapi_123',
        resume_token: 'resume-token-123',
      },
    })
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('resets payment state when JSAPI reports cancellation', async () => {
    createOrder.mockResolvedValue(jsapiOrderFixture('resume-token-cancel'))
    bridgeInvoke.mockImplementation((_action, _payload, callback) => {
      callback({ err_msg: 'get_brand_wcpay_request:cancel' })
    })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(showInfo).toHaveBeenCalledWith('payment.qr.cancelled')
    expect(routerPush).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('clears stale recovery state when JSAPI never becomes available', async () => {
    vi.useFakeTimers()
    createOrder.mockResolvedValue(jsapiOrderFixture('resume-token-missing-bridge'))
    ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined

    const wrapper = shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })

    await flushPromises()
    await vi.advanceTimersByTimeAsync(4000)
    await flushPromises()
    await flushPromises()

    expect(showError).toHaveBeenCalledWith(
      'payment.errors.wechatJsapiUnavailable payment.errors.wechatOpenInWeChatHint',
    )
    expect(routerPush).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
    expect(wrapper.html()).not.toContain('payment-status-panel-stub')
  })

  it('clears a stale recovery snapshot before handling wechat resume callback params', async () => {
    createOrder.mockRejectedValueOnce(new Error('resume failed'))
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, JSON.stringify({
      orderId: 999,
      amount: 66,
      qrCode: 'stale-qr',
      expiresAt: '2099-01-01T00:10:00.000Z',
      paymentType: 'alipay',
      payUrl: 'https://pay.example.com/stale',
      outTradeNo: 'stale-out-trade-no',
      clientSecret: '',
      intentId: '',
      currency: '',
      countryCode: '',
      paymentEnv: '',
      payAmount: 66,
      orderType: 'balance',
      paymentMode: 'popup',
      resumeToken: '',
      createdAt: Date.UTC(2099, 0, 1, 0, 0, 0),
    }))

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({
      wechat_resume_token: 'resume-token-123',
    }))
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('keeps subscription resume context for token-only WeChat callbacks', async () => {
    routeState.query = {
      wechat_resume: '1',
      wechat_resume_token: 'resume-subscription-7',
      payment_type: 'wxpay_direct',
      order_type: 'subscription',
      plan_id: '7',
    }
    getCheckoutInfo.mockResolvedValue(checkoutInfoWithPlansFixture())
    createOrder.mockResolvedValue(oauthOrderFixture())

    const originalLocation = window.location
    const locationState = {
      href: 'http://localhost/purchase',
      origin: 'http://localhost',
    }
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: locationState,
    })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(routerReplace).toHaveBeenCalledWith({ path: '/purchase', query: {} })
    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({
      payment_type: 'wxpay',
      order_type: 'subscription',
      plan_id: 7,
      wechat_resume_token: 'resume-subscription-7',
    }))
    expect(locationState.href).toContain('/api/v1/auth/oauth/wechat/payment/start?')
    expect(new URL(locationState.href, 'http://localhost').searchParams.get('redirect')).toBe(
      '/purchase?from=wechat&payment_type=wxpay&order_type=subscription&plan_id=7',
    )

    Object.defineProperty(window, 'location', {
      configurable: true,
      value: originalLocation,
    })
  })

  it('falls back to QR flow when mobile WeChat payment is unavailable', async () => {
    routeState.query = {
      wechat_resume: '1',
      wechat_resume_token: 'resume-token-h5',
      payment_type: 'wxpay_direct',
    }
    createOrder
      .mockRejectedValueOnce({ reason: 'WECHAT_H5_NOT_AUTHORIZED' })
      .mockResolvedValueOnce({
        order_id: 778,
        amount: 88,
        pay_amount: 88,
        fee_rate: 0,
        expires_at: '2099-01-01T00:10:00.000Z',
        payment_type: 'wxpay',
        qr_code: 'weixin://wxpay/bizpayurl?pr=fallback-native',
        out_trade_no: 'sub2_qr_778',
      })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(createOrder).toHaveBeenNthCalledWith(1, expect.objectContaining({
      payment_type: 'wxpay',
      is_mobile: true,
      wechat_resume_token: 'resume-token-h5',
    }))
    expect(createOrder).toHaveBeenNthCalledWith(2, expect.objectContaining({
      payment_type: 'wxpay',
      is_mobile: false,
      payment_source: 'hosted_redirect',
    }))
    expect(showWarning).toHaveBeenCalledWith('payment.errors.mobilePaymentFallbackToQr')
    expect(showError).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toContain('weixin://wxpay/bizpayurl?pr=fallback-native')
  })
})

describe('independent month-card checkout', () => {
  afterEach(() => appStoreState.setPublicSettings(undefined))
  const product: GroupBuyProduct = { id: 41, group_id: 3, group_name: 'OpenAI', platform: 'openai', name: 'Independent monthly', description: '', price_cny: 198, base_quota_usd: 940, tiers: [{ members: 6, quota_usd: 1000 }], max_members: 10, recruitment_hours: 48, for_sale: true, sort_order: 0 }
  const team: GroupBuyTeam = { id: 5, code: 'FROZEN-TEAM', product_id: 41, product: { ...product, price_cny: 188 }, member_count: 4, current_quota_usd: 960, next_quota_usd: 1000, next_members: 6, starts_at: '2099-01-01T00:00:00Z', closes_at: '2099-01-03T00:00:00Z', status: 'recruiting', joined: false }

  it.each(['solo', 'create'] as const)('creates a separate %s month-card order at its fixed CNY price', async mode => {
    appStoreState.setPublicSettings({ subscription_enabled: false })
    const wrapper = await mountSubscriptionPlanList(0, {}, 'group-buy')
    createOrder.mockReset().mockResolvedValue({ order_id: 91, amount: 198, pay_amount: 198, currency: 'CNY', qr_code: 'pay:91', expires_at: '2099-01-01T00:00:00Z' })
    wrapper.getComponent(ProductCatalog).vm.$emit('select', { product, mode })
    await flushPromises()
    expect(wrapper.text()).toContain('¥198.00')
    expect(wrapper.get('button.btn-primary.w-full').attributes('disabled')).toBeDefined()
    wrapper.getComponent(PurchaseRulesConsent).vm.$emit('update:modelValue', true)
    await flushPromises()
    await wrapper.get('button.btn-primary.w-full').trigger('click')
    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({ order_type: 'month_card', product_id: 41, mode, amount: 198, expected_card_price: 198, rules_accepted: true, rules_publication: 1 }))
    expect(createOrder.mock.calls[0][0]).not.toHaveProperty('plan_id')
    wrapper.unmount()
  })

  it('keeps the catalog group, clears consent and the quote on mode changes, and locks the mode for join links', async () => {
    const wrapper = await mountSubscriptionPlanList(0, {}, 'group-buy')
    wrapper.getComponent(ProductCatalog).vm.$emit('filter', 3)
    expect(routerReplace).toHaveBeenCalledWith({ path: '/purchase', query: { tab: 'group-buy', group: '3' } })
    routeState.query = { tab: 'group-buy', group: '3' }
    wrapper.getComponent(ProductCatalog).vm.$emit('select', { product, mode: 'solo' })
    await flushPromises()
    expect(wrapper.text()).not.toContain('groupBuy.cnyOnly')
    wrapper.getComponent(PurchaseRulesConsent).vm.$emit('update:modelValue', true)
    wrapper.getComponent(CouponEntry).vm.$emit('update:modelValue', { code: 'SAVE', amount_cny: 180, original_cny: 198, discount_cny: 18 })
    await flushPromises()
    await wrapper.get('[data-testid="month-mode-create"]').trigger('click')
    await flushPromises()
    expect(wrapper.getComponent(CouponEntry).props('selection').mode).toBe('create')
    expect(wrapper.getComponent(CouponEntry).props('modelValue')).toBeNull()
    expect(wrapper.getComponent(PurchaseRulesConsent).props('modelValue')).toBe(false)
    expect(wrapper.findComponent(QuotaLadder).exists()).toBe(true)
    await wrapper.get('[data-testid="back-to-catalog"]').trigger('click')
    expect(wrapper.getComponent(ProductCatalog).props('groupId')).toBe(3)
    wrapper.getComponent(ProductCatalog).vm.$emit('select', { product: team.product, team, mode: 'join' })
    await flushPromises()
    expect(wrapper.find('[data-testid="month-mode-solo"]').exists()).toBe(false)
    expect(wrapper.text()).toContain(team.code)
    expect(createOrder).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('charges the applied discounted amount and blocks payment while verifying the code', async () => {
    const wrapper = await mountSubscriptionPlanList(0, {}, 'group-buy')
    createOrder.mockReset().mockResolvedValue({ order_id: 92, amount: 178.2, pay_amount: 178.2, currency: 'CNY', qr_code: 'pay:92', expires_at: '2099-01-01T00:00:00Z' })
    wrapper.getComponent(ProductCatalog).vm.$emit('select', { product, mode: 'create' })
    await flushPromises()
    wrapper.getComponent(PurchaseRulesConsent).vm.$emit('update:modelValue', true)
    await flushPromises()
    const coupon = wrapper.getComponent(CouponEntry)
    coupon.vm.$emit('busy', true)
    await flushPromises()
    expect(wrapper.get('button.btn-primary.w-full').attributes('disabled')).toBeDefined()
    coupon.vm.$emit('update:modelValue', { coupon_id: 1, code: 'SAVE10', original_cny: 198, discount_cny: 19.8, amount_cny: 178.2 })
    coupon.vm.$emit('busy', false)
    await flushPromises()
    expect(wrapper.text()).toContain('¥178.20')
    expect(wrapper.get('[data-testid="month-card-list-price"].line-through').text()).toBe('¥198.00')
    await wrapper.get('button.btn-primary.w-full').trigger('click')
    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({ amount: 178.2, coupon_code: 'SAVE10', order_type: 'month_card', product_id: 41, mode: 'create' }))
    wrapper.unmount()
  })

  it.each([
    { code: 'SAVE10', discount: 19.8, amount: 178.2, expected: ['0.2520', '0.2430', '0.2340', '0.2250'] },
    { code: 'MINUS20', discount: 20, amount: 178, expected: ['0.2517', '0.2427', '0.2337', '0.2247'] }
  ])('updates every displayed quota rate for $code and restores it on removal', async ({ code, discount, amount, expected }) => {
    const currentProduct = { ...product, base_quota_usd: 707.14, tiers: [
      { members: 3, quota_usd: 733.33 }, { members: 5, quota_usd: 761.53 }, { members: 10, quota_usd: 792 }
    ] }
    const wrapper = await mountSubscriptionPlanList(0, {}, 'group-buy', true)
    wrapper.getComponent(ProductCatalog).vm.$emit('select', { product: currentProduct, mode: 'create' })
    await flushPromises()
    const ladder = wrapper.getComponent(QuotaLadder)
    const rates = () => ladder.findAll('tbody tr').map(row => row.findAll('td')[2].text())
    const quotas = () => ladder.findAll('tbody tr').map(row => row.findAll('td').slice(0, 2).map(cell => cell.text()))
    const beforeQuotas = quotas()
    expect(rates()).toEqual(['0.2800', '0.2700', '0.2600', '0.2500'])
    const coupon = wrapper.getComponent(CouponEntry)
    coupon.vm.$emit('update:modelValue', { coupon_id: 1, code, original_cny: 198, discount_cny: discount, amount_cny: amount })
    await flushPromises()
    expect(wrapper.text()).toContain(`¥${amount.toFixed(2)}`)
    for (const [i, rate] of expected.entries()) expect(rates()[i]).toContain(rate)
    expect(quotas()).toEqual(beforeQuotas)
    expect(currentProduct.price_cny).toBe(198)
    coupon.vm.$emit('update:modelValue', null)
    await flushPromises()
    expect(rates()).toEqual(['0.2800', '0.2700', '0.2600', '0.2500'])
    expect(quotas()).toEqual(beforeQuotas)
    wrapper.unmount()
  })

  it('uses the validated quote when the listed price changed after the catalog loaded', async () => {
    const wrapper = await mountSubscriptionPlanList(0, {}, 'group-buy', true)
    const currentProduct = { ...product, base_quota_usd: 1000, tiers: [] }
    wrapper.getComponent(ProductCatalog).vm.$emit('select', { product: currentProduct, mode: 'create' })
    await flushPromises()
    wrapper.getComponent(CouponEntry).vm.$emit('update:modelValue', {
      coupon_id: 1, code: 'SAVE10', original_cny: 300, discount_cny: 30, amount_cny: 270
    })
    await flushPromises()
    const ladder = wrapper.getComponent(QuotaLadder)
    expect(ladder.get('[data-test="original-rate"]').text()).toContain('0.3000')
    expect(ladder.get('[data-test="current-rate"]').text()).toContain('0.2700')
    expect(wrapper.text()).toContain('¥270.00')
    expect(wrapper.get('[data-testid="month-card-list-price"].line-through').text()).toBe('¥300.00')
    expect(currentProduct.price_cny).toBe(198)
    wrapper.getComponent(CouponEntry).vm.$emit('update:modelValue', null)
    await flushPromises()
    expect(wrapper.get('[data-testid="month-card-list-price"]').text()).toBe('¥300.00')
    expect(ladder.get('[data-test="current-rate"]').text()).toBe('0.3000')
    expect(ladder.find('[data-test="original-rate"]').exists()).toBe(false)
    await wrapper.get('[data-testid="month-mode-solo"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="month-card-list-price"]').text()).toBe('¥300.00')
    expect(wrapper.text()).not.toContain('¥198.00')
    wrapper.getComponent(PurchaseRulesConsent).vm.$emit('update:modelValue', true)
    await flushPromises()
    createOrder.mockResolvedValue({ order_id: 93, amount: 300, pay_amount: 300, currency: 'CNY', qr_code: 'pay:93', expires_at: '2099-01-01T00:00:00Z' })
    await wrapper.get('button.btn-primary.w-full').trigger('click')
    await flushPromises()
    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({ mode: 'solo', amount: 300, expected_card_price: 300 }))
    expect(currentProduct.price_cny).toBe(198)
    wrapper.unmount()
  })

  it('locks the payment channel during checkout and returns to the catalog if the price changes', async () => {
    const wrapper = await mountSubscriptionPlanList(0, {}, 'group-buy')
    routeState.query.group = '3'
    wrapper.getComponent(ProductCatalog).vm.$emit('select', { product, mode: 'create' })
    await flushPromises()
    wrapper.getComponent(PurchaseRulesConsent).vm.$emit('update:modelValue', true)
    await flushPromises()
    let rejectOrder!: (err: unknown) => void
    createOrder.mockReturnValueOnce(new Promise((_, reject) => { rejectOrder = reject }))
    await wrapper.get('button.btn-primary.w-full').trigger('click')
    expect(wrapper.getComponent(PaymentMethodSelector).props('disabled')).toBe(true)
    rejectOrder({ reason: 'MONTH_CARD_PRICE_CHANGED' })
    await flushPromises()
    expect(wrapper.getComponent(ProductCatalog).props('groupId')).toBe(3)
    expect(wrapper.get('[role="alert"]').text()).toContain('groupBuy.priceChanged')
    expect(createOrder).toHaveBeenCalledTimes(1)
    expect(routerReplace).toHaveBeenCalledWith({ path: '/purchase', query: { tab: 'group-buy', group: '3' } })
    wrapper.unmount()
  })

  it('uses the frozen team price for discounted rates and resets them for another purchase', async () => {
    const wrapper = await mountSubscriptionPlanList(0, {}, 'group-buy', true)
    wrapper.getComponent(ProductCatalog).vm.$emit('select', { product: team.product, team, mode: 'join' })
    await flushPromises()
    const coupon = wrapper.getComponent(CouponEntry)
    coupon.vm.$emit('update:modelValue', { coupon_id: 1, code: 'SAVE10', original_cny: 188, discount_cny: 18.8, amount_cny: 169.2 })
    await flushPromises()
    const ladder = wrapper.getComponent(QuotaLadder)
    expect(ladder.findAll('tbody tr')[0].findAll('td')[2].text()).toContain('0.1800')
    expect(ladder.findAll('tbody tr')[1].findAll('td')[2].text()).toContain('0.1692')
    expect(team.product.price_cny).toBe(188)
    await wrapper.get('button.btn-secondary.w-full').trigger('click')
    wrapper.getComponent(ProductCatalog).vm.$emit('select', { product, mode: 'create' })
    await flushPromises()
    expect(wrapper.getComponent(CouponEntry).props('modelValue')).toBeNull()
    expect(wrapper.getComponent(QuotaLadder).findAll('tbody tr')[0].findAll('td')[2].text()).toBe('0.2106')
    expect(wrapper.text()).not.toContain('¥169.20')
    wrapper.unmount()
  })

  it('rejects an unread checkbox event and resets consent when the server publishes newer rules', async () => {
    const wrapper = await mountSubscriptionPlanList(0, {}, 'group-buy')
    getMonthCardRules.mockResolvedValueOnce({ publication: 1, documents: [{ id: 'a', title: 'Rules', content: 'text', version: 'v1' }] })
    wrapper.getComponent(ProductCatalog).vm.$emit('select', { product, mode: 'solo' })
    await flushPromises()
    wrapper.getComponent(PurchaseRulesConsent).vm.$emit('update:modelValue', true)
    await flushPromises()
    expect(wrapper.get('button.btn-primary.w-full').attributes('disabled')).toBeDefined()
    wrapper.getComponent(PurchaseRulesConsent).vm.$emit('reload')
    await flushPromises()
    wrapper.getComponent(PurchaseRulesConsent).vm.$emit('update:modelValue', true)
    await flushPromises()
    createOrder.mockReset().mockRejectedValue({ reason: 'MONTH_CARD_RULES_CHANGED', message: '购买规则已更新' })
    getMonthCardRules.mockResolvedValue({ publication: 2, documents: [{ id: 'a', title: 'New rules', content: 'changed', version: 'v2' }] })
    await wrapper.get('button.btn-primary.w-full').trigger('click')
    await flushPromises()
    expect(createOrder).toHaveBeenCalledTimes(1)
    expect(wrapper.getComponent(PurchaseRulesConsent).props('modelValue')).toBe(false)
    expect(wrapper.get('button.btn-primary.w-full').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it.each([false, true])('retains checkout consent through month-card JSAPI QR fallback (OAuth=%s)', async oauth => {
    vi.useRealTimers()
    const originalBridge = (window as any).WeixinJSBridge
    ;(window as any).WeixinJSBridge = { invoke: (_action: string, _payload: unknown, callback: (data: unknown) => void) => callback({ err_msg: 'get_brand_wcpay_request:fail' }) }
    let wrapper: ReturnType<typeof shallowMount> | undefined
    try {
      if (oauth) {
        window.localStorage.clear()
        routeState.query = { tab: 'group-buy', mode: 'solo', product_id: '41', order_type: 'month_card', wechat_resume_token: 'month-card-consent-token' }
        getGroupBuyProducts.mockResolvedValue([product])
        getCheckoutInfo.mockResolvedValue(checkoutInfoFixture())
      } else {
        wrapper = await mountSubscriptionPlanList(0, {}, 'group-buy')
        wrapper.getComponent(ProductCatalog).vm.$emit('select', { product, mode: 'solo' })
        await flushPromises()
        wrapper.getComponent(PurchaseRulesConsent).vm.$emit('update:modelValue', true)
        await flushPromises()
      }
      (window as any).WeixinJSBridge = { invoke: (_action: string, _payload: unknown, callback: (data: unknown) => void) => callback({ err_msg: 'get_brand_wcpay_request:fail' }) }
      createOrder.mockReset().mockResolvedValueOnce(jsapiOrderFixture('month-card-order-token')).mockResolvedValueOnce({ order_id: 199, order_type: 'month_card', amount: 198, pay_amount: 198, currency: 'CNY', qr_code: 'weixin://wxpay/bizpayurl?pr=monthcard-fallback', expires_at: '2099-01-01T00:00:00Z' })
      if (oauth) wrapper = shallowMount(PaymentView, { global: { stubs: { AppLayout: { template: '<div><slot /></div>' }, Teleport: true, Transition: false } } })
      else await wrapper!.get('button.btn-primary.w-full').trigger('click')
      await flushPromises(); await flushPromises()
      expect(createOrder).toHaveBeenCalledTimes(2)
      expect(createOrder.mock.calls[1][0]).toMatchObject({ order_type: 'month_card', product_id: 41, mode: 'solo', is_mobile: false })
      if (oauth) expect(createOrder.mock.calls[1][0].wechat_resume_token).toBe('month-card-consent-token')
      else expect(createOrder.mock.calls[1][0]).toMatchObject({ rules_accepted: true, rules_publication: 1 })
    } finally { wrapper?.unmount(); (window as any).WeixinJSBridge = originalBridge }
  })

  it('blocks non-CNY methods while leaving the original recharge method list available', async () => {
    const wrapper = await mountSubscriptionPlanList(0, {}, 'group-buy')
    getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({ methods: { stripe: { ...checkoutInfoFixture().data.methods.wxpay, currency: 'USD' } } }))
    wrapper.unmount()
    const current = shallowMount(PaymentView, { global: { stubs: { AppLayout: { template: '<div><slot /></div>' }, Teleport: true, Transition: false } } })
    await flushPromises()
    current.getComponent(ProductCatalog).vm.$emit('select', { product, mode: 'solo' })
    await flushPromises()
    expect(current.get('button.btn-primary.w-full').attributes('disabled')).toBeDefined()
    current.unmount()
  })

  it.each(['solo', 'create', 'join'] as const)('preserves %s product/team context through token-only WeChat OAuth redirects', async mode => {
    vi.useRealTimers()
    appStoreState.setPublicSettings({ subscription_enabled: false })
    window.localStorage.clear()
    routeState.query = { tab: 'subscription', order_type: 'month_card', mode, product_id: '41', ...(mode === 'join' ? { team_code: team.code } : {}), wechat_resume_token: `token-${mode}` }
    getGroupBuyProducts.mockResolvedValue([product])
    getGroupBuyTeam.mockResolvedValue(team)
    getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({ subscription_usd_to_cny_rate: 7.2, balance_recharge_multiplier: 0.15 }))
    createOrder.mockReset().mockResolvedValue(oauthOrderFixture())
    const originalLocation = window.location
    const locationState = { href: 'http://localhost/purchase', origin: 'http://localhost' }
    Object.defineProperty(window, 'location', { configurable: true, value: locationState })
    let wrapper: ReturnType<typeof shallowMount> | undefined
    try {
      wrapper = shallowMount(PaymentView, { global: { stubs: { AppLayout: { template: '<div><slot /></div>' }, Teleport: true, Transition: false } } })
      await flushPromises()
      await flushPromises()
      expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({ order_type: 'month_card', product_id: 41, mode, wechat_resume_token: `token-${mode}`, team_code: mode === 'join' ? team.code : undefined }))
      const redirect = new URL(new URL(locationState.href, locationState.origin).searchParams.get('redirect')!, locationState.origin)
      expect(redirect.searchParams.get('tab')).toBe('group-buy')
      expect(redirect.searchParams.get('order_type')).toBe('month_card')
      expect(redirect.searchParams.get('mode')).toBe(mode)
      expect(redirect.searchParams.get('product_id')).toBe('41')
      expect(redirect.searchParams.get('team_code')).toBe(mode === 'join' ? team.code : null)
      if (mode === 'join') expect(wrapper.text()).toContain('¥188.00')
    } finally {
      wrapper?.unmount()
      Object.defineProperty(window, 'location', { configurable: true, value: originalLocation })
    }
  })
})

describe('PaymentView subscription feature flag', () => {
  afterEach(() => {
    appStoreState.setPublicSettings(undefined)
  })

  function tabLabels(wrapper: Awaited<ReturnType<typeof mountSubscriptionPlanList>>) {
    return wrapper
      .findAll('button')
      .map((button) => button.text())
      .filter((text) => text === 'payment.tabTopUp' || text === 'payment.tabSubscribe' || text === 'groupBuy.tab')
  }

  it('keeps the top-up / subscribe switcher when subscription_enabled is absent (opt-out default)', async () => {
    const wrapper = await mountSubscriptionPlanList(2)

    expect(tabLabels(wrapper)).toEqual(['payment.tabTopUp', 'payment.tabSubscribe', 'groupBuy.tab'])
    expect(wrapper.findAllComponents(SubscriptionPlanCard)).toHaveLength(2)
  })

  it('hides only the subscribe tab and ignores subscription links when subscriptions are disabled', async () => {
    appStoreState.setPublicSettings({ subscription_enabled: false })
    const wrapper = await mountSubscriptionPlanList(2)

    expect(tabLabels(wrapper)).toEqual(['payment.tabTopUp', 'groupBuy.tab'])
    expect(wrapper.findAllComponents(SubscriptionPlanCard)).toHaveLength(0)
    expect(wrapper.text()).toContain('payment.rechargeAccount')
  })

  it('keeps the month-card catalog when both official subscriptions and balance recharge are disabled', async () => {
    appStoreState.setPublicSettings({ subscription_enabled: false })
    const wrapper = await mountSubscriptionConfirm({ checkout: { balance_disabled: true } })

    expect(tabLabels(wrapper)).toEqual([])
    expect(wrapper.findAllComponents(SubscriptionPlanCard)).toHaveLength(0)
    expect(wrapper.text()).not.toContain('payment.confirmSubscription')
    expect(wrapper.text()).not.toContain('payment.rechargeAccount')
    expect(wrapper.findComponent(ProductCatalog).exists()).toBe(true)
    wrapper.unmount()
  })

  it('falls back from the subscribe tab to top-up when the flag flips off after mount', async () => {
    const wrapper = await mountSubscriptionPlanList(2)
    expect(wrapper.findAllComponents(SubscriptionPlanCard)).toHaveLength(2)

    appStoreState.setPublicSettings({ subscription_enabled: false })
    await flushPromises()

    expect(tabLabels(wrapper)).toEqual(['payment.tabTopUp', 'groupBuy.tab'])
    expect(wrapper.findAllComponents(SubscriptionPlanCard)).toHaveLength(0)
    expect(wrapper.text()).toContain('payment.rechargeAccount')
    wrapper.unmount()
  })

  it('keeps the group-buy flow when subscriptions are re-enabled', async () => {
    appStoreState.setPublicSettings({ subscription_enabled: false })
    const wrapper = await mountSubscriptionConfirm({ checkout: { balance_disabled: true } })
    expect(wrapper.findComponent(ProductCatalog).exists()).toBe(true)

    appStoreState.setPublicSettings({ subscription_enabled: true })
    await flushPromises()

    expect(wrapper.text()).not.toContain('payment.billingUnavailable')
    expect(wrapper.text()).not.toContain('payment.rechargeAccount')
    expect(wrapper.findComponent(ProductCatalog).exists()).toBe(true)
    expect(tabLabels(wrapper)).toEqual(['payment.tabSubscribe', 'groupBuy.tab'])
    wrapper.unmount()
  })
})
