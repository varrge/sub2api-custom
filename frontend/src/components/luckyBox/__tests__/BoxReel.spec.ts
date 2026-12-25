import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import BoxReel from '../BoxReel.vue'
import type { BoxDraw, BoxPrize } from '@/api/luckyBox'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const prizes: BoxPrize[] = Array.from({ length: 7 }, (_, index) => ({
  id: `p${index}`,
  name: `Prize ${index}`,
  type: 'balance',
  amount: index + 1,
  rarity: index === 0 ? 'legendary' : index <= 2 ? 'epic' : 'rare',
  weight: 1,
  probability: 100 / 7,
  weights: { low: 1, medium: 1, high: 1 },
  probabilities: { low: 100 / 7, medium: 100 / 7, high: 100 / 7 },
  displayText: '',
  icon: '',
  sortOrder: index,
}))

const draw = {
  id: 'fixed',
  prize: { ...prizes[6], name: 'Server-fixed result', amount: 99 },
  status: 'delivered',
} as BoxDraw

let view: VueWrapper<InstanceType<typeof BoxReel>> | undefined

beforeEach(() => {
  vi.useFakeTimers()
  vi.spyOn(window, 'matchMedia').mockReturnValue({ matches: false } as MediaQueryList)
})

afterEach(() => {
  view?.unmount()
  view = undefined
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

function mountReel(customPrizes = prizes) {
  view = mount(BoxReel, {
    props: { prizes: customPrizes, tier: 'low', waiting: false },
    global: { stubs: { Icon: true } },
  })
  return view
}

describe('BoxReel (F1 Macropad Matrix)', () => {
  it('renders 8 perimeter keycaps covering eligible prizes and lands on the authoritative server prize', async () => {
    const reel = mountReel()
    expect(reel.findAll('[data-testid="box-reel-item"]')).toHaveLength(8)

    const finished = reel.vm.play(draw)
    await flushPromises()

    const items = reel.findAll('[data-testid="box-reel-item"]')
    expect(items).toHaveLength(8)
    const fillers = items.filter((item) => item.attributes('data-target-prize') === undefined)
    expect(new Set(fillers.map((item) => item.get('.box-reel__item-name').text())).size).toBeGreaterThanOrEqual(6)
    expect(reel.get('[data-target-prize]').text()).toContain('Server-fixed result')
    expect(reel.get('[data-target-prize]').text()).toContain('99.00')

    await vi.advanceTimersByTimeAsync(5000)
    await finished

    expect(reel.get('[data-target-prize]').classes()).toContain('is-winner')
    const dimmed = items.filter((item) => item.classes().includes('is-dimmed'))
    expect(dimmed).toHaveLength(7)
  })

  it('places an authoritative prize onto the deck even when the campaign has more than 8 prizes', async () => {
    const largePool: BoxPrize[] = Array.from({ length: 12 }, (_, index) => ({
      id: `big-${index}`,
      name: `Big Prize ${index}`,
      type: 'balance',
      amount: index + 1,
      rarity: index < 2 ? 'legendary' : 'common',
      weight: 1,
      probability: 100 / 12,
      weights: { low: 1, medium: 1, high: 1 },
      probabilities: { low: 100 / 12, medium: 100 / 12, high: 100 / 12 },
      displayText: '',
      icon: '',
      sortOrder: index,
    }))
    const unlistedDraw = {
      id: 'd-unlisted',
      prize: { id: 'big-11', name: 'Hidden Server Prize', type: 'balance', amount: 42, rarity: 'epic' },
      status: 'delivered',
    } as BoxDraw

    const reel = mountReel(largePool)
    const finished = reel.vm.play(unlistedDraw)
    await flushPromises()

    expect(reel.get('[data-target-prize]').text()).toContain('Hidden Server Prize')
    expect(reel.get('[data-target-prize]').text()).toContain('42.00')

    await vi.advanceTimersByTimeAsync(5000)
    await finished

    expect(reel.get('[data-target-prize]').classes()).toContain('is-winner')
  })

  it('settles the pending animation when unmounted rather than stranding its caller', async () => {
    const reel = mountReel()
    const finished = vi.fn()
    void reel.vm.play(draw).then(finished)
    await flushPromises()
    reel.unmount()
    view = undefined
    await flushPromises()
    expect(finished).toHaveBeenCalledOnce()
    await vi.advanceTimersByTimeAsync(5700)
    expect(finished).toHaveBeenCalledOnce()
  })

  it('completes promptly and highlights the target under prefers-reduced-motion', async () => {
    vi.spyOn(window, 'matchMedia').mockReturnValue({ matches: true } as MediaQueryList)
    const reel = mountReel()
    const finished = reel.vm.play(draw)
    await flushPromises()
    await vi.advanceTimersByTimeAsync(100)
    await finished
    expect(reel.get('[data-target-prize]').classes()).toContain('is-winner')
  })

  it('still reveals the prize when audio initialization is blocked', async () => {
    vi.stubGlobal(
      'AudioContext',
      class {
        constructor() {
          throw new Error('Audio unavailable')
        }
      }
    )
    const reel = mountReel()
    await reel.get('[data-testid="box-reel-sound"]').setValue(true)
    expect(() => reel.vm.prepareSound()).not.toThrow()
    const finished = reel.vm.play(draw)
    await flushPromises()
    await vi.advanceTimersByTimeAsync(5000)
    await finished
    expect(reel.get('[data-target-prize]').classes()).toContain('is-winner')
  })
})
