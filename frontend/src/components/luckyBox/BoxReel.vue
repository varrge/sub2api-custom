<template>
  <section
    ref="stageRef"
    class="macropad-stage"
    :class="{ 'is-running': running, 'is-revealed': revealed }"
    :data-tier="tier"
    :aria-busy="running || waiting"
  >
    <canvas ref="fxCanvasRef" class="macropad-fx" aria-hidden="true"></canvas>

    <div class="macropad-chassis">
      <div class="macropad-sheen" aria-hidden="true"></div>

      <!-- Top Hardware Status Strip -->
      <div class="macropad-bar">
        <div class="macropad-status" aria-live="polite">
          <span class="macropad-led" :class="{ 'is-pulsing': running || waiting }"></span>
          <span class="macropad-status-text">
            {{
              running
                ? t('luckyBox.reelChasing')
                : waiting
                  ? t('luckyBox.reelLocking')
                  : t('luckyBox.deckReady')
            }}
          </span>
        </div>

        <label class="macropad-sound" :class="{ 'is-on': soundEnabled }">
          <input
            type="checkbox"
            class="sr-only"
            :checked="soundEnabled"
            data-testid="box-reel-sound"
            @change="toggleSound"
          />
          <svg
            v-if="soundEnabled"
            class="h-3.5 w-3.5 shrink-0"
            fill="none"
            viewBox="0 0 24 24"
            stroke="currentColor"
            stroke-width="1.8"
            aria-hidden="true"
          >
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              d="M19.1 5.6a9 9 0 010 12.8M16.5 8.3a5.25 5.25 0 010 7.4M6.75 8.25L11.5 3.5a.75.75 0 011.25.55v15.9a.75.75 0 01-1.25.55l-4.75-4.75H4.5A1.5 1.5 0 013 14.25v-4.5a1.5 1.5 0 011.5-1.5h2.25z"
            />
          </svg>
          <svg
            v-else
            class="h-3.5 w-3.5 shrink-0"
            fill="none"
            viewBox="0 0 24 24"
            stroke="currentColor"
            stroke-width="1.8"
            aria-hidden="true"
          >
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              d="M17.25 9.75L21.75 14.25M21.75 9.75L17.25 14.25M6.75 8.25L11.5 3.5a.75.75 0 011.25.55v15.9a.75.75 0 01-1.25.55l-4.75-4.75H4.5A1.5 1.5 0 013 14.25v-4.5a1.5 1.5 0 011.5-1.5h2.25z"
            />
          </svg>
          <span>{{ soundEnabled ? t('luckyBox.soundOn') : t('luckyBox.soundOff') }}</span>
        </label>
      </div>

      <!-- 3x3 Translucent Keycap Matrix -->
      <div
        ref="gridRef"
        class="macropad-grid"
        data-testid="box-reel-viewport"
      >
        <template v-for="cell in gridCells" :key="cell.gridIndex">
          <!-- Center Slot (Index 4): Launch Keycap -->
          <div v-if="cell.isCenter" class="macropad-center-cell" data-testid="box-reel-marker">
            <slot
              name="center"
              :running="running"
              :waiting="waiting"
              :pressed="launchPressed"
            >
              <div class="macropad-center-fallback">
                <span class="macropad-center-dot"></span>
                <span>{{ running ? t('luckyBox.reelChasing') : t('luckyBox.open') }}</span>
              </div>
            </slot>
          </div>

          <!-- Perimeter Keycap Slot -->
          <article
            v-else-if="cell.slot"
            :ref="(el) => setSlotRef(cell.slot!.slotIndex, el as HTMLElement | null)"
            class="macropad-keycap"
            data-testid="box-reel-item"
            :data-slot="cell.slot.slotIndex"
            :data-rarity="cell.slot.prize.rarity"
            :data-target-prize="cell.slot.target ? '' : undefined"
            :class="keycapClasses(cell.slot)"
          >
            <div class="macropad-keycap-head">
              <span class="macropad-keycap-rarity">
                <span class="macropad-keycap-dot"></span>
                {{ rarityLabel(cell.slot.prize.rarity) }}
              </span>
              <span v-if="slotProbability(cell.slot.prize) !== null" class="macropad-keycap-prob">
                {{ slotProbability(cell.slot.prize)!.toFixed(1) }}%
              </span>
            </div>

            <div class="macropad-keycap-media">
              <img
                v-if="imageUrl(cell.slot.prize)"
                :src="imageUrl(cell.slot.prize)"
                alt=""
                referrerpolicy="no-referrer"
                class="macropad-keycap-img"
                @error="iconFailed"
              />
              <span v-else-if="iconText(cell.slot.prize)" class="macropad-keycap-glyph">
                {{ iconText(cell.slot.prize) }}
              </span>
              <span
                v-else-if="cell.slot.prize.type === 'balance' && cell.slot.prize.amount !== null"
                class="macropad-keycap-amount"
              >
                <span class="macropad-keycap-currency">$</span>{{ formatAmount(cell.slot.prize.amount) }}
              </span>
              <Icon v-else :name="prizeIcon(cell.slot.prize)" size="lg" class="macropad-keycap-icon" />
            </div>

            <strong class="box-reel__item-name macropad-keycap-name" :title="cell.slot.prize.name">
              {{ cell.slot.prize.name }}
            </strong>
          </article>

          <!-- Empty placeholder when campaign has no prizes configured -->
          <div v-else class="macropad-keycap macropad-keycap--empty" aria-hidden="true"></div>
        </template>
      </div>

      <!-- Integrated Bottom Tier Rocker Trough -->
      <div v-if="$slots.dock" class="macropad-dock">
        <slot name="dock" />
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { BoxCardTier, BoxPrize, BoxRarity } from '@/api/luckyBox'
import Icon from '@/components/icons/Icon.vue'
import {
  MATRIX_RING_GRID_INDICES,
  useBoxReel,
  type MatrixSlot,
  type ReelPrize,
} from '@/composables/useBoxReel'

const props = defineProps<{
  prizes: BoxPrize[]
  tier: BoxCardTier
  waiting: boolean
}>()

const { t } = useI18n()

const {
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
} = useBoxReel(
  () => props.prizes,
  () => props.tier
)

const stageRef = ref<HTMLElement>()
const gridRef = ref<HTMLElement>()
const fxCanvasRef = ref<HTMLCanvasElement>()
const slotElements = new Map<number, HTMLElement>()
const failedImages = ref(new Set<string>())

const setSlotRef = (slotIndex: number, el: HTMLElement | null) => {
  if (el) slotElements.set(slotIndex, el)
  else slotElements.delete(slotIndex)
}

const gridCells = computed(() =>
  Array.from({ length: 9 }, (_, gridIndex) => {
    if (gridIndex === 4) {
      return { gridIndex, isCenter: true, slot: null as MatrixSlot | null }
    }
    const ringIndex = MATRIX_RING_GRID_INDICES.indexOf(gridIndex as (typeof MATRIX_RING_GRID_INDICES)[number])
    return {
      gridIndex,
      isCenter: false,
      slot: slots.value[ringIndex] ?? null,
    }
  })
)

const keycapClasses = (slot: MatrixSlot) => {
  const idx = slot.slotIndex
  const isWinner = revealed.value && (winnerSlot.value === idx || slot.target)
  const isDimmed = revealed.value && !isWinner
  const isCompressed = compressedSlots.value.includes(idx)
  const isHead = !revealed.value && activeSlot.value === idx
  const trailPos = !revealed.value ? trailSlots.value.indexOf(idx) : -1

  return {
    'is-winner': isWinner,
    'is-dimmed': isDimmed,
    'is-compressed': isCompressed,
    'is-trail-0': isHead,
    'is-trail-1': trailPos === 0,
    'is-trail-2': trailPos === 1,
    'is-trail-3': trailPos === 2,
  }
}

const imageUrl = (prize: ReelPrize) => {
  const icon = prize.icon?.trim() ?? ''
  return /^https?:\/\//i.test(icon) && !failedImages.value.has(icon) ? icon : ''
}

const iconText = (prize: ReelPrize) => {
  const icon = prize.icon?.trim() ?? ''
  return icon && !/^(?:https?:|data:|javascript:|\/)/i.test(icon) ? icon : ''
}

const iconFailed = (event: Event) => {
  const src = (event.target as HTMLImageElement).getAttribute('src')
  if (src) failedImages.value.add(src)
}

const rarityLabel = (rarity: BoxRarity) =>
  t(`luckyBox.rarity${rarity.charAt(0).toUpperCase()}${rarity.slice(1)}`)

const prizeIcon = (prize: ReelPrize) =>
  prize.type === 'balance' ? 'dollar' : prize.type === 'extra_draw' ? 'refresh' : 'gift'

const formatAmount = (amount: number) => amount.toFixed(2)

const slotProbability = (prize: ReelPrize): number | null => {
  const val = prize.probabilities?.[props.tier] ?? prize.probability
  return typeof val === 'number' && Number.isFinite(val) ? val : null
}

// ===== Lightweight HiDPI Canvas FX (Shockwaves & Celebration Sparks) =====
const TIER_HEX: Record<BoxCardTier, string> = {
  low: '#34d399',
  medium: '#60a5fa',
  high: '#f5b041',
}

const RARITY_HEX: Record<BoxRarity, string> = {
  common: '#94a3b8',
  rare: '#38bdf8',
  epic: '#c084fc',
  legendary: '#f5b041',
}

interface FxWave {
  x: number
  y: number
  r: number
  maxR: number
  color: string
  alpha: number
  lw: number
}

interface FxParticle {
  x: number
  y: number
  vx: number
  vy: number
  size: number
  color: string
  alpha: number
  decay: number
  gravity: number
  drag: number
  foil: boolean
  rot: number
  vrot: number
}

let fxCtx: CanvasRenderingContext2D | null = null
let fxWidth = 0
let fxHeight = 0
let fxRaf = 0
let fxObserver: ResizeObserver | undefined
const fxWaves: FxWave[] = []
const fxParticles: FxParticle[] = []

const isReducedMotion = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches === true

const ensureFxContext = (): CanvasRenderingContext2D | null => {
  if (fxCtx) return fxCtx
  const canvas = fxCanvasRef.value
  const host = stageRef.value
  if (!canvas || !host) return null
  const rect = host.getBoundingClientRect()
  if (rect.width <= 0 || rect.height <= 0) return null
  try {
    fxCtx = canvas.getContext('2d')
  } catch {
    fxCtx = null
  }
  return fxCtx
}

const resizeFx = () => {
  const canvas = fxCanvasRef.value
  const host = stageRef.value
  if (!canvas || !host || !fxCtx) return
  const rect = host.getBoundingClientRect()
  if (rect.width <= 0 || rect.height <= 0) return
  const dpr = Math.min(window.devicePixelRatio || 1, 2)
  fxWidth = rect.width
  fxHeight = rect.height
  canvas.width = Math.max(1, Math.floor(fxWidth * dpr))
  canvas.height = Math.max(1, Math.floor(fxHeight * dpr))
  fxCtx.setTransform(dpr, 0, 0, dpr, 0, 0)
}

const stepFx = () => {
  fxRaf = 0
  if (!fxCtx || (fxWaves.length === 0 && fxParticles.length === 0)) {
    if (fxCtx && fxWidth > 0 && fxHeight > 0) fxCtx.clearRect(0, 0, fxWidth, fxHeight)
    return
  }
  fxCtx.clearRect(0, 0, fxWidth, fxHeight)

  for (let i = fxWaves.length - 1; i >= 0; i--) {
    const w = fxWaves[i]
    w.r += (w.maxR - w.r) * 0.14 + 3
    w.alpha *= 0.88
    if (w.alpha < 0.02) {
      fxWaves.splice(i, 1)
      continue
    }
    fxCtx.save()
    fxCtx.strokeStyle = w.color
    fxCtx.globalAlpha = w.alpha
    fxCtx.lineWidth = w.lw * w.alpha + 0.5
    fxCtx.beginPath()
    fxCtx.arc(w.x, w.y, w.r, 0, Math.PI * 2)
    fxCtx.stroke()
    fxCtx.restore()
  }

  for (let i = fxParticles.length - 1; i >= 0; i--) {
    const p = fxParticles[i]
    p.vx *= p.drag
    p.vy = p.vy * p.drag + p.gravity
    p.x += p.vx
    p.y += p.vy
    p.rot += p.vrot
    p.alpha -= p.decay
    if (p.alpha <= 0.02) {
      fxParticles.splice(i, 1)
      continue
    }
    fxCtx.save()
    fxCtx.globalAlpha = p.alpha
    fxCtx.fillStyle = p.color
    fxCtx.translate(p.x, p.y)
    fxCtx.rotate(p.rot)
    if (p.foil) {
      fxCtx.fillRect(-p.size, -p.size * 0.4, p.size * 2, p.size * 0.8)
    } else {
      fxCtx.beginPath()
      fxCtx.arc(0, 0, p.size, 0, Math.PI * 2)
      fxCtx.fill()
    }
    fxCtx.restore()
  }

  if (fxWaves.length > 0 || fxParticles.length > 0) {
    fxRaf = requestAnimationFrame(stepFx)
  } else {
    fxCtx.clearRect(0, 0, fxWidth, fxHeight)
  }
}

const kickFxLoop = () => {
  if (!fxCtx || fxRaf) return
  resizeFx()
  fxRaf = requestAnimationFrame(stepFx)
}

const emitCelebration = (slotIndex: number, rarity: BoxRarity) => {
  if (isReducedMotion() || !stageRef.value) return
  if (!ensureFxContext()) return
  resizeFx()
  const hostRect = stageRef.value.getBoundingClientRect()
  const slotEl = slotElements.get(slotIndex)
  let cx = fxWidth / 2
  let cy = fxHeight / 2
  if (slotEl) {
    const sr = slotEl.getBoundingClientRect()
    cx = sr.left - hostRect.left + sr.width / 2
    cy = sr.top - hostRect.top + sr.height / 2
  }
  const color = RARITY_HEX[rarity]
  const palette = [color, '#ffffff', TIER_HEX[props.tier], '#fde68a']
  fxWaves.push({ x: cx, y: cy, r: 12, maxR: Math.max(fxWidth, fxHeight) * 0.52, color, alpha: 0.85, lw: 3.5 })
  fxWaves.push({ x: cx, y: cy, r: 6, maxR: Math.max(fxWidth, fxHeight) * 0.34, color: '#ffffff', alpha: 0.72, lw: 2 })

  for (let i = 0; i < 76; i++) {
    const ang = Math.random() * Math.PI * 2
    const spd = 2.2 + Math.random() * 10
    const foil = Math.random() < 0.38
    fxParticles.push({
      x: cx,
      y: cy,
      vx: Math.cos(ang) * spd,
      vy: Math.sin(ang) * spd - 1.4,
      size: foil ? 4 + Math.random() * 4.5 : 1.8 + Math.random() * 2.6,
      color: palette[i % palette.length],
      alpha: 1,
      decay: 0.014 + Math.random() * 0.015,
      gravity: foil ? 0.11 : 0.06,
      drag: 0.955,
      foil,
      rot: Math.random() * Math.PI * 2,
      vrot: (Math.random() - 0.5) * 0.24,
    })
  }
  kickFxLoop()
}

const triggerTierPulse = (nextTier: BoxCardTier) => {
  playTierClick(nextTier)
  if (isReducedMotion()) return
  if (!ensureFxContext()) return
  resizeFx()
  fxWaves.push({
    x: fxWidth / 2,
    y: fxHeight / 2,
    r: 22,
    maxR: Math.max(fxWidth, fxHeight) * 0.42,
    color: TIER_HEX[nextTier],
    alpha: 0.4,
    lw: 2,
  })
  kickFxLoop()
}

onCelebrate(emitCelebration)

watch(
  () => props.tier,
  (next, prev) => {
    if (prev && next !== prev && !running.value) {
      triggerTierPulse(next)
    }
  }
)

onMounted(() => {
  if (stageRef.value && typeof ResizeObserver !== 'undefined') {
    fxObserver = new ResizeObserver(() => resizeFx())
    fxObserver.observe(stageRef.value)
  }
})

onUnmounted(() => {
  if (fxRaf) cancelAnimationFrame(fxRaf)
  fxObserver?.disconnect()
  slotElements.clear()
})

defineExpose({ play, prepareSound, triggerTierPulse })
</script>

<style scoped>
.macropad-stage {
  --deck-tier-accent: #34d399;
  --deck-tier-glow: rgba(52, 211, 153, 0.36);
  --deck-key-surface: #ffffff;
  --deck-key-side: #d8deea;
  --deck-key-border: rgba(15, 23, 42, 0.09);
  --deck-key-border-hi: rgba(15, 23, 42, 0.18);
  --deck-specular: rgba(255, 255, 255, 0.92);
  --deck-rarity-common: #64748b;
  --deck-rarity-rare: #0284c7;
  --deck-rarity-epic: #9333ea;
  --deck-rarity-legendary: #d97706;
  --deck-rarity-common-glow: rgba(100, 116, 139, 0.24);
  --deck-rarity-rare-glow: rgba(2, 132, 199, 0.32);
  --deck-rarity-epic-glow: rgba(147, 51, 234, 0.36);
  --deck-rarity-legendary-glow: rgba(217, 119, 6, 0.42);
  position: relative;
  width: 100%;
  min-width: 0;
}

.macropad-stage[data-tier='medium'] {
  --deck-tier-accent: #3b5bdb;
  --deck-tier-glow: rgba(59, 91, 219, 0.34);
}

.macropad-stage[data-tier='high'] {
  --deck-tier-accent: #d97706;
  --deck-tier-glow: rgba(217, 119, 6, 0.38);
}

.dark .macropad-stage {
  --deck-key-surface: #161b26;
  --deck-key-side: #080a0f;
  --deck-key-border: rgba(255, 255, 255, 0.085);
  --deck-key-border-hi: rgba(255, 255, 255, 0.2);
  --deck-specular: rgba(255, 255, 255, 0.12);
  --deck-rarity-common: #94a3b8;
  --deck-rarity-rare: #38bdf8;
  --deck-rarity-epic: #c084fc;
  --deck-rarity-legendary: #f5b041;
  --deck-rarity-common-glow: rgba(148, 163, 184, 0.3);
  --deck-rarity-rare-glow: rgba(56, 189, 248, 0.46);
  --deck-rarity-epic-glow: rgba(192, 132, 252, 0.48);
  --deck-rarity-legendary-glow: rgba(245, 176, 65, 0.56);
}

.dark .macropad-stage[data-tier='medium'] {
  --deck-tier-accent: #60a5fa;
  --deck-tier-glow: rgba(96, 165, 250, 0.44);
}

.dark .macropad-stage[data-tier='high'] {
  --deck-tier-accent: #f5b041;
  --deck-tier-glow: rgba(245, 176, 65, 0.5);
}

.macropad-fx {
  position: absolute;
  inset: -16px;
  width: calc(100% + 32px);
  height: calc(100% + 32px);
  pointer-events: none;
  z-index: 20;
}

.macropad-chassis {
  position: relative;
  border-radius: 28px;
  padding: 16px;
  background: var(--surface-card);
  border: 1px solid var(--surface-border-strong);
  box-shadow:
    inset 0 1px 0 var(--surface-highlight),
    var(--canvas-shadow);
  overflow: hidden;
}

@media (min-width: 640px) {
  .macropad-chassis {
    padding: 20px;
  }
}

.macropad-sheen {
  position: absolute;
  inset: 0;
  pointer-events: none;
  overflow: hidden;
  border-radius: inherit;
}

.macropad-sheen::after {
  content: '';
  position: absolute;
  inset: 0;
  width: 42%;
  background: linear-gradient(90deg, transparent, rgba(255, 255, 255, 0.055), transparent);
  transform: translateX(-140%) skewX(-20deg);
  animation: deck-sheen 5.2s ease-in-out infinite;
}

@keyframes deck-sheen {
  0%, 60% {
    transform: translateX(-140%) skewX(-20deg);
  }
  100% {
    transform: translateX(260%) skewX(-20deg);
  }
}

.macropad-bar {
  position: relative;
  z-index: 2;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
}

.macropad-status {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  font-size: 12px;
  font-weight: 600;
  color: #64748b;
}

.dark .macropad-status {
  color: #9ba3b4;
}

.macropad-status-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.macropad-led {
  width: 8px;
  height: 8px;
  flex-shrink: 0;
  border-radius: 999px;
  background: var(--deck-tier-accent);
  box-shadow: 0 0 10px var(--deck-tier-glow);
}

.macropad-led.is-pulsing {
  animation: led-pulse 700ms ease-in-out infinite alternate;
}

@keyframes led-pulse {
  from {
    opacity: 0.45;
    transform: scale(0.85);
  }
  to {
    opacity: 1;
    transform: scale(1.2);
  }
}

.macropad-sound {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 6px;
  padding: 5px 11px;
  border-radius: 999px;
  border: 1px solid var(--surface-border);
  background: var(--surface-inset);
  color: #64748b;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  user-select: none;
  transition: border-color 150ms ease, color 150ms ease, background-color 150ms ease;
}

.dark .macropad-sound {
  color: #9ba3b4;
}

.macropad-sound.is-on {
  border-color: var(--deck-tier-accent);
  color: var(--deck-tier-accent);
}

.macropad-grid {
  position: relative;
  z-index: 2;
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
  padding-bottom: 6px;
}

@media (min-width: 640px) {
  .macropad-grid {
    gap: 14px;
  }
}

.macropad-center-cell {
  display: flex;
  min-width: 0;
  min-height: 108px;
}

@media (min-width: 640px) {
  .macropad-center-cell {
    min-height: 126px;
  }
}

.macropad-center-fallback {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  border-radius: 18px;
  border: 1px solid var(--deck-key-border-hi);
  background: var(--surface-inset);
  font-size: 13px;
  font-weight: 700;
}

.macropad-center-dot {
  width: 10px;
  height: 10px;
  border-radius: 999px;
  background: var(--deck-tier-accent);
}

.macropad-keycap {
  --k-color: var(--deck-rarity-common);
  --k-glow: var(--deck-rarity-common-glow);
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  min-width: 0;
  min-height: 108px;
  padding: 10px 11px;
  border-radius: 18px;
  border: 1px solid var(--deck-key-border);
  background: var(--deck-key-surface);
  box-shadow:
    0 6px 0 var(--deck-key-side),
    0 10px 18px rgba(15, 23, 42, 0.08),
    inset 0 1px 0 var(--deck-specular);
  transition:
    transform 130ms cubic-bezier(0.2, 0.9, 0.3, 1.25),
    box-shadow 130ms ease,
    border-color 140ms ease,
    opacity 220ms ease;
}

.dark .macropad-keycap {
  box-shadow:
    0 6px 0 var(--deck-key-side),
    0 12px 22px rgba(0, 0, 0, 0.34),
    inset 0 1px 0 var(--deck-specular);
}

@media (min-width: 640px) {
  .macropad-keycap {
    min-height: 126px;
    padding: 12px 14px;
    border-radius: 20px;
  }
}

.macropad-keycap[data-rarity='rare'] {
  --k-color: var(--deck-rarity-rare);
  --k-glow: var(--deck-rarity-rare-glow);
}

.macropad-keycap[data-rarity='epic'] {
  --k-color: var(--deck-rarity-epic);
  --k-glow: var(--deck-rarity-epic-glow);
}

.macropad-keycap[data-rarity='legendary'] {
  --k-color: var(--deck-rarity-legendary);
  --k-glow: var(--deck-rarity-legendary-glow);
}

.macropad-keycap--empty {
  opacity: 0.4;
}

.macropad-keycap:hover:not(.is-dimmed):not(.macropad-keycap--empty) {
  transform: translateY(-2px);
  border-color: var(--deck-key-border-hi);
}

.macropad-keycap.is-compressed {
  transform: translateY(5px) scale(0.975);
  box-shadow:
    0 1px 0 var(--deck-key-side),
    0 2px 6px rgba(0, 0, 0, 0.14),
    inset 0 1px 0 var(--deck-specular);
}

.macropad-keycap.is-trail-0 {
  z-index: 12;
  transform: translateY(-6px) scale(1.045);
  border-color: var(--k-color);
  box-shadow:
    0 11px 0 var(--deck-key-side),
    0 0 0 1.5px var(--k-color),
    0 16px 34px var(--k-glow);
}

.macropad-keycap.is-trail-1 {
  z-index: 8;
  transform: translateY(-3px) scale(1.015);
  border-color: color-mix(in srgb, var(--k-color) 65%, transparent);
  box-shadow:
    0 8px 0 var(--deck-key-side),
    0 10px 22px color-mix(in srgb, var(--k-glow) 60%, transparent);
}

.macropad-keycap.is-trail-2 {
  z-index: 5;
  transform: translateY(-1px);
  border-color: color-mix(in srgb, var(--k-color) 40%, transparent);
}

.macropad-keycap.is-trail-3 {
  z-index: 3;
  border-color: color-mix(in srgb, var(--k-color) 22%, transparent);
}

.macropad-keycap.is-dimmed {
  opacity: 0.34;
  transform: translateY(3px) scale(0.97);
}

.macropad-keycap.is-winner {
  z-index: 16;
  transform: translateY(-8px) scale(1.065);
  border-color: var(--k-color);
  box-shadow:
    0 12px 0 var(--deck-key-side),
    0 0 0 2px var(--k-color),
    0 18px 44px var(--k-glow);
}

.macropad-keycap-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  font-size: 11px;
  line-height: 1.2;
}

@media (min-width: 640px) {
  .macropad-keycap-head {
    font-size: 12px;
  }
}

.macropad-keycap-rarity {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-weight: 700;
  color: var(--k-color);
  white-space: nowrap;
}

.macropad-keycap-dot {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: var(--k-color);
  box-shadow: 0 0 8px var(--k-glow);
}

.macropad-keycap-prob {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-variant-numeric: tabular-nums;
  font-weight: 600;
  color: #64748b;
}

.dark .macropad-keycap-prob {
  color: #7f889a;
}

.macropad-keycap-media {
  display: flex;
  align-items: center;
  justify-content: flex-start;
  min-height: 36px;
  margin: auto 0;
  padding: 4px 0;
  color: var(--k-color);
}

.macropad-keycap-img {
  width: 38px;
  height: 38px;
  object-fit: contain;
}

.macropad-keycap-glyph {
  font-size: 26px;
  line-height: 1.1;
}

.macropad-keycap-amount {
  font-size: 20px;
  font-weight: 800;
  font-variant-numeric: tabular-nums;
  letter-spacing: 0;
  line-height: 1.1;
  color: #0f172a;
  overflow-wrap: anywhere;
}

.dark .macropad-keycap-amount {
  color: #f8fafc;
}

@media (min-width: 640px) {
  .macropad-keycap-amount {
    font-size: 26px;
  }
}

.macropad-keycap-currency {
  color: var(--k-color);
}

.macropad-keycap-icon {
  width: 28px;
  height: 28px;
}

.macropad-keycap-name {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  font-weight: 600;
  color: #475569;
}

.dark .macropad-keycap-name {
  color: #a0aac0;
}

.macropad-dock {
  position: relative;
  z-index: 2;
  margin-top: 14px;
  padding: 6px;
  border-radius: 18px;
  background: var(--surface-inset);
  border: 1px solid var(--surface-border);
}

@media (max-width: 479px) {
  .macropad-chassis {
    padding: 12px 9px;
  }

  .macropad-grid {
    column-gap: 7px;
  }

  .macropad-keycap {
    padding: 9px 6px;
    border-radius: 14px;
  }

  .macropad-keycap-head {
    flex-wrap: wrap;
    gap: 2px;
  }

  .macropad-keycap-amount {
    font-size: 17px;
  }
}

@media (max-width: 374px) {
  .macropad-keycap-dot {
    display: none;
  }

  .macropad-keycap-amount {
    font-size: 15px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .macropad-sheen::after,
  .macropad-led.is-pulsing {
    animation: none !important;
  }
  .macropad-keycap {
    transition: none !important;
  }
}
</style>
