import { computed, onUnmounted, ref, watch } from 'vue'
import type { BoxCardTier, BoxDraw, BoxPrize, BoxRarity } from '@/api/luckyBox'

export type ReelPrize = NonNullable<BoxDraw['prize']> & Partial<Pick<BoxPrize, 'icon' | 'probabilities' | 'probability' | 'displayText'>>

export interface MatrixSlot {
  slotIndex: number
  prize: ReelPrize
  target: boolean
}

// Clockwise perimeter slot indices in a 3x3 grid (index 4 is the center launch key)
export const MATRIX_RING_GRID_INDICES = [0, 1, 2, 5, 8, 7, 6, 3] as const
export const MATRIX_SLOT_COUNT = 8

const RARITY_RANK: Record<BoxRarity, number> = {
  legendary: 4,
  epic: 3,
  rare: 2,
  common: 1,
}

const PRE_WAVE_MS = 240
const WINNER_HOLD_MS = 620
const REDUCED_FINISH_MS = 60

export function useBoxReel(prizes: () => BoxPrize[], tier: () => BoxCardTier) {
  const slots = ref<MatrixSlot[]>([])
  const running = ref(false)
  const revealed = ref(false)
  const soundEnabled = ref(false)
  const activeSlot = ref<number | null>(null)
  const trailSlots = ref<number[]>([])
  const compressedSlots = ref<number[]>([])
  const winnerSlot = ref<number | null>(null)
  const launchPressed = ref(false)

  let timers: ReturnType<typeof setTimeout>[] = []
  let resolvePlay: (() => void) | undefined
  let disposed = false
  let audio: AudioContext | undefined
  let canCelebrate = false
  let onCelebrateCallback: ((slotIndex: number, rarity: BoxRarity) => void) | undefined

  const eligiblePool = computed(() => {
    const list = prizes()
    const currentTier = tier()
    const weighted = list.filter((prize) => (prize.weights?.[currentTier] ?? prize.weight) > 0)
    return weighted.length > 0 ? weighted : list
  })

  const buildIdleSlots = (): MatrixSlot[] => {
    const pool = eligiblePool.value
    if (pool.length === 0) return []

    // When > 8 prizes exist, showcase the 8 most distinctive prizes (prioritizing sortOrder while ensuring top rarities appear)
    let picked: BoxPrize[]
    if (pool.length <= MATRIX_SLOT_COUNT) {
      picked = pool
    } else {
      const byRarity = [...pool].sort((a, b) => RARITY_RANK[b.rarity] - RARITY_RANK[a.rarity] || a.sortOrder - b.sortOrder)
      const featuredIds = new Set(byRarity.slice(0, MATRIX_SLOT_COUNT).map((p) => p.id))
      picked = pool.filter((p) => featuredIds.has(p.id)).slice(0, MATRIX_SLOT_COUNT)
    }

    return Array.from({ length: MATRIX_SLOT_COUNT }, (_, slotIndex) => ({
      slotIndex,
      prize: picked[slotIndex % picked.length],
      target: false,
    }))
  }

  const clearTimers = () => {
    timers.forEach((id) => clearTimeout(id))
    timers = []
  }

  const schedule = (fn: () => void, ms: number) => {
    const id = setTimeout(fn, ms)
    timers.push(id)
  }

  const resetVisuals = () => {
    activeSlot.value = null
    trailSlots.value = []
    compressedSlots.value = []
    winnerSlot.value = null
    launchPressed.value = false
    revealed.value = false
  }

  const syncIdle = () => {
    if (running.value) return
    slots.value = buildIdleSlots()
    resetVisuals()
  }

  watch([prizes, tier], syncIdle, { immediate: true })

  const prepareSound = () => {
    if (!soundEnabled.value || typeof window.AudioContext !== 'function') return
    try {
      audio ??= new AudioContext()
      void audio.resume().catch(() => {})
    } catch {
      // Audio is optional; a blocked device must never interrupt a draw.
    }
  }

  const toggleSound = () => {
    soundEnabled.value = !soundEnabled.value
    prepareSound()
    if (soundEnabled.value) {
      playTone(640, 0.045, 0, 0.022, 'sine')
    } else {
      void audio?.suspend().catch(() => {})
    }
  }

  const playTone = (
    frequency: number,
    duration = 0.032,
    delay = 0,
    volume = 0.026,
    type: OscillatorType = 'triangle',
    slideTo?: number
  ) => {
    if (!soundEnabled.value || !audio || audio.state !== 'running') return
    try {
      const oscillator = audio.createOscillator()
      const gain = audio.createGain()
      const at = audio.currentTime + delay
      oscillator.type = type
      oscillator.frequency.setValueAtTime(frequency, at)
      if (slideTo) oscillator.frequency.exponentialRampToValueAtTime(slideTo, at + duration)
      gain.gain.setValueAtTime(volume, at)
      gain.gain.exponentialRampToValueAtTime(0.0001, at + duration)
      oscillator.connect(gain).connect(audio.destination)
      oscillator.onended = () => {
        oscillator.disconnect()
        gain.disconnect()
      }
      oscillator.start(at)
      oscillator.stop(at + duration)
    } catch {
      // Result delivery does not depend on audio support.
    }
  }

  const playKeycapStep = (step: number, progress: number) => {
    // Tactile mechanical switch thock + subtle crisp top click
    playTone(190 + (step % MATRIX_SLOT_COUNT) * 14, 0.032, 0, 0.026, 'triangle', 95)
    playTone(880 + progress * 320, 0.014, 0, 0.011, 'sine')
  }

  const playWinChord = (rarity: BoxRarity) => {
    if (rarity === 'legendary') {
      const notes = [523.25, 659.25, 783.99, 987.77, 1046.5, 1318.5]
      notes.forEach((f, i) => playTone(f, 0.42, i * 0.055, 0.03, 'triangle'))
      playTone(130.8, 0.4, 0, 0.042, 'sine', 65)
    } else if (rarity === 'epic') {
      const notes = [440, 554.37, 659.25, 880, 1108.7]
      notes.forEach((f, i) => playTone(f, 0.34, i * 0.06, 0.028, 'triangle'))
    } else if (rarity === 'rare') {
      const notes = [523.25, 659.25, 783.99, 1046.5]
      notes.forEach((f, i) => playTone(f, 0.26, i * 0.06, 0.024, 'sine'))
    } else {
      playTone(440, 0.16, 0, 0.02, 'sine')
      playTone(523.25, 0.2, 0.08, 0.02, 'sine')
    }
  }

  const playTierClick = (nextTier: BoxCardTier) => {
    const freq = nextTier === 'high' ? 740 : nextTier === 'medium' ? 587.33 : 440
    playTone(freq, 0.05, 0, 0.018, 'sine')
  }

  const settle = () => {
    clearTimers()
    running.value = false
    launchPressed.value = false
    compressedSlots.value = []
    resolvePlay?.()
    resolvePlay = undefined
  }

  const onCelebrate = (cb: (slotIndex: number, rarity: BoxRarity) => void) => {
    onCelebrateCallback = cb
  }

  const play = async (draw: BoxDraw) => {
    if (disposed || !draw.prize || running.value) return
    clearTimers()

    const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches === true
    const catalogMatch = prizes().find((item) => item.id === draw.prize?.id)
    const authoritativePrize: ReelPrize = {
      icon: catalogMatch?.icon,
      probabilities: catalogMatch?.probabilities,
      probability: catalogMatch?.probability,
      displayText: catalogMatch?.displayText,
      ...draw.prize,
    }

    // Build 8 matrix slots guaranteeing the authoritative server prize is placed on a deterministic landing slot
    const baseSlots = slots.value.length === MATRIX_SLOT_COUNT ? slots.value.map((s) => ({ ...s, target: false })) : buildIdleSlots()
    const nextSlots: MatrixSlot[] =
      baseSlots.length === MATRIX_SLOT_COUNT
        ? baseSlots
        : Array.from({ length: MATRIX_SLOT_COUNT }, (_, slotIndex) => ({
            slotIndex,
            prize: authoritativePrize,
            target: false,
          }))

    const matchingIndices = nextSlots
      .map((s, idx) => (s.prize.id === authoritativePrize.id ? idx : -1))
      .filter((idx) => idx >= 0)

    const targetSlot =
      matchingIndices.length > 0
        ? matchingIndices[Math.floor(Math.random() * matchingIndices.length)]
        : 0

    nextSlots[targetSlot] = {
      slotIndex: targetSlot,
      prize: authoritativePrize,
      target: true,
    }

    slots.value = nextSlots
    running.value = true
    revealed.value = false
    winnerSlot.value = null
    activeSlot.value = null
    trailSlots.value = []
    compressedSlots.value = []
    launchPressed.value = true
    canCelebrate = draw.status === 'delivered' && authoritativePrize.type !== 'empty'

    const done = new Promise<void>((resolve) => {
      resolvePlay = resolve
    })

    if (reduced) {
      activeSlot.value = targetSlot
      winnerSlot.value = targetSlot
      revealed.value = true
      schedule(() => {
        if (canCelebrate) playWinChord(authoritativePrize.rarity)
        settle()
      }, REDUCED_FINISH_MS)
      return done
    }

    // Act 1: Clockwise mechanical keycap compression wave
    for (let i = 0; i < MATRIX_SLOT_COUNT; i++) {
      schedule(() => {
        compressedSlots.value = [...compressedSlots.value, i]
        playTone(170 + i * 16, 0.024, 0, 0.015, 'triangle', 90)
        schedule(() => {
          compressedSlots.value = compressedSlots.value.filter((idx) => idx !== i)
        }, 125)
      }, i * 28)
    }

    // Act 2: 4-slot trailing comet chase with exponential deceleration
    const totalSteps = 24 + targetSlot // 3 full laps + exact target slot
    let step = 0

    const advanceChase = () => {
      if (disposed || !running.value) return
      const head = step % MATRIX_SLOT_COUNT
      activeSlot.value = head
      const trail: number[] = []
      for (let t = 1; t <= 3; t++) {
        if (step >= t) trail.push((step - t) % MATRIX_SLOT_COUNT)
      }
      trailSlots.value = trail

      const progress = step / totalSteps
      playKeycapStep(step, progress)

      if (step < totalSteps) {
        step += 1
        const delay =
          progress < 0.56
            ? 50
            : Math.round(50 + Math.pow((progress - 0.56) / 0.44, 2.5) * 290)
        schedule(advanceChase, delay)
      } else {
        // Act 3: Lock-in detonation & celebration
        trailSlots.value = []
        activeSlot.value = targetSlot
        winnerSlot.value = targetSlot
        revealed.value = true
        launchPressed.value = false
        if (canCelebrate) {
          playWinChord(authoritativePrize.rarity)
          onCelebrateCallback?.(targetSlot, authoritativePrize.rarity)
        }
        schedule(settle, WINNER_HOLD_MS)
      }
    }

    schedule(advanceChase, PRE_WAVE_MS)
    return done
  }

  onUnmounted(() => {
    disposed = true
    clearTimers()
    resolvePlay?.()
    resolvePlay = undefined
    void audio?.close().catch(() => {})
  })

  return {
    slots,
    running,
    revealed,
    soundEnabled,
    activeSlot,
    trailSlots,
    compressedSlots,
    winnerSlot,
    launchPressed,
    play,
    prepareSound,
    toggleSound,
    playTierClick,
    onCelebrate,
  }
}
