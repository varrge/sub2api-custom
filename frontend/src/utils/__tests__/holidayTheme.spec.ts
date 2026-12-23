import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import {
  HOLIDAY_EFFECTS_MUTED_STORAGE_KEY,
  applyHolidayThemeToDocument,
  normalizeHolidayTheme,
  readHolidayEffectsMuted,
  writeHolidayEffectsMuted
} from '@/utils/holidayTheme'
import { useAppStore } from '@/stores/app'

describe('holidayTheme utilities and appStore integration', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    delete document.documentElement.dataset.holidayTheme
    delete document.documentElement.dataset.holidayEffects
    delete (window as { __APP_CONFIG__?: unknown }).__APP_CONFIG__
  })

  afterEach(() => {
    localStorage.clear()
    delete document.documentElement.dataset.holidayTheme
    delete document.documentElement.dataset.holidayEffects
    delete (window as { __APP_CONFIG__?: unknown }).__APP_CONFIG__
  })

  it('normalizes holiday theme values safely', () => {
    expect(normalizeHolidayTheme(undefined)).toBe('default')
    expect(normalizeHolidayTheme('')).toBe('default')
    expect(normalizeHolidayTheme('unknown')).toBe('default')
    expect(normalizeHolidayTheme('christmas')).toBe('christmas')
    expect(normalizeHolidayTheme('  CHRISTMAS ')).toBe('christmas')
    expect(normalizeHolidayTheme('new_year')).toBe('new_year')
    expect(normalizeHolidayTheme('new-year')).toBe('new_year')
    expect(normalizeHolidayTheme('newyear')).toBe('new_year')
  })

  it('applies and clears data attributes on documentElement', () => {
    applyHolidayThemeToDocument('christmas', false)
    expect(document.documentElement.dataset.holidayTheme).toBe('christmas')
    expect(document.documentElement.dataset.holidayEffects).toBeUndefined()

    applyHolidayThemeToDocument('new_year', true)
    expect(document.documentElement.dataset.holidayTheme).toBe('new_year')
    expect(document.documentElement.dataset.holidayEffects).toBe('muted')

    applyHolidayThemeToDocument('default', true)
    expect(document.documentElement.dataset.holidayTheme).toBeUndefined()
    expect(document.documentElement.dataset.holidayEffects).toBeUndefined()
  })

  it('persists local holiday effects mute preference', () => {
    expect(readHolidayEffectsMuted()).toBe(false)
    writeHolidayEffectsMuted(true)
    expect(localStorage.getItem(HOLIDAY_EFFECTS_MUTED_STORAGE_KEY)).toBe('1')
    expect(readHolidayEffectsMuted()).toBe(true)

    writeHolidayEffectsMuted(false)
    expect(localStorage.getItem(HOLIDAY_EFFECTS_MUTED_STORAGE_KEY)).toBeNull()
    expect(readHolidayEffectsMuted()).toBe(false)
  })

  it('hydrates holiday_theme from window.__APP_CONFIG__ and supports live preview + local mute', () => {
    (window as { __APP_CONFIG__?: Record<string, unknown> }).__APP_CONFIG__ = {
      site_name: 'Festive Site',
      holiday_theme: 'christmas'
    }

    const appStore = useAppStore()
    expect(appStore.initFromInjectedConfig()).toBe(true)
    expect(appStore.holidayTheme).toBe('christmas')
    expect(appStore.effectiveHolidayTheme).toBe('christmas')
    expect(appStore.holidayEffectsActive).toBe(true)
    expect(document.documentElement.dataset.holidayTheme).toBe('christmas')

    appStore.setHolidayThemePreview('new_year')
    expect(appStore.effectiveHolidayTheme).toBe('new_year')
    expect(document.documentElement.dataset.holidayTheme).toBe('new_year')

    appStore.toggleHolidayEffectsMuted()
    expect(appStore.holidayEffectsMuted).toBe(true)
    expect(appStore.holidayEffectsActive).toBe(false)
    expect(document.documentElement.dataset.holidayEffects).toBe('muted')

    appStore.clearHolidayThemePreview()
    expect(appStore.effectiveHolidayTheme).toBe('christmas')
    expect(document.documentElement.dataset.holidayTheme).toBe('christmas')
  })
})
