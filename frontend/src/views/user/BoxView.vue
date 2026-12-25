<template>
  <AppLayout>
    <div class="box-page mx-auto w-full min-w-0 max-w-4xl space-y-8 pb-8">
      <!-- Loading -->
      <div v-if="loading" class="card flex flex-col items-center justify-center gap-3 py-20">
        <svg class="h-7 w-7 animate-spin text-primary-500" fill="none" viewBox="0 0 24 24">
          <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
          <path
            class="opacity-75"
            fill="currentColor"
            d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
          ></path>
        </svg>
        <p class="text-sm text-gray-500 dark:text-dark-400">{{ t('luckyBox.loading') }}</p>
      </div>

      <!-- Load error -->
      <div v-else-if="loadError" class="card py-16 text-center">
        <div class="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl bg-red-500/10 text-red-500">
          <Icon name="exclamationCircle" size="lg" />
        </div>
        <p class="mt-4 text-sm font-medium text-gray-800 dark:text-gray-200">{{ loadError }}</p>
        <button class="btn btn-secondary mt-5" data-testid="box-retry-bootstrap" @click="fetchBootstrap">
          {{ t('luckyBox.retry') }}
        </button>
      </div>

      <!-- No campaign -->
      <div v-else-if="!campaign" class="card empty-state py-16">
        <div class="empty-state-icon flex items-center justify-center rounded-2xl bg-gray-100 dark:bg-dark-800">
          <Icon name="gift" size="xl" class="text-gray-400 dark:text-dark-500" />
        </div>
        <p class="empty-state-title">{{ t('luckyBox.noCampaignTitle') }}</p>
        <p class="empty-state-description">{{ t('luckyBox.noCampaignDescription') }}</p>
      </div>

      <!-- Upcoming / ended -->
      <div v-else-if="!isCampaignActive" class="card empty-state py-16">
        <div class="empty-state-icon flex items-center justify-center rounded-2xl bg-gray-100 dark:bg-dark-800">
          <Icon name="clock" size="xl" class="text-gray-400 dark:text-dark-500" />
        </div>
        <p class="empty-state-title">
          {{ campaignPhase === 'upcoming' ? t('luckyBox.upcomingTitle') : t('luckyBox.endedTitle') }}
        </p>
        <p class="mt-1 text-sm font-semibold text-gray-800 dark:text-gray-200">{{ campaign.name }}</p>
        <p class="empty-state-description mt-1">
          {{ t('luckyBox.campaignWindow', { start: formatDateTime(campaign.startAt), end: formatDateTime(campaign.endAt) }) }}
        </p>
      </div>

      <!-- Active campaign -->
      <template v-else>
        <!-- Editorial Header -->
        <header class="flex flex-wrap items-end justify-between gap-4">
          <div class="min-w-0 space-y-1.5">
            <div class="flex flex-wrap items-center gap-2 text-xs font-medium text-gray-500 dark:text-dark-400">
              <span class="inline-flex items-center gap-1.5 font-semibold text-emerald-600 dark:text-emerald-400">
                <span class="h-2 w-2 rounded-full bg-emerald-500 shadow-[0_0_8px_rgba(16,185,129,0.7)]"></span>
                {{ t('luckyBox.liveBadge') }}
              </span>
              <span aria-hidden="true">·</span>
              <span class="inline-flex items-center gap-1 tabular-nums" :title="t('luckyBox.deadline', { time: formatDateTime(campaign.endAt) })">
                <Icon name="clock" size="xs" />
                <span class="font-mono">{{ countdownText || t('luckyBox.deadline', { time: formatDateTime(campaign.endAt) }) }}</span>
              </span>
            </div>
            <h1 class="break-words text-2xl font-bold text-gray-900 dark:text-white sm:text-3xl">
              {{ campaign.name }}
            </h1>
          </div>

          <div class="flex flex-wrap items-center gap-2.5">
            <button
              v-if="dailyFree"
              type="button"
              data-testid="box-daily"
              class="box-free-pill"
              :title="t('luckyBox.dailyHint')"
              :disabled="drawPending || hasUnresolvedDraw || dailyFree.remaining <= 0"
              @click="selectFreeTier"
            >
              <Icon name="sparkles" size="xs" class="shrink-0" />
              <span>{{ t('luckyBox.dailyFree', { tier: tierName(dailyFree.cardTier) }) }}</span>
              <strong class="font-mono tabular-nums" aria-live="polite">
                {{ dailyFree.remaining }} / {{ dailyFree.quantity }}
              </strong>
            </button>

            <div class="box-total-pill">
              <span class="text-xs text-gray-500 dark:text-dark-400">
                {{ t(dailyFree || grants.length ? 'luckyBox.totalAvailable' : 'luckyBox.myCards') }}
              </span>
              <strong class="font-mono text-sm font-bold tabular-nums text-gray-900 dark:text-white">
                {{ availableCards }}
              </strong>
            </div>
          </div>
        </header>

        <!-- Daily Free Reset Hint -->
        <p v-if="dailyFree" class="-mt-5 text-xs text-gray-500 dark:text-dark-400">
          {{ t('luckyBox.dailyHint') }}
        </p>

        <section v-if="grants.length" class="space-y-2">
          <h2 class="flex items-center gap-2 text-sm font-semibold"><Icon name="gift" size="sm" />{{ t('luckyBox.timedTitle') }}</h2>
          <div class="divide-y divide-emerald-200 rounded-lg bg-emerald-50 px-4 text-emerald-900 dark:divide-emerald-800 dark:bg-emerald-900/20 dark:text-emerald-100">
            <div v-for="gift in grants" :key="gift.batchId" data-testid="box-grant" class="flex flex-wrap items-center justify-between gap-2 py-3">
              <div>
                <strong class="text-sm">{{ tierName(gift.cardTier) }} × {{ gift.remaining }}</strong>
                <p class="text-xs">{{ t('luckyBox.timedDeadline', { time: formatDateTime(gift.expiresAt) }) }}</p>
              </div>
              <time class="font-mono font-semibold tabular-nums" :datetime="gift.expiresAt">{{ countdown(gift.expiresAt) }}</time>
            </div>
          </div>
        </section>

        <!-- F1 Obsidian Glass Macropad Matrix -->
        <section class="space-y-3">
          <BoxReel
            :key="userId"
            ref="reel"
            :prizes="prizes"
            :tier="selectedTier"
            :waiting="drawPending && !opening"
          >
            <template #center="{ pressed }">
              <button
                type="button"
                class="box-launch-key"
                :class="[`box-launch-key--${selectedTier}`, { 'is-pressed': pressed || drawPending }]"
                data-testid="box-open"
                :disabled="drawPending || hasUnresolvedDraw || selectedTierCount <= 0"
                @click="startDraw"
              >
                <span
                  v-if="!drawPending && !hasUnresolvedDraw && selectedTierCount > 0"
                  class="box-launch-key__ring"
                  aria-hidden="true"
                ></span>

                <span class="box-launch-key__eyebrow">
                  {{ usingGrant ? t('luckyBox.timedShort') : usingFree ? t('luckyBox.freeShort') : tierLabel(selectedTier) }}
                </span>

                <span class="box-launch-key__title">
                  <svg
                    v-if="drawPending"
                    class="h-5 w-5 animate-spin"
                    fill="none"
                    viewBox="0 0 24 24"
                    aria-hidden="true"
                  >
                    <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
                    <path
                      class="opacity-75"
                      fill="currentColor"
                      d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
                    ></path>
                  </svg>
                  <span v-else>{{ t('luckyBox.open') }}</span>
                  <span v-if="drawPending" class="sr-only">{{ t('luckyBox.opening') }}</span>
                </span>

                <span class="box-launch-key__count">
                  {{ t('luckyBox.cardsUnit', { count: sourceCount }) }}
                </span>
              </button>
            </template>

            <template #dock>
              <div class="grid grid-cols-3 gap-1.5 sm:gap-2">
                <button
                  v-for="tier in tiers"
                  :key="tier.value"
                  type="button"
                  :disabled="tier.count <= 0 || hasUnresolvedDraw || drawPending"
                  :aria-pressed="selectedTier === tier.value"
                  :data-testid="`box-tier-${tier.value}`"
                  class="box-rocker"
                  :class="[
                    `box-rocker--${tier.value}`,
                    { 'is-active': selectedTier === tier.value },
                  ]"
                  @click="selectedTier = tier.value"
                >
                  <span class="flex min-w-0 items-center gap-1.5">
                    <span class="box-rocker__dot" aria-hidden="true"></span>
                    <span class="truncate text-xs font-bold">{{ tier.label }}</span>
                    <span
                      v-if="dailyFree?.cardTier === tier.value && dailyFree.remaining > 0"
                      class="hidden rounded px-1 py-0.5 text-[10px] font-bold leading-none sm:inline-block"
                      style="background: rgba(245, 176, 65, 0.2); color: #f5b041"
                    >
                      {{ t('luckyBox.freeShort') }}
                    </span>
                  </span>
                  <span class="font-mono text-sm font-extrabold tabular-nums sm:text-base">
                    {{ tier.count }}
                  </span>
                </button>
              </div>
            </template>
          </BoxReel>

          <p v-if="selectedTierCount <= 0" class="text-center text-xs text-gray-500 dark:text-dark-400">
            {{ t('luckyBox.noCards') }}
          </p>
        </section>

        <p v-if="opening" class="sr-only" data-testid="box-opening" role="status">{{ t('luckyBox.opening') }}</p>

        <!-- Prize Pool Spectrum & Detail Grid -->
        <section class="space-y-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h2 class="flex items-center gap-2 text-sm font-semibold text-gray-900 dark:text-white">
              <Icon name="sparkles" size="sm" class="text-primary-500" />
              {{ t('luckyBox.prizesTitle') }}
            </h2>
            <span class="rounded-full px-2.5 py-0.5 text-xs font-semibold" :class="tierBadgeClass(selectedTier)">
              {{ tierLabel(selectedTier) }}
            </span>
          </div>

          <div v-if="prizes.length === 0" class="card py-8 text-center text-sm text-gray-500 dark:text-dark-400">
            {{ t('luckyBox.emptyPrizes') }}
          </div>

          <template v-else>
            <!-- Continuous Probability Spectrum Strip -->
            <div class="flex h-2 w-full gap-0.5 overflow-hidden rounded-full bg-gray-200/70 dark:bg-dark-800" aria-hidden="true">
              <div
                v-for="prize in prizes"
                :key="`spec-${prize.id}`"
                class="h-full transition-all duration-300 first:rounded-l-full last:rounded-r-full"
                :style="{
                  width: `${Math.max(0, tierProbability(prize))}%`,
                  backgroundColor: rarityColor(prize.rarity),
                }"
              ></div>
            </div>

            <ul class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
              <li
                v-for="prize in prizes"
                :key="prize.id"
                class="box-prize-card"
                :data-testid="`box-prize-${prize.id}`"
              >
                <div
                  class="flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-xl"
                  :style="{ backgroundColor: `${rarityColor(prize.rarity)}1c`, color: rarityColor(prize.rarity) }"
                >
                  <Icon :name="prize.type === 'extra_draw' ? 'refresh' : 'gift'" size="md" />
                </div>
                <div class="min-w-0 flex-1">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <p class="break-words text-sm font-semibold text-gray-900 dark:text-white">
                      {{ prize.name }}
                    </p>
                    <span
                      class="inline-flex items-center rounded-full px-2 py-0.5 text-xs font-semibold"
                      :style="{ color: rarityColor(prize.rarity), backgroundColor: `${rarityColor(prize.rarity)}1a` }"
                    >
                      {{ t(`luckyBox.rarity${capitalize(prize.rarity)}`) }}
                    </span>
                  </div>
                  <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
                    {{ prize.displayText }}
                    <template v-if="prize.type === 'balance' && prize.amount !== null">
                      · ${{ prize.amount.toFixed(2) }}
                    </template>
                  </p>
                </div>
                <div class="w-20 flex-shrink-0 text-right">
                  <p class="font-mono text-sm font-bold tabular-nums" :style="{ color: rarityColor(prize.rarity) }">
                    {{ tierProbability(prize).toFixed(2) }}%
                  </p>
                  <div class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700">
                    <div
                      class="h-full rounded-full transition-all duration-300"
                      :style="{ width: `${Math.min(100, tierProbability(prize))}%`, backgroundColor: rarityColor(prize.rarity) }"
                    ></div>
                  </div>
                </div>
              </li>
            </ul>
          </template>
        </section>

        <!-- Quiet Tabbed Footer: Rules & History (v-show preserves DOM test contracts) -->
        <section class="space-y-4 border-t border-gray-200/80 pt-6 dark:border-dark-700/80">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div class="flex items-center gap-5">
              <button
                v-if="progress.length > 0"
                type="button"
                class="box-tab-btn"
                :class="{ 'is-active': activeBottomTab === 'rules' }"
                @click="activeBottomTab = 'rules'"
              >
                <Icon name="gift" size="sm" />
                {{ t('luckyBox.rulesTitle') }}
              </button>
              <button
                type="button"
                class="box-tab-btn"
                :class="{ 'is-active': activeBottomTab === 'history' || progress.length === 0 }"
                @click="activeBottomTab = 'history'"
              >
                <Icon name="clock" size="sm" />
                {{ t('luckyBox.historyTitle') }}
                <span v-if="draws.length > 0" class="font-mono text-xs opacity-70">({{ draws.length }})</span>
              </button>
            </div>

            <button
              class="btn btn-secondary btn-sm"
              data-testid="box-refresh"
              :disabled="loading || drawPending"
              @click="fetchBootstrap"
            >
              <Icon name="refresh" size="xs" />
              {{ t('luckyBox.refresh') }}
            </button>
          </div>

          <!-- How to earn cards -->
          <div
            v-if="progress.length > 0"
            v-show="activeBottomTab === 'rules'"
            data-testid="box-rules"
          >
            <ul class="grid grid-cols-1 gap-3 md:grid-cols-2">
              <li
                v-for="(rule, index) in progress"
                :key="index"
                class="box-subtle-panel space-y-2.5 p-4 text-sm"
                :data-testid="`box-rule-${index}`"
              >
                <p class="font-medium leading-relaxed text-gray-900 dark:text-white">{{ ruleText(rule) }}</p>
                <template v-if="rule.mode === 'threshold' && rule.threshold">
                  <div class="h-1.5 overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700">
                    <div
                      class="h-full rounded-full bg-amber-500 transition-all duration-300"
                      :style="{ width: `${Math.min(100, (rule.amount / rule.threshold) * 100)}%` }"
                    ></div>
                  </div>
                  <p class="text-xs tabular-nums text-gray-500 dark:text-dark-400">
                    {{ t('luckyBox.ruleProgress', { amount: money(rule, rule.amount), threshold: money(rule, rule.threshold), remaining: money(rule, rule.remaining), earned: rule.cardsEarned }) }}
                  </p>
                </template>
                <p v-else class="text-xs text-gray-500 dark:text-dark-400">
                  {{ t('luckyBox.ruleEarned', { earned: rule.cardsEarned }) }}
                </p>
              </li>
            </ul>
          </div>

          <!-- History -->
          <div v-show="activeBottomTab === 'history' || progress.length === 0">
            <p v-if="draws.length === 0" class="py-8 text-center text-sm text-gray-500 dark:text-dark-400">
              {{ t('luckyBox.historyEmpty') }}
            </p>
            <ul v-else class="divide-y divide-gray-200/70 rounded-2xl border border-gray-200/70 bg-white/60 px-4 dark:divide-dark-700/70 dark:border-dark-700/70 dark:bg-dark-900/40">
              <li
                v-for="draw in draws"
                :key="draw.id"
                class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:justify-between"
                :data-testid="`box-draw-${draw.id}`"
              >
                <div class="flex min-w-0 items-center gap-3">
                  <span
                    class="h-2.5 w-2.5 shrink-0 rounded-full"
                    :style="{
                      backgroundColor: rarityColor(draw.prize?.rarity),
                      boxShadow: `0 0 8px ${rarityColor(draw.prize?.rarity)}66`,
                    }"
                    aria-hidden="true"
                  ></span>
                  <div class="min-w-0">
                    <p class="text-sm font-semibold text-gray-900 dark:text-white">
                      {{ draw.prize?.name ?? '—' }}
                      <span class="ml-2 inline-flex rounded-full bg-gray-100 px-2 py-0.5 text-xs font-medium text-gray-600 dark:bg-dark-800 dark:text-dark-300">
                        {{ tierLabel(draw.cardTier) }}
                      </span>
                    </p>
                    <p class="mt-0.5 font-mono text-xs tabular-nums text-gray-500 dark:text-dark-400">
                      {{ formatDateTime(draw.createdAt) }}
                    </p>
                  </div>
                </div>
                <div class="flex flex-shrink-0 items-center gap-2">
                  <span
                    class="inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-semibold"
                    :class="statusBadgeClass(draw.status)"
                  >
                    {{ statusLabel(draw.status) }}
                  </span>
                  <button
                    v-if="draw.status === 'delivery_failed'"
                    class="btn btn-secondary btn-sm"
                    :data-testid="`box-retry-delivery-${draw.id}`"
                    :disabled="drawPending || hasUnresolvedDraw"
                    @click="retryDelivery(draw)"
                  >
                    {{ t('luckyBox.retryDelivery') }}
                  </button>
                </div>
              </li>
            </ul>
          </div>
        </section>
      </template>

      <!-- Recovery is independent of the currently active campaign. -->
      <section
        v-if="(lastDraw || pendingRequest || drawFailedMessage || drawNotice) && !opening"
        class="card space-y-3 p-6 text-center"
        data-testid="box-result"
        aria-live="polite"
      >
        <template v-if="lastDraw?.prize">
          <span
            class="inline-flex items-center rounded-full px-3 py-0.5 text-xs font-bold"
            :style="{ color: rarityColor(lastDraw.prize.rarity), backgroundColor: `${rarityColor(lastDraw.prize.rarity)}1a` }"
          >
            {{ t(`luckyBox.rarity${capitalize(lastDraw.prize.rarity)}`) }}
          </span>
          <p class="break-words text-xl font-bold text-gray-900 dark:text-white">{{ lastDraw.prize.name }}</p>
          <p
            v-if="lastDraw.prize.type === 'balance' && lastDraw.prize.amount !== null"
            class="font-mono text-2xl font-extrabold tabular-nums"
            :style="{ color: rarityColor(lastDraw.prize.rarity) }"
          >
            ${{ lastDraw.prize.amount.toFixed(2) }}
          </p>
          <p class="text-sm text-gray-500 dark:text-dark-400">{{ statusLabel(lastDraw.status) }}</p>
          <button
            v-if="lastDraw.status === 'delivery_failed' || lastDraw.status === 'selected'"
            class="btn btn-secondary"
            :disabled="drawPending || hasUnresolvedDraw"
            @click="retryDelivery(lastDraw)"
          >
            {{ t('luckyBox.retryDelivery') }}
          </button>
        </template>
        <p v-if="drawFailedMessage" class="text-sm text-red-600 dark:text-red-400" data-testid="box-draw-error">
          {{ drawFailedMessage }}
        </p>
        <p v-if="drawNotice" class="text-sm text-gray-600 dark:text-dark-300">{{ drawNotice }}</p>
        <template v-if="pendingRequest">
          <p class="text-sm text-amber-700 dark:text-amber-400">{{ t('luckyBox.unresolvedDraw') }}</p>
          <button class="btn btn-secondary" data-testid="box-retry-draw" :disabled="drawPending" @click="retryDraw">
            {{ t('luckyBox.retryDraw') }}
          </button>
        </template>
      </section>
    </div>

    <!-- Refined Obsidian Glass Reveal Dialog -->
    <BaseDialog :show="showResultPopup && !!lastDraw?.prize" :title="revealTitle" width="narrow" @close="showResultPopup = false">
      <div
        v-if="lastDraw?.prize"
        class="box-reveal"
        :style="{ '--reward-color': rarityColor(lastDraw.prize.rarity) }"
        data-testid="box-reveal"
      >
        <div class="box-reveal__beam" aria-hidden="true"></div>
        <span class="box-reveal__rarity">
          {{ t(`luckyBox.rarity${capitalize(lastDraw.prize.rarity)}`) }}
        </span>
        <div class="box-reveal__reward">
          <span class="box-reveal__ring" aria-hidden="true"></span>
          <span v-if="lastDraw.prize.type === 'balance' && lastDraw.prize.amount !== null" class="box-reveal__amount">
            ${{ lastDraw.prize.amount.toFixed(2) }}
          </span>
          <Icon
            v-else
            :name="lastDraw.prize.type === 'extra_draw' ? 'refresh' : 'gift'"
            size="xl"
            class="relative z-10 h-16 w-16"
          />
        </div>
        <p class="break-words text-xl font-bold text-gray-900 dark:text-white">{{ lastDraw.prize.name }}</p>
        <p
          class="mt-2 text-sm"
          :class="lastDraw.status === 'delivery_failed' ? 'text-red-600 dark:text-red-400' : 'text-gray-500 dark:text-dark-300'"
        >
          {{ statusLabel(lastDraw.status) }}
        </p>
      </div>
      <template #footer>
        <div class="flex w-full items-center gap-2.5">
          <button
            class="btn flex-1"
            :class="canQuickReplay ? 'btn-secondary' : 'btn-primary'"
            data-testid="box-reveal-close"
            @click="showResultPopup = false"
          >
            <Icon name="check" size="sm" />
            {{ lastDraw?.status === 'delivered' ? t('luckyBox.resultClose') : t('luckyBox.resultDismiss') }}
          </button>
          <button
            v-if="canQuickReplay"
            class="btn btn-primary flex-1"
            data-testid="box-reveal-again"
            @click="replayDraw"
          >
            <Icon name="sparkles" size="sm" />
            {{ t('luckyBox.openAgain') }}
          </button>
        </div>
      </template>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  getBoxBootstrap,
  createBoxDraw,
  recoverBoxDraw,
  type BoxBootstrap,
  type BoxCardTier,
  type BoxDraw,
  type BoxPrize,
  type BoxProgressEntry,
  type BoxRarity,
  type BoxDrawRequest,
  type BoxDrawResponse,
} from '@/api/luckyBox'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import BoxReel from '@/components/luckyBox/BoxReel.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useAuthStore } from '@/stores/auth'
import { formatBeijingDateTime as formatDateTime } from '@/utils/beijingDateTime'

const { t } = useI18n()
const authStore = useAuthStore()
const userId = computed(() => (authStore.user ? String(authStore.user.id) : ''))

const bootstrap = ref<BoxBootstrap | null>(null)
const loading = ref(false)
const loadError = ref('')
let bootstrapController: AbortController | null = null

const campaign = computed(() => bootstrap.value?.campaign ?? null)
const availableCards = ref(0)
const availableCardsByTier = ref<Record<BoxCardTier, number>>({ low: 0, medium: 0, high: 0 })
const prizes = computed<BoxPrize[]>(() => bootstrap.value?.prizes ?? [])
const progress = computed<BoxProgressEntry[]>(() => bootstrap.value?.progress ?? [])
const activeBottomTab = ref<'rules' | 'history'>('rules')

const money = (rule: BoxProgressEntry, value: number) =>
  `${rule.source === 'order' && rule.orderType === 'month_card' ? '¥' : '$'}${Number(value).toFixed(2).replace(/\.?0+$/, '')}`
const tierName = (tier: BoxCardTier) => t(`luckyBox.tier${capitalize(tier)}`)
const ruleText = (rule: BoxProgressEntry) => {
  const group = rule.groupId ? t('luckyBox.ruleGroup', { name: rule.groupName || `#${rule.groupId}` }) : ''
  const reward = t('luckyBox.ruleReward', { quantity: rule.quantity, tier: tierName(rule.cardTier) })
  if (rule.source === 'order') {
    const order = t(`luckyBox.ruleOrder_${rule.orderType ?? 'subscription'}`)
    return rule.mode === 'per_order'
      ? t('luckyBox.rulePerOrder', { group, order, reward })
      : t('luckyBox.ruleOrderThreshold', { group, order, threshold: money(rule, rule.threshold ?? 0), reward })
  }
  return t('luckyBox.ruleUsage', {
    group,
    billing: t(`luckyBox.ruleBilling_${rule.billing ?? 'balance'}`),
    threshold: money(rule, rule.threshold ?? 0),
    reward,
  })
}
const draws = ref<BoxDraw[]>([])

const selectedTier = ref<BoxCardTier>('low')
const dailyFree = computed(() => bootstrap.value?.dailyFree)
const grants = computed(() => bootstrap.value?.grants ?? [])
const dailyDeadline = computed(() => dailyFree.value?.remaining && campaign.value
  ? Math.min(Date.parse(dailyFree.value.resetsAt), Date.parse(campaign.value.endAt))
  : Infinity)
// Batches are sorted by the server. At a tie the daily draw wins.
const usingGrant = computed(() => {
  const gift = grants.value.find(g => g.cardTier === selectedTier.value)
  return gift && (dailyFree.value?.cardTier !== selectedTier.value || Date.parse(gift.expiresAt) < dailyDeadline.value) ? gift : undefined
})
const usingFree = computed(() => !usingGrant.value && dailyFree.value?.cardTier === selectedTier.value && dailyFree.value.remaining > 0)
const reel = ref<InstanceType<typeof BoxReel>>()

const TIER_ICONS: Record<BoxCardTier, 'sparkles' | 'fire' | 'trophy'> = {
  low: 'sparkles',
  medium: 'fire',
  high: 'trophy',
}

const tiers = computed(() => [
  { value: 'low' as BoxCardTier, label: t('luckyBox.tierLow'), count: availableCardsByTier.value.low, icon: TIER_ICONS.low },
  { value: 'medium' as BoxCardTier, label: t('luckyBox.tierMedium'), count: availableCardsByTier.value.medium, icon: TIER_ICONS.medium },
  { value: 'high' as BoxCardTier, label: t('luckyBox.tierHigh'), count: availableCardsByTier.value.high, icon: TIER_ICONS.high },
])

const selectedTierCount = computed(() => availableCardsByTier.value[selectedTier.value])
const sourceCount = computed(() =>
  usingGrant.value?.remaining ?? (usingFree.value ? dailyFree.value?.remaining : selectedTierCount.value)
)

const selectFreeTier = () => {
  if (!dailyFree.value || dailyFree.value.remaining <= 0 || drawPending.value || hasUnresolvedDraw.value) return
  selectedTier.value = dailyFree.value.cardTier
}

const tierBadgeClass = (tier: BoxCardTier) => {
  if (tier === 'high') return 'bg-amber-500/15 text-amber-600 dark:text-amber-400'
  if (tier === 'medium') return 'bg-blue-500/15 text-blue-600 dark:text-blue-400'
  return 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
}

// Campaign phase, driven by a ticking clock so an active page flips to
// upcoming/ended at the exact boundary.
const now = ref(Date.now())
let serverOffset = 0
const serverNow = () => Date.now() + serverOffset
function countdown(expires: string) {
  const s = Math.max(0, Math.ceil((Date.parse(expires) - now.value) / 1000))
  return [Math.floor(s / 3600), Math.floor(s / 60) % 60, s % 60].map(v => String(v).padStart(2, '0')).join(':')
}
const campaignPhase = computed<'upcoming' | 'active' | 'ended'>(() => {
  const c = campaign.value
  if (!c) return 'ended'
  const start = Date.parse(c.startAt)
  const end = Date.parse(c.endAt)
  if (c.status !== 'active') return ['upcoming', 'scheduled'].includes(c.status) ? 'upcoming' : 'ended'
  if (Number.isFinite(start) && now.value < start) return 'upcoming'
  if (Number.isFinite(end) && now.value >= end) return 'ended'
  return 'active'
})
const isCampaignActive = computed(() => campaignPhase.value === 'active')

const countdownText = computed(() => {
  const c = campaign.value
  if (!c) return ''
  const end = Date.parse(c.endAt)
  if (!Number.isFinite(end) || end <= now.value) return ''
  const sec = Math.floor((end - now.value) / 1000)
  const d = Math.floor(sec / 86400)
  const h = String(Math.floor((sec % 86400) / 3600)).padStart(2, '0')
  const m = String(Math.floor((sec % 3600) / 60)).padStart(2, '0')
  const s = String(sec % 60).padStart(2, '0')
  const formatted = d > 0 ? `${d}d ${h}:${m}:${s}` : `${h}:${m}:${s}`
  return t('luckyBox.countdownLabel', { time: formatted })
})

// Draw state
const drawPending = ref(false)
const opening = ref(false)
const lastDraw = ref<BoxDraw | null>(null)
const showResultPopup = ref(false)
const revealTitle = computed(() => {
  const draw = lastDraw.value
  if (!draw) return ''
  if (draw.status !== 'delivered') return statusLabel(draw.status)
  return t(draw.prize?.type === 'empty' ? 'luckyBox.prizeEmpty' : 'luckyBox.resultTitle')
})
const drawFailedMessage = ref('')
const drawNotice = ref('')
const pendingRequest = ref<BoxDrawRequest | null>(null)
const hasUnresolvedDraw = computed(() => pendingRequest.value !== null)
// A replay must never silently switch from a gift or daily slot to an ordinary card.
const replaySource = ref<BoxDrawRequest | null>(null)
const canQuickReplay = computed(
  () =>
    lastDraw.value?.status === 'delivered' &&
    replaySource.value !== null &&
    replaySource.value.campaignId === campaign.value?.id &&
    replaySource.value.cardTier === selectedTier.value &&
    replaySource.value.grantBatchId === usingGrant.value?.batchId &&
    replaySource.value.freeDay === (usingFree.value ? dailyFree.value?.day : undefined) &&
    !loading.value && !loadError.value &&
    isCampaignActive.value &&
    selectedTierCount.value > 0 &&
    !drawPending.value &&
    !hasUnresolvedDraw.value
)

let drawController: AbortController | null = null
let clockTimer: ReturnType<typeof setInterval> | null = null

// A draw whose outcome is unknown is persisted before the request is sent so a
// reload can resume the exact same idempotent requestId instead of starting a
// new draw. Scoped by authenticated user id; never resumed for another user.
const pendingStorageKey = (uid: string) => `sub2api_lucky_box_pending_draw:${uid}`

interface StoredPendingDraw extends BoxDrawRequest {
  userId: string
}

const pendingPayload = ({ requestId, campaignId, cardTier, freeDay, grantBatchId }: StoredPendingDraw): BoxDrawRequest =>
  ({ requestId, campaignId, cardTier, ...(freeDay ? { freeDay } : {}), ...(grantBatchId ? { grantBatchId } : {}) })

const readStoredPending = (uid: string): StoredPendingDraw | null => {
  try {
    const raw = localStorage.getItem(pendingStorageKey(uid))
    if (!raw) return null
    const parsed = JSON.parse(raw) as StoredPendingDraw
    if (parsed.userId !== uid) return null
    if (typeof parsed.requestId !== 'string' || typeof parsed.campaignId !== 'string') return null
    if (!['low', 'medium', 'high'].includes(parsed.cardTier)) return null
    return parsed
  } catch {
    return null
  }
}

const writeStoredPending = (entry: StoredPendingDraw): boolean => {
  try {
    localStorage.setItem(pendingStorageKey(entry.userId), JSON.stringify(entry))
    return true
  } catch {
    return false
  }
}

const clearStoredPending = (uid: string, requestId: string) => {
  try {
    if (readStoredPending(uid)?.requestId === requestId) localStorage.removeItem(pendingStorageKey(uid))
  } catch {
    // Ignore storage errors.
  }
}

const RARITY_COLORS: Record<BoxRarity, string> = {
  common: '#94a3b8',
  rare: '#38bdf8',
  epic: '#c084fc',
  legendary: '#f5b041',
}

const rarityColor = (rarity: BoxRarity | undefined) =>
  rarity ? RARITY_COLORS[rarity] : RARITY_COLORS.common

const capitalize = (value: string) => value.charAt(0).toUpperCase() + value.slice(1)

const tierProbability = (prize: BoxPrize) =>
  prize.probabilities?.[selectedTier.value] ?? prize.probability

const tierLabel = (tier: BoxCardTier) =>
  tier === 'low' ? t('luckyBox.tierLow') : tier === 'medium' ? t('luckyBox.tierMedium') : t('luckyBox.tierHigh')

const statusLabel = (status: BoxDraw['status']) => {
  switch (status) {
    case 'selected':
      return t('luckyBox.statusSelected')
    case 'delivered':
      return t('luckyBox.statusDelivered')
    case 'delivery_failed':
      return t('luckyBox.statusDeliveryFailed')
    case 'voided':
      return t('luckyBox.statusVoided')
  }
}

const statusBadgeClass = (status: BoxDraw['status']) =>
  status === 'delivered'
    ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-400'
    : status === 'delivery_failed'
      ? 'bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-400'
      : status === 'voided'
        ? 'bg-gray-200 text-gray-600 dark:bg-dark-700 dark:text-dark-400'
        : 'bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-400'

const upsertDraw = (draw: BoxDraw) => {
  const index = draws.value.findIndex((d) => d.id === draw.id)
  if (index >= 0) {
    draws.value.splice(index, 1, draw)
  } else {
    draws.value.unshift(draw)
  }
}

const applyDrawResponse = (response: BoxDrawResponse) => {
  if (bootstrap.value) {
    bootstrap.value.dailyFree = response.dailyFree
    bootstrap.value.grants = response.grants
  }
  availableCards.value = response.availableCards
  availableCardsByTier.value = response.availableCardsByTier
  upsertDraw(response.draw)
}

const pickDefaultTier = (byTier: Record<BoxCardTier, number>): BoxCardTier => {
  if (byTier.high > 0) return 'high'
  if (byTier.medium > 0) return 'medium'
  return 'low'
}

// After a reload, a persisted pending draw either already has its recorded
// outcome in bootstrap.draws (recover it, nothing to retry) or is genuinely
// unresolved (surface a resume UI — never auto-retry).
const recoverPendingDraw = () => {
  const uid = userId.value
  if (!uid || !bootstrap.value) return
  const stored = readStoredPending(uid)
  if (!stored) return
  const recorded = draws.value.find((d) => d.requestId === stored.requestId && d.campaignId === stored.campaignId && d.userId === uid)
  if (recorded) {
    if (['delivered', 'voided'].includes(recorded.status)) {
      pendingRequest.value = null
      clearStoredPending(uid, stored.requestId)
    } else {
      pendingRequest.value = pendingPayload(stored)
    }
    lastDraw.value = recorded
    drawFailedMessage.value = ''
    return
  }
  pendingRequest.value = pendingPayload(stored)
  drawFailedMessage.value = ''
}

const fetchBootstrap = async () => {
  if (drawPending.value) return
  bootstrapController?.abort()
  bootstrapController = new AbortController()
  const signal = bootstrapController.signal
  const uid = userId.value
  loading.value = true
  loadError.value = ''
  try {
    const data = await getBoxBootstrap(signal)
    if (signal.aborted || userId.value !== uid) return
    const serverTime = Date.parse(data.serverTime ?? '')
    serverOffset = Number.isFinite(serverTime) ? serverTime - Date.now() : 0
    now.value = serverNow()
    bootstrap.value = data
    availableCards.value = data.availableCards
    availableCardsByTier.value =
      data.availableCardsByTier ?? { low: data.availableCards, medium: 0, high: 0 }
    draws.value = data.draws
    const first = grants.value[0]
    selectedTier.value = first && Date.parse(first.expiresAt) < dailyDeadline.value
      ? first.cardTier : data.dailyFree?.remaining ? data.dailyFree.cardTier : pickDefaultTier(availableCardsByTier.value)
    if (data.progress.length === 0) activeBottomTab.value = 'history'
    recoverPendingDraw()
  } catch (error) {
    if (signal.aborted) return
    loadError.value =
      (error as { message?: string })?.message || t('luckyBox.loadFailed')
  } finally {
    if (!signal.aborted) loading.value = false
  }
}

const validDrawResponse = (value: BoxDrawResponse, payload: BoxDrawRequest, uid: string) => {
  const d = value?.draw
  return !!d && typeof d.id === 'string' && d.id.length > 0 && d.requestId === payload.requestId &&
    d.campaignId === payload.campaignId && d.cardTier === payload.cardTier && d.userId === uid &&
    ['selected', 'delivered', 'delivery_failed', 'voided'].includes(d.status) && !!d.prize &&
    typeof d.prize.name === 'string' && ['common', 'rare', 'epic', 'legendary'].includes(d.prize.rarity) &&
    ['balance', 'extra_draw', 'empty'].includes(d.prize.type) &&
    (d.prize.type !== 'balance' || (typeof d.prize.amount === 'number' && Number.isFinite(d.prize.amount) && d.prize.amount >= 0)) &&
    Number.isInteger(value.availableCards) && value.availableCards >= 0 &&
    (['low', 'medium', 'high'] as const).every(tier => Number.isInteger(value.availableCardsByTier?.[tier]) && value.availableCardsByTier[tier] >= 0)
}

const sendDraw = async (payload: BoxDrawRequest, recovery = false) => {
  now.value = serverNow()
  const uid = userId.value
  if (!uid || drawPending.value || (!recovery && (!isCampaignActive.value || payload.campaignId !== campaign.value?.id))) return
  drawController?.abort()
  drawController = new AbortController()
  const signal = drawController.signal
  drawPending.value = true
  drawFailedMessage.value = ''
  drawNotice.value = ''
  showResultPopup.value = false
  lastDraw.value = null
  opening.value = false
  try {
    let response: BoxDrawResponse
    if (recovery) {
      const recovered = await recoverBoxDraw(payload, signal)
      if (signal.aborted || userId.value !== uid) return
      if (recovered.found) response = recovered
      else {
        if (recovered.resolution) {
          if (recovered.resolution !== 'closed_without_draw' || recovered.userId !== uid ||
            recovered.requestId !== payload.requestId || recovered.campaignId !== payload.campaignId ||
            recovered.cardTier !== payload.cardTier) throw new Error(t('luckyBox.invalidDraw'))
          clearStoredPending(uid, payload.requestId)
          pendingRequest.value = null
          drawNotice.value = t('luckyBox.closedWithoutDraw')
          return
        }
        now.value = serverNow()
        if (!isCampaignActive.value || campaign.value?.id !== payload.campaignId) throw new Error(t('luckyBox.noRecordedDraw'))
        response = await createBoxDraw(payload, signal)
      }
    } else response = await createBoxDraw(payload, signal)
    if (signal.aborted || userId.value !== uid) return
    if (!validDrawResponse(response, payload, uid)) throw new Error(t('luckyBox.invalidDraw'))
    // Keep recovery durable until the fixed reward reaches a terminal state.
    if (['delivered', 'voided'].includes(response.draw.status)) {
      pendingRequest.value = null
      clearStoredPending(uid, payload.requestId)
    } else pendingRequest.value = payload
    if (!recovery && response.draw.status !== 'voided' && reel.value) {
      opening.value = true
      await reel.value.play(response.draw)
      if (signal.aborted || userId.value !== uid) return
    }
    if (response.draw.campaignId === campaign.value?.id) applyDrawResponse(response)
    lastDraw.value = response.draw
    opening.value = false
    replaySource.value = recovery ? null : payload
    showResultPopup.value = !recovery && response.draw.status !== 'voided'
  } catch (error) {
    if (signal.aborted || userId.value !== uid) return
    const reason = (error as { reason?: string })?.reason
    if (reason === 'BOX_FREE_CHANGED' || reason === 'BOX_GRANT_CHANGED') {
      clearStoredPending(uid, payload.requestId)
      pendingRequest.value = null
      drawNotice.value = t(reason === 'BOX_GRANT_CHANGED' ? 'luckyBox.grantChanged' : 'luckyBox.freeChanged')
      drawPending.value = false
      await fetchBootstrap()
      return
    }
    // Outcome unknown: keep the same requestId (in memory and in storage) and
    // only offer an idempotent retry — never a new draw.
    pendingRequest.value = payload
    lastDraw.value = null
    opening.value = false
    drawFailedMessage.value =
      (error as { message?: string })?.message || t('luckyBox.loadFailed')
  } finally {
    if (!signal.aborted) drawPending.value = false
  }
}

const startDraw = () => {
  now.value = serverNow()
  if (pendingRequest.value || drawPending.value) return
  if (selectedTierCount.value <= 0 || !isCampaignActive.value) return
  const uid = userId.value
  const campaignId = campaign.value?.id
  if (!uid || !campaignId) return
  const prior = readStoredPending(uid)
  if (prior) {
    pendingRequest.value = pendingPayload(prior)
    return
  }
  const payload = {
    requestId: `box-${crypto.randomUUID()}`, cardTier: selectedTier.value, campaignId,
    ...(usingGrant.value ? { grantBatchId: usingGrant.value.batchId } : {}),
    ...(usingFree.value ? { freeDay: dailyFree.value?.day } : {}),
  }
  if (!writeStoredPending({ userId: uid, ...payload })) {
    drawFailedMessage.value = t('luckyBox.storageUnavailable')
    return
  }
  reel.value?.prepareSound()
  pendingRequest.value = payload
  void sendDraw(payload)
}

const replayDraw = () => {
  if (!canQuickReplay.value) return
  showResultPopup.value = false
  startDraw()
}

const retryDraw = () => {
  if (!pendingRequest.value || drawPending.value) return
  void sendDraw(pendingRequest.value, true)
}

const retryDelivery = (draw: BoxDraw) => {
  if (drawPending.value || pendingRequest.value) return
  if (draw.userId !== userId.value) return
  const payload = { requestId: draw.requestId, cardTier: draw.cardTier, campaignId: draw.campaignId }
  if (!writeStoredPending({ userId: userId.value, ...payload })) {
    drawFailedMessage.value = t('luckyBox.storageUnavailable')
    return
  }
  pendingRequest.value = payload
  void sendDraw(payload, true)
}

// Account switch: never leak another user's pending request, result or retry.
watch(userId, (next, previous) => {
  if (previous === undefined || next === previous) return
  drawController?.abort()
  drawPending.value = false
  opening.value = false
  lastDraw.value = null
  replaySource.value = null
  showResultPopup.value = false
  drawFailedMessage.value = ''
  drawNotice.value = ''
  pendingRequest.value = null
  bootstrap.value = null
  draws.value = []
  availableCards.value = 0
  availableCardsByTier.value = { low: 0, medium: 0, high: 0 }
  if (next) void fetchBootstrap()
}, { flush: 'sync' })

onMounted(() => {
  void fetchBootstrap()
  clockTimer = setInterval(() => {
    now.value = serverNow()
    const c = campaign.value
    if (!c || loading.value || drawPending.value || loadError.value || now.value >= Date.parse(c.endAt)) return
    const reachedStart = campaignPhase.value === 'upcoming' && now.value >= Date.parse(c.startAt)
    const resetDue = dailyFree.value && now.value >= Date.parse(dailyFree.value.resetsAt)
    const grantExpired = grants.value[0] && now.value >= Date.parse(grants.value[0].expiresAt)
    if (reachedStart || resetDue || grantExpired) void fetchBootstrap()
  }, 1000)
})

onUnmounted(() => {
  bootstrapController?.abort()
  drawController?.abort()
  if (clockTimer !== null) {
    clearInterval(clockTimer)
    clockTimer = null
  }
})
</script>

<style scoped>
.box-free-pill {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 7px 13px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
  border: 1px solid rgba(245, 158, 11, 0.34);
  background: rgba(245, 158, 11, 0.12);
  color: #b45309;
  transition: transform 150ms ease, background-color 150ms ease;
}

.box-free-pill:hover:not(:disabled) {
  transform: translateY(-1px);
  background: rgba(245, 158, 11, 0.18);
}

.box-free-pill:disabled {
  cursor: default;
  opacity: 0.78;
}

.dark .box-free-pill {
  color: #fcd34d;
  background: rgba(245, 176, 65, 0.14);
  border-color: rgba(245, 176, 65, 0.34);
}

.box-total-pill {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 7px 14px;
  border-radius: 999px;
  border: 1px solid var(--surface-border);
  background: var(--surface-card);
  box-shadow: inset 0 1px 0 var(--surface-highlight);
}

/* Center Mechanical Launch Keycap */
.box-launch-key {
  --launch-bg: linear-gradient(135deg, #6ee7b7, #10b981);
  --launch-glow: rgba(16, 185, 129, 0.42);
  --launch-side: #057a55;
  position: relative;
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  width: 100%;
  padding: 12px 10px;
  border-radius: 18px;
  border: 1px solid rgba(255, 255, 255, 0.38);
  background: var(--launch-bg);
  color: #090b10;
  text-align: center;
  overflow: hidden;
  cursor: pointer;
  box-shadow:
    0 6px 0 var(--launch-side),
    0 14px 32px var(--launch-glow),
    inset 0 1px 0 rgba(255, 255, 255, 0.5);
  transition: transform 110ms ease, box-shadow 110ms ease, filter 160ms ease, opacity 160ms ease;
}

@media (min-width: 640px) {
  .box-launch-key {
    border-radius: 20px;
  }
}

.box-launch-key--medium {
  --launch-bg: linear-gradient(135deg, #93c5fd, #3b5bdb);
  --launch-glow: rgba(59, 91, 219, 0.45);
  --launch-side: #233899;
  color: #ffffff;
}

.box-launch-key--high {
  --launch-bg: linear-gradient(135deg, #fde68a, #d97706);
  --launch-glow: rgba(217, 119, 6, 0.48);
  --launch-side: #92400e;
  color: #090b10;
}

.box-launch-key:hover:not(:disabled) {
  filter: brightness(1.06);
  transform: translateY(-2px);
}

.box-launch-key:active:not(:disabled),
.box-launch-key.is-pressed {
  transform: translateY(5px);
  box-shadow:
    0 1px 0 var(--launch-side),
    0 4px 14px var(--launch-glow),
    inset 0 1px 0 rgba(255, 255, 255, 0.4);
}

.box-launch-key:disabled {
  opacity: 0.45;
  cursor: not-allowed;
  transform: none;
  box-shadow: 0 4px 0 var(--launch-side);
}

.box-launch-key__ring {
  position: absolute;
  width: min(72px, 80%);
  aspect-ratio: 1;
  border-radius: 999px;
  border: 2px solid rgba(255, 255, 255, 0.58);
  pointer-events: none;
  animation: launch-ring 2.2s ease-out infinite;
}

@keyframes launch-ring {
  0% {
    transform: scale(0.75);
    opacity: 0.7;
  }
  100% {
    transform: scale(1.65);
    opacity: 0;
  }
}

.box-launch-key__eyebrow {
  position: relative;
  z-index: 2;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 11px;
  font-weight: 800;
  letter-spacing: 0;
  opacity: 0.82;
}

.box-launch-key__title {
  position: relative;
  z-index: 2;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  font-size: 15px;
  font-weight: 900;
  letter-spacing: 0;
  line-height: 1.15;
}

@media (min-width: 640px) {
  .box-launch-key__title {
    font-size: 18px;
  }
}

.box-launch-key__count {
  position: relative;
  z-index: 2;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-variant-numeric: tabular-nums;
  font-size: 11px;
  font-weight: 700;
  opacity: 0.84;
}

/* Integrated Bottom Tier Rocker Switches */
.box-rocker {
  --rocker-color: #10b981;
  --rocker-glow: rgba(16, 185, 129, 0.25);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  min-width: 0;
  padding: 10px 12px;
  border-radius: 13px;
  border: 1px solid transparent;
  background: transparent;
  color: #64748b;
  cursor: pointer;
  transition: background-color 150ms ease, border-color 150ms ease, color 150ms ease, box-shadow 150ms ease;
}

.dark .box-rocker {
  color: #9ba3b4;
}

.box-rocker--medium {
  --rocker-color: #3b5bdb;
  --rocker-glow: rgba(59, 91, 219, 0.28);
}

.dark .box-rocker--medium {
  --rocker-color: #60a5fa;
  --rocker-glow: rgba(96, 165, 250, 0.34);
}

.box-rocker--high {
  --rocker-color: #d97706;
  --rocker-glow: rgba(217, 119, 6, 0.28);
}

.dark .box-rocker--high {
  --rocker-color: #f5b041;
  --rocker-glow: rgba(245, 176, 65, 0.36);
}

.box-rocker:hover:not(:disabled):not(.is-active) {
  background: rgba(15, 23, 42, 0.04);
  color: #0f172a;
}

.dark .box-rocker:hover:not(:disabled):not(.is-active) {
  background: rgba(255, 255, 255, 0.045);
  color: #f8fafc;
}

.box-rocker.is-active {
  background: var(--surface-card);
  border-color: var(--rocker-color);
  color: var(--rocker-color);
  box-shadow: 0 4px 16px var(--rocker-glow), inset 0 1px 0 var(--surface-highlight);
}

.box-rocker:disabled {
  opacity: 0.38;
  cursor: not-allowed;
}

@media (max-width: 479px) {
  .box-rocker {
    flex-direction: column;
    gap: 2px;
    padding: 6px 2px;
  }

  .box-rocker__dot {
    display: none;
  }

  .box-launch-key {
    padding-inline: 3px;
  }
}

.box-rocker__dot {
  width: 8px;
  height: 8px;
  flex-shrink: 0;
  border-radius: 999px;
  background: var(--rocker-color);
}

.box-rocker.is-active .box-rocker__dot {
  box-shadow: 0 0 8px var(--rocker-color);
}

/* Prize Cards & Subtle Panels */
.box-prize-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 14px;
  border-radius: 16px;
  border: 1px solid var(--surface-border);
  background: var(--surface-card);
  box-shadow: inset 0 1px 0 var(--surface-highlight);
  transition: border-color 160ms ease, transform 160ms ease;
}

.box-prize-card:hover {
  border-color: var(--surface-border-strong);
  transform: translateY(-1px);
}

.box-subtle-panel {
  border-radius: 16px;
  border: 1px solid var(--surface-border);
  background: var(--surface-card);
  box-shadow: inset 0 1px 0 var(--surface-highlight);
}

.box-tab-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding-bottom: 8px;
  border-bottom: 2px solid transparent;
  font-size: 14px;
  font-weight: 600;
  color: #64748b;
  transition: color 150ms ease, border-color 150ms ease;
}

.dark .box-tab-btn {
  color: #8b93a4;
}

.box-tab-btn.is-active {
  color: #0f172a;
  border-bottom-color: var(--accent-focus);
}

.dark .box-tab-btn.is-active {
  color: #ffffff;
}

/* Result Reveal Dialog */
.box-reveal {
  position: relative;
  padding: 12px 0 16px;
  text-align: center;
}

.box-reveal__beam {
  position: absolute;
  top: -16px;
  left: 10%;
  right: 10%;
  height: 3px;
  border-radius: 999px;
  background: linear-gradient(90deg, transparent, var(--reward-color), transparent);
}

.box-reveal__rarity {
  display: inline-flex;
  align-items: center;
  padding: 3px 12px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--reward-color) 16%, transparent);
  color: var(--reward-color);
  font-size: 12px;
  font-weight: 700;
}

.box-reveal__reward {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 148px;
  margin: 16px 0;
  border-radius: 20px;
  border: 1px solid color-mix(in srgb, var(--reward-color) 36%, transparent);
  background: color-mix(in srgb, var(--reward-color) 10%, transparent);
  color: var(--reward-color);
  overflow: hidden;
  animation: reward-arrive 360ms cubic-bezier(0.16, 1, 0.3, 1);
}

.box-reveal__ring {
  position: absolute;
  width: 96px;
  height: 96px;
  border-radius: 999px;
  border: 2px solid var(--reward-color);
  pointer-events: none;
  animation: launch-ring 1.9s ease-out infinite;
}

.box-reveal__amount {
  position: relative;
  z-index: 2;
  max-width: 100%;
  overflow-wrap: anywhere;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-variant-numeric: tabular-nums;
  font-size: 46px;
  line-height: 1.15;
  font-weight: 800;
  letter-spacing: 0;
}

@keyframes reward-arrive {
  from {
    opacity: 0;
    transform: scale(0.86) translateY(8px);
  }
  to {
    opacity: 1;
    transform: scale(1) translateY(0);
  }
}

@media (prefers-reduced-motion: reduce) {
  .box-launch-key__ring,
  .box-reveal__ring,
  .box-reveal__reward {
    animation: none !important;
  }
}
</style>
