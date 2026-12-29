import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import type { AgentBrandState } from '@/api/agent'
import AgentBrandCard from '../AgentBrandCard.vue'

const { getBrand, setBrand, showError, showSuccess } = vi.hoisted(() => ({
  getBrand: vi.fn(),
  setBrand: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('@/api/agent', () => ({ getBrand, setBrand }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string, params?: { reason?: string }) => (params?.reason ? `${key}:${params.reason}` : key) }),
}))

const live = {
  site_name: '代理站',
  site_logo: 'data:image/png;base64,AA==',
  contact_info: '微信 abc',
  doc_url: 'https://docs.example.com',
  announcement_title: '标题',
  announcement_content: '内容',
}
const submission = { id: 7, status: 'pending' as const, reject_reason: '', submitted_at: '2026-01-01T00:00:00Z', brand: { ...live, site_name: '新站名' } }

async function mountCard(props = { domain: 'shop.example.com', disabled: false }, state: AgentBrandState = { live, submission: null }) {
  getBrand.mockResolvedValue(state)
  const wrapper = mount(AgentBrandCard, { props })
  await flushPromises()
  return wrapper
}

describe('AgentBrandCard', () => {
  beforeEach(() => vi.clearAllMocks())

  it('显示已生效的品牌，修改后提交审核', async () => {
    const wrapper = await mountCard()
    const value = (id: string) => (wrapper.get(id).element as HTMLInputElement).value
    expect(wrapper.get('img').attributes('src')).toBe(live.site_logo)
    expect([value('#agent-contact-info'), value('#agent-doc-url')]).toEqual([live.contact_info, live.doc_url])
    expect(wrapper.text()).not.toContain('agent.brand.noDomain')
    expect(wrapper.find('[role="status"]').exists()).toBe(false)

    setBrand.mockResolvedValue({ live, submission })
    await wrapper.get('#agent-site-name').setValue('新站名')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(setBrand).toHaveBeenCalledWith({ ...live, site_name: '新站名' })
    expect(showSuccess).toHaveBeenCalledWith('agent.brand.submitted')
    expect(wrapper.get('[role="status"]').text()).toContain('agent.brand.pending.title')
    expect(value('#agent-site-name')).toBe('新站名')
  })

  it('改回已生效的内容时直接生效，不再提示待审核', async () => {
    const wrapper = await mountCard(undefined, { live, submission })
    setBrand.mockResolvedValue({ live, submission: null })
    await wrapper.get('#agent-site-name').setValue(live.site_name)
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(showSuccess).toHaveBeenCalledWith('agent.brand.saved')
    expect(wrapper.find('[role="status"]').exists()).toBe(false)
  })

  it('被驳回时显示原因，并保留被驳回的内容', async () => {
    const wrapper = await mountCard(undefined, { live, submission: { ...submission, status: 'rejected', reject_reason: '冒充主站' } })
    expect(wrapper.get('[role="status"]').text()).toContain('agent.brand.rejected.reason:冒充主站')
    expect((wrapper.get('#agent-site-name').element as HTMLInputElement).value).toBe('新站名')
  })

  it('保存失败时提示错误并保留已填内容', async () => {
    const wrapper = await mountCard()
    setBrand.mockRejectedValue(new Error('boom'))
    await wrapper.get('#agent-site-name').setValue('新站名')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(showError).toHaveBeenCalled()
    expect(showSuccess).not.toHaveBeenCalled()
    expect((wrapper.get('#agent-site-name').element as HTMLInputElement).value).toBe('新站名')
  })

  it('没绑域名时提醒，停用后不能修改', async () => {
    const wrapper = await mountCard({ domain: '', disabled: true })
    expect(wrapper.text()).toContain('agent.brand.noDomain')
    expect(wrapper.get('fieldset').attributes('disabled')).toBeDefined()
  })
})
