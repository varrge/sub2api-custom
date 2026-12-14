<template>
  <div
    class="month-card-stage"
    ref="stage"
    @pointermove="move"
    @pointerleave="reset"
    @pointercancel="reset"
  >
    <div
      class="month-card-face"
      :class="{ 'is-frozen': isFrozen }"
      ref="face"
      data-testid="month-card-face"
      :data-appearance="appearance.id"
      :data-card-id="card.id"
      :style="customTextStyle"
      role="group"
      :aria-label="t('groupBuy.wallet.faceLabel', { name: card.product_name })"
    >
      <!-- Obsidian / Frozen Slate Background -->
      <div class="month-card-base"></div>

      <!-- Optional Uploaded Artwork + Scrim -->
      <div class="month-card-artwork" v-if="image && !imageFailed" :key="image">
        <img :src="image" @error="imageFailed = true" alt="" draggable="false" referrerpolicy="no-referrer" />
        <div class="month-card-scrim"></div>
      </div>

      <!-- Etched Sakura Engraving (Fallback/Overlay) -->
      <div class="month-card-engraving" v-else aria-hidden="true">
        <svg viewBox="0 0 200 200" class="sakura-pattern" aria-hidden="true">
          <g fill="none" stroke="currentColor" stroke-width=".75">
            <path v-for="rotation in [0,72,144,216,288]" :key="rotation" d="M100 95C65 35 135 35 100 95Z" :transform="`rotate(${rotation} 100 100)`" />
          </g>
        </svg>
      </div>

      <!-- Card Content -->
      <div class="month-card-content">
        <!-- Top Header: Brand & Badges -->
        <header class="pass-header">
          <div class="brand-name">{{ brand }}</div>
          <div class="card-badges">
            <span class="pass-badge exclusive">{{ t(card.card_kind === 'gift' ? 'groupBuy.giftLabel' : 'groupBuy.wallet.exclusive') }}</span>
            <span class="pass-badge status" :class="{ 'status-frozen': isFrozen }">
              {{ isFrozen ? t('groupBuy.frozen') : t('groupBuy.active') }}
            </span>
          </div>
        </header>

        <!-- Main Body: Titles and Available Quota -->
        <div class="card-main">
          <div class="card-identity">
            <h2 class="product-title">{{ card.product_name }}</h2>
            <div class="group-title">{{ card.group_name }} · {{ card.platform }}</div>
          </div>
          <div class="card-available">
            <div class="available-label">
              <span>{{ t('groupBuy.wallet.availableLabel') }}</span>
              <span class="available-hint" v-if="!isFrozen">{{ t(card.card_kind === 'gift' ? 'groupBuy.giftNoReset' : 'groupBuy.wallet.availableHint') }}</span>
            </div>
            <div class="available-amount" data-testid="card-available" :class="{ 'amount-frozen': isFrozen }">
              {{ usd(currentAvailable) }}
            </div>
          </div>
        </div>

        <!-- Remaining-Energy Progress Bars -->
        <div class="card-progress-section" data-testid="card-quotas">
          <div v-if="card.card_kind !== 'gift'" class="progress-row">
            <div class="progress-info">
              <span class="progress-title">{{ t('groupBuy.weeklyUsage') }}</span>
              <span class="progress-values">
                {{ usd(card.weekly_used_usd) }} / {{ usd(card.weekly_quota_usd) }}
                <span class="progress-remain">· {{ t('groupBuy.weeklyRemainingLabel', { amount: usd(weeklyRemaining) }) }}</span>
              </span>
            </div>
            <div class="progress-track">
              <div
                class="progress-fill"
                :class="{ 'is-low': !isFrozen && weeklyRemainingPct <= 15, 'is-frozen': isFrozen }"
                :style="{ width: weeklyRemainingPct + '%' }"
              ></div>
            </div>
          </div>

          <div class="progress-row">
            <div class="progress-info">
              <span class="progress-title">{{ t('groupBuy.totalUsage') }}</span>
              <span class="progress-values">
                {{ usd(card.total_used_usd) }} / {{ usd(card.total_quota_usd) }}
                <span class="progress-remain">· {{ t('groupBuy.totalRemainingLabel', { amount: usd(totalRemaining) }) }}</span>
              </span>
            </div>
            <div class="progress-track">
              <div
                class="progress-fill"
                :class="{ 'is-low': !isFrozen && totalRemainingPct <= 15, 'is-frozen': isFrozen }"
                :style="{ width: totalRemainingPct + '%' }"
              ></div>
            </div>
          </div>
        </div>

        <div class="card-spacer"></div>

        <!-- Info Message (Days Left / Reset / Frozen) -->
        <div class="card-info-message" data-testid="card-time-info">
          <template v-if="!isFrozen">
            <span class="info-highlight">{{ t('groupBuy.wallet.daysLeft', { days: daysLeft }) }}</span>
            <span class="info-dot">•</span>
            <span>{{ card.card_kind === 'gift' ? t('groupBuy.giftNoReset') : isFinalWindow ? t('groupBuy.finalWindow') : `${t('groupBuy.nextReset')}: ${exactDate(card.weekly_window_end)}` }}</span>
          </template>
          <template v-else>
            <span class="info-highlight">{{ t('groupBuy.frozenRemaining', { days: daysLeft }) }}</span>
            <span class="info-dot">•</span>
            <span>{{ t('groupBuy.frozenQuota', { amount: usd(availableQuota(card)) }) }}</span>
          </template>
        </div>

        <hr class="card-divider" />

        <!-- Footer: Holder, Code, Expiry -->
        <footer class="pass-footer">
          <div class="footer-field holder-field">
            <div class="footer-label">{{ t('groupBuy.wallet.holder') }}</div>
            <div class="footer-value">{{ holder }}</div>
          </div>
          <div class="footer-field code-field">
            <div class="footer-label">{{ t('groupBuy.cardCode') }}</div>
            <div class="footer-value code-value">•••• {{ card.code.slice(-8) }}</div>
          </div>
          <div class="footer-field expiry-field">
            <div class="footer-label">{{ t('groupBuy.expires') }}</div>
            <div class="footer-value">{{ isFrozen ? t('groupBuy.frozenExpiry') : shortDate(card.expires_at) }}</div>
          </div>
        </footer>
      </div>

      <!-- 3D Sheen Effect Layer -->
      <div class="month-card-sheen"></div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonthCard } from '@/types/groupBuy'
import { usd, availableQuota, exactDate } from './model'
import { cardDaysRemaining, spendableQuota } from './walletModel'
import { cardArtworkURL, cardTextColor, defaultMonthCardAppearance, type MonthCardAppearance } from './cardAppearance'
const props = withDefaults(defineProps<{ card: MonthCard; holder: string; brand: string; appearance?: MonthCardAppearance; now?: number }>(), {
  appearance: () => defaultMonthCardAppearance,
})
const { t, locale } = useI18n()
const isFrozen = computed(() => props.card.status === 'frozen')
const currentAvailable = computed(() => spendableQuota(props.card, props.now ?? Date.now()))
const daysLeft = computed(() => cardDaysRemaining(props.card, props.now ?? Date.now()))
const isFinalWindow = computed(() => Date.parse(props.card.weekly_window_end) >= Date.parse(props.card.expires_at))
const weeklyRemaining = computed(() => Math.max(0, props.card.weekly_quota_usd - props.card.weekly_used_usd))
const totalRemaining = computed(() => Math.max(0, props.card.total_quota_usd - props.card.total_used_usd))
const remainingPct = (remain: number, total: number) => total > 0 ? Math.min(100, Math.max(0, (remain / total) * 100)) : 0
const weeklyRemainingPct = computed(() => remainingPct(weeklyRemaining.value, props.card.weekly_quota_usd))
const totalRemainingPct = computed(() => remainingPct(totalRemaining.value, props.card.total_quota_usd))
const stage = ref<HTMLElement | null>(null), face = ref<HTMLElement | null>(null)
const imageFailed = ref(false)
const image = computed(() => cardArtworkURL(props.appearance.imageUrl))
const customTextStyle = computed(() => {
  if (!image.value || imageFailed.value || !props.appearance.textColor) return undefined
  const color = cardTextColor(props.appearance.textColor)
  return { color, '--text-main': color }
})
watch(image, () => { imageFailed.value = false })
let frame = 0
let fine: MediaQueryList | undefined, reduce: MediaQueryList | undefined
const shortDate = (value: string) => new Intl.DateTimeFormat(locale.value, { timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date(value))
function reset() {
  cancelAnimationFrame(frame); frame = 0
  if (!face.value) return
  face.value.style.transform = 'rotateX(0deg) rotateY(0deg)'
  face.value.style.setProperty('--light-opacity', '0')
}
function move(event: PointerEvent) {
  if (event.pointerType === 'touch' || !fine?.matches || reduce?.matches || !stage.value) return
  const bounds = stage.value.getBoundingClientRect()
  const x = Math.max(-1, Math.min(1, (event.clientX - bounds.left) / bounds.width * 2 - 1))
  const y = Math.max(-1, Math.min(1, (event.clientY - bounds.top) / bounds.height * 2 - 1))
  cancelAnimationFrame(frame)
  frame = requestAnimationFrame(() => {
    if (!face.value) return
    face.value.style.transform = `rotateX(${-y * 4}deg) rotateY(${x * 4}deg)`
    face.value.style.setProperty('--light-x', `${(x+1)*50}%`)
    face.value.style.setProperty('--light-y', `${(y+1)*50}%`)
    face.value.style.setProperty('--light-opacity', '.22')
    frame = 0
  })
}
watch(() => props.card.id, reset)
onMounted(() => {
  fine = window.matchMedia('(hover: hover) and (pointer: fine)')
  reduce = window.matchMedia('(prefers-reduced-motion: reduce)')
  fine.addEventListener('change', reset); reduce.addEventListener('change', reset)
})
onUnmounted(() => { cancelAnimationFrame(frame); fine?.removeEventListener('change', reset); reduce?.removeEventListener('change', reset) })
</script>

<style scoped>
.month-card-stage {
  --text-main: #f3f5fa;
  --text-muted: #b6c0d3;
  --quota-start: #5c7cfa;
  --quota-end: #8da8ff;
  --base-dark: #0d1017;
  --track-bg: rgba(5, 8, 15, 0.55);
  --divider-color: rgba(255, 255, 255, 0.11);

  perspective: 1100px;
  width: 100%;
  margin: 0 auto;
}

.month-card-face {
  position: relative;
  width: 100%;
  min-height: 312px;
  transform-origin: 50% 50%;
  border-radius: 20px;
  transform-style: preserve-3d;
  transform: rotateX(var(--rotate-x, 0deg)) rotateY(var(--rotate-y, 0deg));
  transition: transform 0.16s ease-out, box-shadow 0.2s ease-out;
  box-shadow: 0 24px 48px rgba(8, 10, 16, 0.32), 0 0 0 1px rgba(141, 168, 255, 0.18) inset;
  background-color: var(--base-dark);
  color: var(--text-main);
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

.month-card-face.is-frozen {
  --text-muted: #c2d1de;
  --divider-color: rgba(186, 214, 235, 0.18);
  box-shadow: 0 16px 32px rgba(15, 23, 42, 0.22), 0 0 0 1px rgba(186, 230, 253, 0.16) inset;
}

.month-card-artwork,
.month-card-base {
  pointer-events: none;
}

.month-card-base {
  position: absolute;
  inset: 0;
  background:
    radial-gradient(ellipse at 14% 0%, rgba(141, 168, 255, 0.22), transparent 62%),
    radial-gradient(ellipse at 88% 100%, rgba(56, 189, 248, 0.10), transparent 55%),
    linear-gradient(132deg, #1a1f2c 0%, #0f121a 52%, #151b26 100%);
  z-index: 1;
}

.month-card-face.is-frozen .month-card-base {
  background: radial-gradient(ellipse at 15% 0%, rgba(148, 184, 210, 0.26), transparent 62%),
    linear-gradient(132deg, #3c4753 0%, #27303a 54%, #1a2027 100%);
}

.month-card-base::after {
  content: '';
  position: absolute;
  width: 68%;
  height: 155%;
  right: -24%;
  top: -34%;
  border: 1px solid rgba(141, 168, 255, 0.22);
  border-radius: 50%;
  transform: rotate(-24deg);
  box-shadow: 0 0 0 24px rgba(141, 168, 255, 0.03), 0 0 0 48px rgba(141, 168, 255, 0.03);
}

.month-card-artwork {
  position: absolute;
  inset: 0;
  z-index: 2;
}

.month-card-artwork img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  opacity: 0.85;
}

.month-card-scrim {
  position: absolute;
  inset: 0;
  background: linear-gradient(100deg, rgba(8, 10, 16, 0.72), rgba(8, 10, 16, 0.38));
}

.month-card-engraving {
  position: absolute;
  inset: 0;
  z-index: 3;
  pointer-events: none;
  overflow: hidden;
}

.sakura-pattern {
  position: absolute;
  right: -8%;
  bottom: -14%;
  width: 54%;
  height: 60%;
  color: var(--text-muted);
  opacity: 0.18;
  transform: rotate(-15deg);
  mix-blend-mode: soft-light;
}

.month-card-content {
  position: relative;
  z-index: 10;
  transform: translateZ(6px);
  min-width: 0;
  padding: 24px 28px;
  display: flex;
  flex-direction: column;
  flex-grow: 1;
  box-sizing: border-box;
}

.pass-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  margin-bottom: 18px;
}

.brand-name {
  min-width: 0;
  max-width: 60%;
  overflow-wrap: anywhere;
  font-size: 13px;
  font-weight: 600;
  letter-spacing: 0.08em;
  color: var(--text-muted);
}

.card-badges {
  display: flex;
  flex-shrink: 0;
  gap: 8px;
}

.pass-badge {
  padding: 4px 10px;
  border-radius: 6px;
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.04em;
  border: 1px solid var(--divider-color);
  backdrop-filter: blur(4px);
}

.pass-badge.exclusive {
  background: rgba(255, 255, 255, 0.07);
}

.pass-badge.status {
  background: rgba(52, 211, 153, 0.14);
  color: #6ee7b7;
  border-color: rgba(52, 211, 153, 0.30);
}

.pass-badge.status-frozen {
  background: rgba(125, 211, 252, 0.16);
  color: #bae6fd;
  border-color: rgba(125, 211, 252, 0.32);
}

.card-main {
  display: flex;
  justify-content: space-between;
  align-items: flex-end;
  margin-bottom: 20px;
  gap: 20px;
}

.card-identity {
  flex: 1;
  min-width: 0;
}

.product-title {
  font-size: 22px;
  font-weight: 700;
  margin: 0 0 4px 0;
  line-height: 1.25;
  overflow-wrap: anywhere;
}

.group-title {
  font-size: 13px;
  color: var(--text-muted);
  overflow-wrap: anywhere;
}

.card-available {
  text-align: right;
  flex-shrink: 0;
  max-width: 52%;
  min-width: 0;
}

.available-label {
  font-size: 12px;
  color: var(--text-muted);
  margin-bottom: 4px;
  display: flex;
  flex-direction: column;
}

.available-hint {
  font-size: 11px;
  max-width: 34ch;
  line-height: 1.45;
  opacity: 0.85;
  margin-top: 2px;
  text-wrap: pretty;
}

.available-amount {
  font-size: 36px;
  font-weight: 800;
  line-height: 1.05;
  letter-spacing: -0.02em;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.available-amount.amount-frozen {
  color: #bae6fd;
}

.card-progress-section {
  display: flex;
  flex-direction: column;
  gap: 12px;
  width: 100%;
}

.progress-row {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.progress-info {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 12px;
  font-weight: 500;
}

.progress-title {
  color: var(--text-muted);
}

.progress-values {
  font-variant-numeric: tabular-nums;
}

.progress-remain {
  color: #b3c5ff;
  font-weight: 600;
  margin-left: 4px;
}

.month-card-face.is-frozen .progress-remain {
  color: #bae6fd;
}

.progress-track {
  width: 100%;
  height: 6px;
  background-color: var(--track-bg);
  border-radius: 999px;
  overflow: hidden;
  box-shadow: inset 0 1px 2px rgba(0, 0, 0, 0.45);
}

.progress-fill {
  height: 100%;
  background: linear-gradient(90deg, var(--quota-start), var(--quota-end));
  border-radius: 999px;
  transition: width 0.35s cubic-bezier(0.4, 0, 0.2, 1);
}

.progress-fill.is-low {
  background: linear-gradient(90deg, #f59e0b, #fb7185);
}

.progress-fill.is-frozen {
  background: linear-gradient(90deg, #60a5fa, #bae6fd);
}

.card-spacer {
  flex-grow: 1;
  min-height: 14px;
}

.card-info-message {
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-muted);
  margin-bottom: 14px;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.info-highlight {
  color: var(--text-main);
  font-weight: 600;
}

.info-dot {
  opacity: 0.5;
}

.card-divider {
  border: none;
  height: 1px;
  background-color: var(--divider-color);
  margin: 0 0 14px 0;
}

.pass-footer {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 18px;
}

.footer-field {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.footer-label {
  font-size: 11px;
  color: var(--text-muted);
  letter-spacing: 0.04em;
}

.footer-value {
  font-size: 13px;
  font-weight: 500;
  overflow-wrap: anywhere;
}

.code-value {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  letter-spacing: 0.06em;
}

.expiry-field {
  text-align: right;
}

.month-card-sheen {
  position: absolute;
  inset: 0;
  z-index: 20;
  pointer-events: none;
  background: radial-gradient(
    circle at var(--light-x, 50%) var(--light-y, 50%),
    rgba(255, 255, 255, var(--light-opacity, 0)) 0%,
    transparent 60%
  );
  mix-blend-mode: overlay;
  transition: background 0.1s ease-out;
}

@media (max-width: 639px) {
  .month-card-face {
    min-height: 0;
  }

  .month-card-content {
    padding: 20px;
  }

  .pass-header {
    flex-wrap: wrap;
    margin-bottom: 14px;
  }

  .card-main {
    flex-direction: column;
    align-items: flex-start;
    gap: 14px;
    margin-bottom: 16px;
  }

  .card-available {
    text-align: left;
    max-width: 100%;
    width: 100%;
  }

  .available-amount {
    font-size: 32px;
  }

  .pass-footer {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
  }

  .expiry-field {
    text-align: left;
    grid-column: 1 / -1;
  }
}

@media (prefers-reduced-motion: reduce), (pointer: coarse) {
  .month-card-face {
    transition: none;
    transform: none !important;
  }
  .month-card-sheen {
    display: none;
  }
  .progress-fill {
    transition: none;
  }
}
</style>
