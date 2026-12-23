export type HolidayTheme = 'default' | 'christmas' | 'new_year'

export const HOLIDAY_THEMES: readonly HolidayTheme[] = ['default', 'christmas', 'new_year'] as const

export const HOLIDAY_EFFECTS_MUTED_STORAGE_KEY = 'sub2api_holiday_effects_muted'

export function normalizeHolidayTheme(raw: unknown): HolidayTheme {
  if (typeof raw !== 'string') return 'default'
  switch (raw.trim().toLowerCase()) {
    case 'christmas':
      return 'christmas'
    case 'new_year':
    case 'new-year':
    case 'newyear':
      return 'new_year'
    default:
      return 'default'
  }
}

export function readHolidayEffectsMuted(): boolean {
  if (typeof window === 'undefined') return false
  try {
    return window.localStorage.getItem(HOLIDAY_EFFECTS_MUTED_STORAGE_KEY) === '1'
  } catch {
    return false
  }
}

export function writeHolidayEffectsMuted(muted: boolean): void {
  if (typeof window === 'undefined') return
  try {
    if (muted) {
      window.localStorage.setItem(HOLIDAY_EFFECTS_MUTED_STORAGE_KEY, '1')
    } else {
      window.localStorage.removeItem(HOLIDAY_EFFECTS_MUTED_STORAGE_KEY)
    }
  } catch {
    // Ignore storage quota/privacy-mode errors.
  }
}

export function applyHolidayThemeToDocument(theme: HolidayTheme, effectsMuted: boolean): void {
  if (typeof document === 'undefined') return
  const root = document.documentElement
  const normalized = normalizeHolidayTheme(theme)
  if (normalized === 'default') {
    delete root.dataset.holidayTheme
    delete root.dataset.holidayEffects
    return
  }
  root.dataset.holidayTheme = normalized
  if (effectsMuted) {
    root.dataset.holidayEffects = 'muted'
  } else {
    delete root.dataset.holidayEffects
  }
}
