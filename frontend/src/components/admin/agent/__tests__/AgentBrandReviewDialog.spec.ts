import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import type { AgentBrandReview } from '@/api/admin/agents'
import AgentBrandReviewDialog from '../AgentBrandReviewDialog.vue'

const { approveBrand, rejectBrand, showError, showSuccess } = vi.hoisted(() => ({
  approveBrand: vi.fn(),
  rejectBrand: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('@/api/admin/agents', () => ({ default: { approveBrand, rejectBrand } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string) => key }),
}))

const live = {
  site_name: '旧站名',
  site_logo: '',
  contact_info: '微信 abc',
  doc_url: '',
  announcement_title: '',
  announcement_content: '',
}
const review: AgentBrandReview = {
  id: 7,
  agent_id: 3,
  email: 'agent@example.com',
  domain: 'shop.example.com',
  status: 'pending',
  reject_reason: '',
  submitted_at: '2026-01-01T00:00:00Z',
  live,
  brand: {
    ...live,
    site_name: '新站名',
    site_logo: 'data:image/png;base64,AA==',
    announcement_title: '公告',
    announcement_content: '[官网](https://evil.example)<img src=x>',
  },
}

const mountDialog = () =>
  mount(AgentBrandReviewDialog, {
    props: { reviews: [review] },
    global: { stubs: { BaseDialog: { template: '<div><slot /></div>' } } },
  })
const button = (wrapper: ReturnType<typeof mountDialog>, text: string) => wrapper.findAll('button').find((b) => b.text() === text)!

describe('AgentBrandReviewDialog', () => {
  beforeEach(() => vi.clearAllMocks())

  it('只列出有改动的内容，公告按原文显示', () => {
    const wrapper = mountDialog()
    const rows = wrapper.findAll('tbody tr').map((row) => row.text())
    expect(rows).toHaveLength(4)
    expect(rows[0]).toContain('旧站名')
    expect(rows[0]).toContain('新站名')
    expect(wrapper.text()).not.toContain('微信 abc')
    expect(wrapper.text()).toContain('[官网](https://evil.example)<img src=x>')
    expect(wrapper.findAll('img').map((img) => img.attributes('src'))).toEqual([review.brand.site_logo])
  })

  it('通过后通知页面刷新', async () => {
    approveBrand.mockResolvedValue(undefined)
    const wrapper = mountDialog()
    await button(wrapper, 'admin.agents.brandReview.approve').trigger('click')
    await flushPromises()
    expect(approveBrand).toHaveBeenCalledWith(7)
    expect(showSuccess).toHaveBeenCalledWith('admin.agents.brandReview.approved')
    expect(wrapper.emitted('reviewed')).toHaveLength(1)
  })

  it('驳回必须写原因', async () => {
    rejectBrand.mockResolvedValue(undefined)
    const wrapper = mountDialog()
    await button(wrapper, 'admin.agents.brandReview.reject').trigger('click')
    expect(button(wrapper, 'admin.agents.brandReview.confirmReject').attributes('disabled')).toBeDefined()
    await wrapper.get('textarea').setValue('冒充主站')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(rejectBrand).toHaveBeenCalledWith(7, '冒充主站')
    expect(wrapper.emitted('reviewed')).toHaveLength(1)
  })

  it('代理又提交了新内容时提示，并刷新列表', async () => {
    approveBrand.mockRejectedValue({ reason: 'AGENT_BRAND_REVIEW_STALE' })
    const wrapper = mountDialog()
    await button(wrapper, 'admin.agents.brandReview.approve').trigger('click')
    await flushPromises()
    expect(showError).toHaveBeenCalled()
    expect(showSuccess).not.toHaveBeenCalled()
    expect(wrapper.emitted('reviewed')).toHaveLength(1)
  })
})
