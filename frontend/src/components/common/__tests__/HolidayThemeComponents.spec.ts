import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { useAppStore } from '@/stores/app'
import HolidayEffectsToggle from '@/components/common/HolidayEffectsToggle.vue'
import HolidayHeaderAccent from '@/components/common/HolidayHeaderAccent.vue'
import HolidayLogoAccent from '@/components/common/HolidayLogoAccent.vue'
import HolidayEffects from '@/components/common/HolidayEffects.vue'

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

describe('Holiday theme UI components', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    delete document.documentElement.dataset.holidayTheme
    delete document.documentElement.dataset.holidayEffects
  })

  afterEach(() => {
    localStorage.clear()
    delete document.documentElement.dataset.holidayTheme
    delete document.documentElement.dataset.holidayEffects
  })

  it('renders nothing when holiday theme is default', () => {
    const toggle = mount(HolidayEffectsToggle)
    const header = mount(HolidayHeaderAccent)
    const logo = mount(HolidayLogoAccent)
    const effects = mount(HolidayEffects)

    expect(toggle.find('[data-testid="holiday-effects-toggle"]').exists()).toBe(false)
    expect(header.find('[data-testid="holiday-header-accent"]').exists()).toBe(false)
    expect(logo.find('[data-testid="holiday-logo-accent"]').exists()).toBe(false)
    expect(effects.find('[data-testid="holiday-effects-canvas"]').exists()).toBe(false)
  })

  it('renders christmas accents and allows users to mute festive effects locally', async () => {
    const appStore = useAppStore()
    appStore.setHolidayThemePreview('christmas')

    const toggle = mount(HolidayEffectsToggle)
    const header = mount(HolidayHeaderAccent)
    const logo = mount(HolidayLogoAccent)
    const effects = mount(HolidayEffects)

    const btn = toggle.find('[data-testid="holiday-effects-toggle"]')
    expect(btn.exists()).toBe(true)
    expect(btn.attributes('aria-pressed')).toBe('true')
    expect(header.find('[data-testid="holiday-header-accent"]').attributes('data-theme')).toBe('christmas')
    expect(logo.find('[data-testid="holiday-logo-accent"]').attributes('data-theme')).toBe('christmas')
    expect(effects.find('[data-testid="holiday-effects-canvas"]').attributes('data-theme')).toBe('christmas')

    await btn.trigger('click')
    expect(appStore.holidayEffectsMuted).toBe(true)
    expect(btn.attributes('aria-pressed')).toBe('false')
    expect(effects.find('[data-testid="holiday-effects-canvas"]').exists()).toBe(false)
  })

  it('renders new_year accents when new_year theme is active', () => {
    const appStore = useAppStore()
    appStore.setHolidayThemePreview('new_year')

    const header = mount(HolidayHeaderAccent)
    const logo = mount(HolidayLogoAccent)
    const effects = mount(HolidayEffects)

    expect(header.find('[data-testid="holiday-header-accent"]').attributes('data-theme')).toBe('new_year')
    expect(logo.find('[data-testid="holiday-logo-accent"]').attributes('data-theme')).toBe('new_year')
    expect(effects.find('[data-testid="holiday-effects-canvas"]').attributes('data-theme')).toBe('new_year')
  })
})
