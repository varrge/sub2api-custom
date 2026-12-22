import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import zh from '@/i18n/locales/zh/channelMonitorV2'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import ChannelStatusV2View from '../ChannelStatusV2View.vue'

const { get } = vi.hoisted(() => ({ get: vi.fn() }))
vi.mock('@/api/client', () => ({ apiClient: { get } }))
enableAutoUnmount(afterEach)

const coverage = {
  requested_start: '2026-12-22T00:00:00Z', requested_end: '2026-12-22T01:30:00Z',
  data_through: '2026-12-22T01:28:00Z', bucket_seconds: 300, coverage_complete: true,
}
const health = { overall: 'healthy', error_rate: 'healthy', ttft: 'healthy', score: 95 }
// User responses hide absolute counts, even for busy groups.
const metrics = { request_count: 0, error_rate: 0.005, cache_rate: 0.887, ttft: { p50_ms: 2100 }, duration: {} }
const group = { platform: 'anthropic', group_id: 7, group_name: 'CC 特惠', metrics, health,
  buckets: [{ bucket_start: '2026-12-22T00:05:00Z', metrics, health }] }

async function openView(query = '', enterprise = false) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/monitor', component: ChannelStatusV2View }, { path: '/model-plaza', component: {} }],
  })
  await router.push(`/monitor${query}`)
  const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh }, missingWarn: false, fallbackWarn: false })
  const pinia = createPinia()
  useAuthStore(pinia).$patch({ user: { id: 9, account_type: enterprise ? 'enterprise' : 'personal' } })
  useAppStore(pinia).$patch({ cachedPublicSettings: { server_utc_offset: '+08:00' } })
  const wrapper = mount(ChannelStatusV2View, { global: {
    plugins: [pinia, router, i18n],
    stubs: { AppLayout: { template: '<main><slot /></main>' }, MonitorTrendChart: true },
  } })
  await flushPromises()
  return { wrapper, router }
}

beforeEach(() => {
  get.mockImplementation(async (url: string) => {
    if (url.endsWith('/snapshot')) return { data: { coverage, health, metrics, config: { refresh_interval_seconds: 60 } } }
    if (url.endsWith('/matrix')) return { data: { coverage, group_by: 'platform_group', items: [
      group, { ...group, group_id: 8, group_name: '备用', buckets: [], metrics: { ...metrics, error_rate: 0 } },
    ] } }
    if (url === '/groups/available') return { data: [7, 8].map(id => ({
      id, rate_multiplier: 1, temporary_rate_enabled: true, temporary_rate_multiplier: 0.2,
      temporary_rate_starts_at: '2026-12-21T00:00:00Z', temporary_rate_ends_at: '2026-12-23T00:00:00Z',
      subscription_type: 'subscription', peak_rate_enabled: true, peak_rate_multiplier: 2,
      peak_start: '14:00', peak_end: '17:00',
    })) }
    if (url === '/groups/rates') return { data: { 7: 0.35 } }
    if (url === '/groups/enterprise-rates') return { data: { 7: 0.125 } }
    if (url === '/group-evaluations') return { data: { items: [
      { group_id: 7, group_name: 'CC 特惠', enabled: true, summary: { latest_score: 96, latest_status: 'done' } },
      { group_id: 8, group_name: '备用', enabled: false },
    ] } }
    if (url === '/group-evaluations/7') return { data: {
      group: { group_id: 7, enabled: true, group_name: 'CC 特惠', model: 'claude-test' }, records: [],
    } }
    if (url.startsWith('/groups/')) return { data: {} }
    return { data: { items: [] } }
  })
})

describe('channel status cards', () => {
  afterEach(() => vi.useRealTimers())
  it('applies subscription peak pricing to personal and promo rates, never to explicit enterprise prices', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-12-22T06:00:00Z'))
    const personal = await openView()
    expect(personal.wrapper.get('article').text()).toContain('0.70x')
    const enterprise = await openView('', true)
    expect(enterprise.wrapper.get('article').text()).toContain('0.125x')
    expect(enterprise.wrapper.findAll('article')[1].text()).toContain('0.40x')
  })
  it('defaults to group cards and distinguishes private counts from an empty group', async () => {
    const { wrapper } = await openView()
    const cards = wrapper.findAll('article')
    expect(cards).toHaveLength(2)
    expect(cards[0].text()).toContain('CC 特惠')
    expect(cards[0].text()).toContain('88.7%')
    expect(cards[0].text()).toContain('99.5%')
    expect(cards[0].text()).toContain('2.1s')
    expect(cards[1].text()).toContain('暂无数据')
    expect(cards[1].text()).not.toContain('100.0%')
  })
  it('aligns 18 intervals, exposes missing slots and opens only authorized audit history', async () => {
    const { wrapper } = await openView()
    const [first, second] = wrapper.findAll('article')
    const intervals = first.findAll('button[aria-label*="08:"]')
    expect(first.findAll('button[aria-label*=":"]')).toHaveLength(18)
    expect(intervals[0].attributes('aria-label')).toContain('无流量')
    await intervals[1].trigger('click')
    expect(first.get('[role="tooltip"]').text()).toContain('99.5%')
    expect(second.text()).not.toContain('降智检测')
    const button = first.findAll('button').find(item => item.text().includes('降智检测'))!
    expect(button.text()).toContain('96 分')
    await button.trigger('click')
    await flushPromises()
    expect(document.body.textContent).toContain('claude-test')
  })
  it('ignores view selectors in legacy links and keeps time filters available', async () => {
    const { wrapper, router } = await openView('?trend_view=line&group_by=platform&health_mode=ttft&range=7d')
    expect(wrapper.findAll('article')).toHaveLength(2)
    expect(wrapper.findAll('button').map(button => button.text())).not.toEqual(
      expect.arrayContaining(['卡片视图', '趋势曲线', '脉冲矩阵'])
    )
    const ranges = wrapper.get('[aria-label="时间范围"]').findAll('button')
    expect(ranges[2].attributes('aria-pressed')).toBe('true')
    await ranges[1].trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.range).toBe('24h')
    expect(router.currentRoute.value.query.trend_view).toBeUndefined()
  })
  it('follows the saved admin view on refresh even when a link requests cards', async () => {
    vi.useFakeTimers()
    const previous = get.getMockImplementation()!
    let displayView = 'pulse'
    get.mockImplementation((url: string) => url.endsWith('/snapshot')
      ? { data: { coverage, health, metrics, config: { display_view: displayView, refresh_interval_seconds: 60 } } }
      : previous(url))
    const { wrapper } = await openView('?trend_view=cards')
    expect(wrapper.find('article').exists()).toBe(false)
    expect(wrapper.text()).toContain('可用性趋势')
    displayView = 'line'
    await vi.advanceTimersByTimeAsync(60000)
    await flushPromises()
    expect(wrapper.find('monitor-trend-chart-stub').exists()).toBe(true)
    expect(wrapper.text()).not.toContain('可用性趋势')
    displayView = 'cards'
    await vi.advanceTimersByTimeAsync(60000)
    await flushPromises()
    expect(wrapper.findAll('article')).toHaveLength(2)
  })
  it('shows one shared countdown and refreshes the displayed metrics on schedule', async () => {
    vi.useFakeTimers()
    const { wrapper } = await openView()
    await vi.advanceTimersByTimeAsync(2000)
    expect(wrapper.text()).toContain('58 秒后刷新')
    const previous = get.getMockImplementation()!
    get.mockImplementation((url: string) => url.endsWith('/matrix')
      ? { data: { coverage, group_by: 'platform_group', items: [{ ...group, group_name: '更新后的分组' }] } }
      : previous(url))
    await vi.advanceTimersByTimeAsync(58000)
    await flushPromises()
    expect(wrapper.get('article').text()).toContain('更新后的分组')
  })
})
