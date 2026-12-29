import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import AgentDomainCard from '../AgentDomainCard.vue'

const { getDomain, requestDomain, checkDomain, showError, showSuccess } = vi.hoisted(() => ({
  getDomain: vi.fn(),
  requestDomain: vi.fn(),
  checkDomain: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('@/api/agent', () => ({ getDomain, requestDomain, checkDomain }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: vi.fn() }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string) => key }),
}))

const unbound = { domain: '', pending_domain: '', txt_name: '', txt_value: '', target: '203.0.113.1', target_type: 'A' }
const pending = {
  ...unbound,
  pending_domain: 'shop.example.com',
  txt_name: '_sub2api.shop.example.com',
  txt_value: 'sub2api-verify=abc',
}

async function mountCard(binding: object) {
  getDomain.mockResolvedValue(binding)
  const wrapper = mount(AgentDomainCard, { props: { disabled: false } })
  await flushPromises()
  return wrapper
}

describe('AgentDomainCard', () => {
  beforeEach(() => vi.clearAllMocks())

  it('填域名后给出要添加的两条记录', async () => {
    const wrapper = await mountCard(unbound)
    requestDomain.mockResolvedValue(pending)
    await wrapper.get('#agent-domain').setValue(' shop.example.com ')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(requestDomain).toHaveBeenCalledWith('shop.example.com')
    const ownership = wrapper.get('[data-testid="agent-dns-ownership"]').text()
    expect(ownership).toContain('_sub2api.shop.example.com')
    expect(ownership).toContain('sub2api-verify=abc')
    const pointing = wrapper.get('[data-testid="agent-dns-pointing"]').text()
    expect(pointing).toContain('shop.example.com')
    expect(pointing).toContain('203.0.113.1')
    expect(wrapper.text()).not.toContain('agent.domain.replaceHint')
  })

  it('没查到验证记录时保持待验证', async () => {
    const wrapper = await mountCard({ ...pending, domain: 'old.example.com' })
    expect(wrapper.text()).toContain('agent.domain.replaceHint')
    checkDomain.mockResolvedValue({ ...pending, txt_verified: false, pointed: false, resolved_ips: ['198.51.100.7'] })
    await wrapper.get('.btn-primary').trigger('click')
    await flushPromises()

    expect(showError).toHaveBeenCalledWith('agent.domain.txtMissing')
    expect(wrapper.emitted('activated')).toBeUndefined()
    expect(wrapper.find('[data-testid="agent-dns-ownership"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="agent-dns-pointing"]').text()).toContain('agent.domain.pointedElsewhere')
  })

  it('验证通过后切换为已绑定并通知父组件', async () => {
    const wrapper = await mountCard(pending)
    checkDomain.mockResolvedValue({ ...unbound, domain: 'shop.example.com', txt_verified: true, pointed: true, resolved_ips: ['203.0.113.1'] })
    await wrapper.get('.btn-primary').trigger('click')
    await flushPromises()

    expect(showSuccess).toHaveBeenCalledOnce()
    expect(wrapper.emitted('activated')).toHaveLength(1)
    expect(wrapper.find('[data-testid="agent-dns-ownership"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('shop.example.com')
  })
})
