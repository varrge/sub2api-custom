import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, RouterLinkStub, shallowMount } from '@vue/test-utils'
import GroupBuyHallView from '../GroupBuyHallView.vue'
import TeamCard from '../TeamCard.vue'
import { groupBuyAPI } from '@/api/groupBuy'
import type { GroupBuyTeam } from '@/types/groupBuy'

vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<div><slot /></div>' } }))
const route = vi.hoisted(() => ({ query: {} as Record<string, string> }))
const push = vi.hoisted(() => vi.fn())
const replace = vi.hoisted(() => vi.fn())
vi.mock('vue-router', () => ({ useRoute: () => route, useRouter: () => ({ push, replace }) }))
vi.mock('vue-i18n', async () => ({ ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'), useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn(), showError: vi.fn() }) }))
vi.mock('@/api/groupBuy', () => ({ groupBuyAPI: { teams: vi.fn(), team: vi.fn(), products: vi.fn(), announcement: vi.fn() } }))
const team = { id: 1, code: 'REAL-TEAM', status: 'recruiting', joined: false, closes_at: '2099-01-01T00:00:00Z', member_count: 4, product: { group_id: 10, group_name: 'Real group', max_members: 10 } } as GroupBuyTeam
const options = { global: { stubs: { AppLayout: { template: '<div><slot /></div>' }, RouterLink: { props: ['to'], template: '<a :href="to.path" :data-group="to.query?.group"><slot /></a>' } } } }
beforeEach(() => {
  route.query = {}
  vi.clearAllMocks()
  vi.mocked(groupBuyAPI.products).mockResolvedValue([])
  vi.mocked(groupBuyAPI.announcement).mockResolvedValue({content: ''})
})

describe('hall live data and share links', () => {
  it('carries an on-sale group without active teams into checkout and ignores a stale team lookup', async () => {
    vi.mocked(groupBuyAPI.teams).mockResolvedValue([team])
    vi.mocked(groupBuyAPI.products).mockResolvedValue([
      { ...team.product, group_id: 12, group_name: 'New group', for_sale: true },
      { ...team.product, group_id: 13, group_name: 'Retired', for_sale: false }
    ])
    let finish!: (value: GroupBuyTeam) => void
    vi.mocked(groupBuyAPI.team).mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const view = shallowMount(GroupBuyHallView, options)
    await flushPromises()
    expect(view.text()).not.toContain('Retired')
    await view.get('form input').setValue(team.code)
    await view.get('form').trigger('submit')
    await view.findAll('[aria-pressed]').find(tab => tab.text() === 'New group (0)')!.trigger('click')
    finish(team)
    await flushPromises()
    expect(view.findComponent(TeamCard).exists()).toBe(false)
    expect(view.get('[data-testid="hall-purchase-cta"]').attributes('data-group')).toBe('12')
    expect(replace).not.toHaveBeenCalled()
    view.unmount()
  })
  it('keeps groups with products but no teams available for starting a team', async () => {
    vi.mocked(groupBuyAPI.teams).mockResolvedValue([team])
    vi.mocked(groupBuyAPI.products).mockResolvedValueOnce([
      { ...team.product, group_id: 20, group_name: 'Other pool', for_sale: true },
      { ...team.product, group_id: 30, group_name: 'Hidden pool', for_sale: false },
    ])
    const wrapper = shallowMount(GroupBuyHallView, { global: { stubs: { AppLayout: options.global.stubs.AppLayout, RouterLink: RouterLinkStub } } })
    await flushPromises()
    const filters = wrapper.findAll('.gb-tab')
    expect(filters.map(button => button.text())).toEqual(['groupBuy.allGroups (1)', 'Other pool (0)', 'Real group (1)'])
    await filters[1].trigger('click')
    expect(wrapper.findComponent(TeamCard).exists()).toBe(false)
    expect(wrapper.getComponent(RouterLinkStub).props('to')).toEqual({ path: '/purchase', query: { tab: 'group-buy', group: '20' } })
    wrapper.unmount()
  })
  it('ignores a late team lookup after the user returns to a group filter', async () => {
    vi.mocked(groupBuyAPI.teams).mockResolvedValue([team])
    let finish!: (result: GroupBuyTeam) => void
    vi.mocked(groupBuyAPI.team).mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const wrapper = shallowMount(GroupBuyHallView, options)
    await flushPromises()
    await wrapper.get('input').setValue('OLD-TEAM')
    await wrapper.get('form').trigger('submit')
    await wrapper.findAll('.gb-tab')[1].trigger('click')
    finish({ ...team, code: 'OLD-TEAM' })
    await flushPromises()
    expect(wrapper.getComponent(TeamCard).props('team').code).toBe('REAL-TEAM')
    expect(replace).not.toHaveBeenCalledWith({ query: { team_code: 'OLD-TEAM' } })
    wrapper.unmount()
  })
  it('removes full and expired teams from recruitment and forwards selected team to existing checkout', async () => {
    vi.mocked(groupBuyAPI.teams).mockResolvedValue([team, { ...team, id: 2, status: 'full' }, { ...team, id: 3, closes_at: '2000-01-01T00:00:00Z' }])
    const wrapper = shallowMount(GroupBuyHallView, options)
    await flushPromises()
    expect(wrapper.findAllComponents(TeamCard)).toHaveLength(1)
    wrapper.getComponent(TeamCard).vm.$emit('join', team)
    expect(push).toHaveBeenCalledWith({ path: '/purchase', query: { tab: 'group-buy', mode: 'join', team_code: team.code } })
    wrapper.unmount()
  })
  it('keeps closed team details available from an existing share link', async () => {
    route.query = { team_code: 'CLOSED-TEAM' }
    vi.mocked(groupBuyAPI.teams).mockResolvedValue([])
    vi.mocked(groupBuyAPI.team).mockResolvedValue({ ...team, code: 'CLOSED-TEAM', status: 'closed' })
    const wrapper = shallowMount(GroupBuyHallView, options)
    await flushPromises()
    expect(groupBuyAPI.team).toHaveBeenCalledWith('CLOSED-TEAM')
    expect(wrapper.getComponent(TeamCard).props('team').status).toBe('closed')
    wrapper.unmount()
  })
  it('distinguishes an unavailable service from an empty hall', async () => {
    vi.mocked(groupBuyAPI.teams).mockRejectedValue(new Error('offline'))
    const wrapper = shallowMount(GroupBuyHallView, options)
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('groupBuy.loadFailed')
    expect(wrapper.text()).not.toContain('groupBuy.noTeams')
    wrapper.unmount()
  })
})

it('renders custom announcement as escaped multiline text and reloads the default after reset', async () => {
  vi.mocked(groupBuyAPI.teams).mockResolvedValue([])
  vi.mocked(groupBuyAPI.announcement).mockResolvedValue({content: '公告\n<script>alert(1)</script>'})
  const wrapper = shallowMount(GroupBuyHallView, options)
  await flushPromises()
  expect(wrapper.get('.gb-notice-info').text()).toContain('公告\n<script>alert(1)</script>')
  expect(wrapper.find('script').exists()).toBe(false)
  vi.mocked(groupBuyAPI.announcement).mockResolvedValue({content: ''})
  await wrapper.get('button').trigger('click')
  await flushPromises()
  expect(wrapper.get('.gb-notice-info').text()).toContain('groupBuy.subtitle')
  expect(wrapper.get('.gb-notice-info').text()).toContain('groupBuy.rules')
  wrapper.unmount()
})
it('keeps team browsing available when announcement loading fails', async () => {
  vi.mocked(groupBuyAPI.announcement).mockRejectedValue(new Error('offline'))
  vi.mocked(groupBuyAPI.teams).mockResolvedValue([team])
  const wrapper = shallowMount(GroupBuyHallView, options)
  await flushPromises()
  expect(wrapper.findAllComponents(TeamCard)).toHaveLength(1)
  expect(wrapper.get('.gb-notice-info').text()).toContain('groupBuy.rules')
  wrapper.unmount()
})
