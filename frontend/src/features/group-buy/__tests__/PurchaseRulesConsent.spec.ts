import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, shallowMount } from '@vue/test-utils'
import PurchaseRulesConsent from '../PurchaseRulesConsent.vue'
import RulesReadDialog from '../RulesReadDialog.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
enableAutoUnmount(afterEach)
const first = { id: 'terms', version: 't1', title: 'Terms', content: 'Terms' }
const last = { id: 'refund', version: 'r1', title: 'Refund', content: 'Refund' }
const read = { read_at: '2026-12-14T01:00:00Z' }
function setup() {
  const view = shallowMount(PurchaseRulesConsent, {
    props: { documents: [first, last], publication: 1, loading: false, error: '', modelValue: false },
  })
  return { view, dialog: view.getComponent(RulesReadDialog), checkbox: view.get<HTMLInputElement>('input') }
}

describe('guided month-card consent', () => {
  it('waits for server receipts before advancing and only accepts after the explicit final confirmation', async () => {
    const { view, dialog, checkbox } = setup()
    await checkbox.setValue(true)
    expect(checkbox.element.checked).toBe(false)
    expect(dialog.props('document')).toEqual(first)
    expect(dialog.props('confirmLabel')).toBeUndefined()
    dialog.vm.$emit('confirm', first)
    expect(view.emitted('read')).toEqual([[first]])
    await view.setProps({ readingId: 'terms' })
    expect(dialog.props('document')).toEqual(first)
    await view.setProps({ documents: [{ ...first, ...read }, last], readingId: '' })
    expect(dialog.props('document')).toEqual(last)
    expect(dialog.props('confirmLabel')).toBe('groupBuy.readAndAgree')
    expect(view.emitted('update:modelValue')).toBeUndefined()
    dialog.vm.$emit('confirm', last)
    await view.setProps({ readingId: 'refund' })
    expect(view.emitted('update:modelValue')).toBeUndefined()
    await view.setProps({ documents: [{ ...first, ...read }, { ...last, ...read }], readingId: '' })
    expect(dialog.props('document')).toBeNull()
    expect(view.emitted('update:modelValue')).toEqual([[true]])
  })

  it.each(['direct', 'close', 'republish', 'failed'] as const)('does not consent after %s', async action => {
    const { view, dialog, checkbox } = setup()
    await view.setProps({ documents: [last] })
    if (action === 'direct') await view.get('button.gb-rules-link').trigger('click')
    else await checkbox.setValue(true)
    dialog.vm.$emit('confirm', last)
    await view.setProps({ readingId: 'refund' })
    if (action === 'close') dialog.vm.$emit('close')
    if (action === 'failed') await view.setProps({ error: 'offline', readingId: '' })
    else await view.setProps({ documents: [{ ...last, ...read }], publication: action === 'republish' ? 2 : 1, readingId: '' })
    expect(view.emitted('update:modelValue')).toBeUndefined()
  })
})
