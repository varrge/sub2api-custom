<template>
  <header class="app-header sticky top-0 z-30 border-b backdrop-blur-xl lg:top-2.5 lg:rounded-t-[17px]" style="background: var(--surface-header); border-color: var(--surface-border);">
    <HolidayHeaderAccent />
    <div class="header-inner relative flex min-h-14 flex-wrap items-center justify-between gap-x-2 gap-y-1 px-2 py-1 sm:px-4 md:px-6">
      <!-- Left: Mobile Menu Toggle + Page Title -->
      <div class="header-leading flex min-w-0 shrink-0 items-center gap-2 sm:gap-3">
        <button
          @click="toggleMobileSidebar"
          class="btn-ghost btn-icon lg:hidden"
          :aria-label="t('common.toggleMenu')"
        >
          <Icon name="menu" size="md" />
        </button>

        <div class="hidden min-w-0 max-w-[30vw] lg:block">
          <h1 class="truncate text-sm font-semibold tracking-tight text-gray-900 dark:text-white">
            {{ pageTitle }}
          </h1>
          <p v-if="pageDescription" class="truncate text-xs text-gray-500 dark:text-dark-400">
            {{ pageDescription }}
          </p>
        </div>
      </div>

      <nav
        v-if="user"
        class="quick-menu-slot"
        :aria-label="t('topQuickMenu.label')"
        data-testid="top-quick-menu"
      >
        <div ref="quickMenuPill" class="quick-menu-pill inline-flex min-w-0 max-w-full items-center rounded-full border p-0.5" style="background: var(--surface-inset); border-color: var(--surface-border);">
          <button
            v-if="quickMenuOverflows"
            type="button"
            class="quick-menu-arrow"
            :aria-label="t('topQuickMenu.scrollLeft')"
            :disabled="menuEdges.left"
            @click="scrollQuickMenu(-1)"
          >
            <Icon name="chevronLeft" size="sm" />
          </button>
          <div
            ref="quickMenuScroll"
            class="quick-menu-scroll scrollbar-hide relative min-w-0 overflow-x-auto overscroll-x-contain motion-safe:scroll-smooth"
          >
            <div ref="quickMenuItems" class="flex w-max items-center whitespace-nowrap">
              <router-link
                :to="dashboardPath"
                class="quick-menu-link"
                :class="isQuickMenuPathActive(dashboardPath) ? 'quick-menu-link-active' : 'quick-menu-link-idle'"
                :aria-current="isQuickMenuPathActive(dashboardPath) ? 'page' : undefined"
                :title="t('topQuickMenu.dashboard')"
                data-testid="top-quick-menu-dashboard"
              >
                <Icon name="home" size="sm" />
                <span>{{ t('topQuickMenu.dashboard') }}</span>
              </router-link>
              <router-link
                v-for="item in visibleTopQuickMenuItems"
                :key="item.id"
                :to="quickMenuTarget(item)"
                class="quick-menu-link"
                :class="isQuickMenuItemActive(item) ? 'quick-menu-link-active' : 'quick-menu-link-idle'"
                :aria-current="isQuickMenuItemActive(item) ? 'page' : undefined"
                :data-testid="`top-quick-menu-${item.id}`"
              >
                <Icon :name="item.icon" size="sm" />
                <span>{{ t(item.labelKey) }}</span>
                <span
                  v-if="item.id === 'support_tickets' && supportTicketUnreadCount > 0"
                  class="min-w-4 rounded-full bg-red-500 px-1 text-center text-[10px] font-semibold leading-4 text-white"
                >
                  {{ supportTicketUnreadCount > 99 ? '99+' : supportTicketUnreadCount }}
                </span>
              </router-link>
            </div>
          </div>
          <button
            v-if="quickMenuOverflows"
            type="button"
            class="quick-menu-arrow"
            :aria-label="t('topQuickMenu.scrollRight')"
            :disabled="menuEdges.right"
            @click="scrollQuickMenu(1)"
          >
            <Icon name="chevronRight" size="sm" />
          </button>
        </div>
      </nav>

      <!-- Right: Docs + Language + Subscriptions + Announcements + Theme + Leaderboard + Balance -->
      <div class="header-actions ml-auto flex min-w-0 items-center gap-1 sm:gap-3">
        <!-- Docs Link -->
        <a
          v-if="docUrl"
          :href="docUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="header-docs hidden items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-sm font-medium text-gray-600 transition-colors hover:bg-gray-100 hover:text-gray-900 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white sm:flex"
        >
          <Icon name="book" size="sm" />
          <span class="hidden sm:inline">{{ t('nav.docs') }}</span>
        </a>

        <router-link v-if="user && tutorialEnabled" to="/tutorial" :title="t('tutorial.title')" :aria-label="t('tutorial.title')" data-testid="header-tutorial" class="flex shrink-0 items-center gap-1.5 rounded-lg px-2 py-1.5 text-sm text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-800">
          <Icon name="book" size="sm" /><span class="hidden xl:inline">{{ t('tutorial.title') }}</span>
        </router-link>

        <!-- Model Plaza Entry (icon only below sm) -->
        <router-link
          v-if="user && modelPlazaEnabled && !modelPlazaInQuickMenu"
          :to="{ path: '/model-plaza', query: { embedded: '1' } }"
          data-testid="model-plaza-legacy-entry"
          :title="t('nav.modelPlaza')"
          :aria-label="t('nav.modelPlaza')"
          class="header-model-plaza flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-sm font-medium text-gray-600 transition-colors hover:bg-gray-100 hover:text-gray-900 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
        >
          <Icon name="grid" size="sm" />
          <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
        </router-link>

        <SharedCreditMini v-if="user" :key="user.id" :user-id="user.id" class="header-shared-credit shrink-0" />

        <div class="header-utilities flex min-w-0 items-center gap-0.5 rounded-xl border p-0.5 sm:gap-1" style="background: var(--surface-inset); border-color: var(--surface-border);">
          <!-- Language Switcher -->
          <LocaleSwitcher class="header-locale" />

          <!-- Subscription Progress (for users with active subscriptions) -->
          <SubscriptionProgressMini v-if="user && subscriptionFeatureEnabled && !isEnterprise" class="header-subscription" />

          <!-- Announcement Bell -->
          <AnnouncementBell v-if="user" data-testid="header-announcement" />

          <!-- Holiday Effects Toggle (only shown when a holiday theme is active) -->
          <HolidayEffectsToggle v-if="user" variant="header" />

          <!-- Theme Toggle -->
          <button
            v-if="user"
            type="button"
            class="btn-ghost btn-icon shrink-0"
            :title="themeToggleLabel"
            :aria-label="themeToggleLabel"
            data-testid="header-theme-toggle"
            @click="toggleTheme"
          >
            <Icon :name="isDark ? 'sun' : 'moon'" size="md" :class="isDark ? 'text-primary-400' : 'text-gray-600'" />
          </button>

          <VotingPopover v-if="user && votingEnabled" :key="user.id" />
          <ActivityLeaderboard v-if="user && !isEnterprise" :key="user.id" />

          <!-- Balance Display -->
          <div
            v-if="user"
            class="header-balance group relative min-w-0 shrink-0"
          >
            <button
              type="button"
              class="flex min-w-0 items-center gap-1.5 rounded-xl px-2 py-1.5 text-gray-700 transition-colors dark:text-dark-300 sm:px-3"
              :class="paymentEnabled
                ? 'hover:bg-gray-100 hover:text-primary-600 dark:hover:bg-dark-800 dark:hover:text-primary-400'
                : 'cursor-default'"
              :aria-disabled="!paymentEnabled"
              :aria-label="balanceAriaLabel"
              :title="balanceLoading ? undefined : balanceDisplay"
              data-testid="header-balance"
              @click="openPurchase"
            >
              <Icon name="dollar" size="sm" class="header-balance-icon shrink-0" />
              <span
                v-if="balanceLoading"
                class="h-4 w-14 animate-pulse rounded bg-gray-200 dark:bg-dark-700"
                aria-hidden="true"
              ></span>
              <span v-else class="header-balance-value max-w-28 truncate text-sm font-semibold tabular-nums">
                {{ balanceDisplay }}
              </span>
            </button>
            <div
              v-if="!balanceLoading"
              class="pointer-events-none absolute right-0 top-full z-50 mt-2 hidden w-56 rounded-lg border border-gray-200 bg-white p-3 text-xs text-gray-700 shadow-lg dark:border-dark-700 dark:bg-dark-800 dark:text-dark-300 lg:group-hover:block lg:group-focus-within:block"
              data-testid="header-balance-details"
            >
              <div class="flex items-center justify-between">
                <span class="text-gray-500 dark:text-dark-400">{{ balanceAvailableText }}</span>
                <span class="font-medium tabular-nums text-gray-900 dark:text-white">{{ balanceDisplay }}</span>
              </div>
              <div class="mt-2 flex items-center justify-between">
                <span class="text-gray-500 dark:text-dark-400">{{ balanceFrozenText }}</span>
                <span class="font-medium tabular-nums text-amber-700 dark:text-amber-200">{{ frozenBalanceDisplay }}</span>
              </div>
              <div class="mt-2 border-t border-gray-100 pt-2 dark:border-dark-700">
                <div class="flex items-center justify-between">
                  <span class="text-gray-500 dark:text-dark-400">{{ balanceTotalText }}</span>
                  <span class="font-semibold tabular-nums text-gray-900 dark:text-white">{{ totalBalanceDisplay }}</span>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </header>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useElementSize, useScroll } from '@vueuse/core'
import { useRouter, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore } from '@/stores'
import { useAdminSettingsStore } from '@/stores/adminSettings'
import { useSupportTicketStore } from '@/stores/supportTickets'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import SubscriptionProgressMini from '@/components/common/SubscriptionProgressMini.vue'
import SharedCreditMini from '@/components/common/SharedCreditMini.vue'
import AnnouncementBell from '@/components/common/AnnouncementBell.vue'
import HolidayHeaderAccent from '@/components/common/HolidayHeaderAccent.vue'
import HolidayEffectsToggle from '@/components/common/HolidayEffectsToggle.vue'
import ActivityLeaderboard from '@/components/common/ActivityLeaderboard.vue'
import VotingPopover from '@/components/voting/VotingPopover.vue'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { resolveRouteMetaKeys } from '@/router/title'
import { resolveSiteBillingMode } from '@/utils/siteBillingMode'
import { TOP_QUICK_MENU_OPTIONS, normalizeTopQuickMenuItems } from '@/utils/topQuickMenu'

const router = useRouter()
const route = useRoute()
const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const adminSettingsStore = useAdminSettingsStore()
const supportTicketStore = useSupportTicketStore()

const user = computed(() => authStore.user)
const isEnterprise = computed(() => user.value?.account_type === 'enterprise')
const isDark = ref(document.documentElement.classList.contains('dark'))
const docUrl = computed(() => sanitizeUrl(appStore.docUrl))
const imageGenerationEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.imageGeneration))
const tutorialEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.tutorial))
const votingEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.voting))
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))
const supportTicketsEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.supportTicket))
const paymentEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.payment))
const subscriptionFeatureEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.subscription))
const configuredTopQuickMenuItems = computed(() =>
  normalizeTopQuickMenuItems(appStore.cachedPublicSettings?.top_quick_menu_items),
)
const modelPlazaInQuickMenu = computed(() => configuredTopQuickMenuItems.value.includes('model_plaza'))
// Enterprise users land on /usage; /dashboard is not part of the enterprise workspace.
const dashboardPath = computed(() => {
  if (authStore.isAdmin) return '/admin/dashboard'
  return isEnterprise.value ? '/usage' : '/dashboard'
})
const visibleTopQuickMenuItems = computed(() =>
  configuredTopQuickMenuItems.value
    .map((id) => TOP_QUICK_MENU_OPTIONS.find((item) => item.id === id))
    .filter((item): item is (typeof TOP_QUICK_MENU_OPTIONS)[number] => {
      if (!item) return false
      // Image generation entries are not part of the enterprise workspace.
      if (isEnterprise.value && (item.id === 'image_generation' || item.id === 'batch_image')) return false
      if (item.id === 'image_generation') return imageGenerationEnabled.value
      if (item.id === 'model_plaza') return modelPlazaEnabled.value
      if (item.id === 'support_tickets') return supportTicketsEnabled.value
      return true
    }),
)
const supportTicketUnreadCount = computed(() =>
  authStore.isAdmin ? supportTicketStore.adminUnreadCount : supportTicketStore.userUnreadCount,
)

const quickMenuPill = ref<HTMLElement>()
const quickMenuScroll = ref<HTMLElement>()
const quickMenuItems = ref<HTMLElement>()
// Measure before subtracting the arrows, so they disappear as soon as all links fit.
const { width: pillWidth } = useElementSize(quickMenuPill)
const { width: itemsWidth } = useElementSize(quickMenuItems)
const quickMenuOverflows = computed(() => itemsWidth.value > pillWidth.value + 1)
const { arrivedState: menuEdges, measure: measureMenu } = useScroll(quickMenuScroll)

function scrollQuickMenu(direction: -1 | 1) {
  const menu = quickMenuScroll.value
  if (menu) menu.scrollBy({ left: direction * menu.clientWidth * 0.8 })
}

watch([pillWidth, itemsWidth, () => route.path], () => {
  const menu = quickMenuScroll.value
  if (!menu || !quickMenuOverflows.value) return
  const active = menu.querySelector<HTMLElement>('[aria-current="page"]')
  if (active) {
    const start = active.offsetLeft
    const end = start + active.offsetWidth
    if (start < menu.scrollLeft) menu.scrollLeft = start
    else if (end > menu.scrollLeft + menu.clientWidth) menu.scrollLeft = end - menu.clientWidth
  }
  measureMenu()
}, { flush: 'post' })

const availableBalance = computed(() => Number(user.value?.balance))
const frozenBalance = computed(() => Number(user.value?.frozen_balance ?? 0))
const totalBalance = computed(() => availableBalance.value + frozenBalance.value)
const balanceLoading = computed(() => authStore.userRefreshStatus === 'loading')
const balanceFailed = computed(() =>
  authStore.userRefreshStatus === 'error' || !Number.isFinite(availableBalance.value),
)
const balanceAvailableText = computed(() => t('common.availableBalance') === 'common.availableBalance' ? '可用余额' : t('common.availableBalance'))
const balanceFrozenText = computed(() => t('common.frozenBalance') === 'common.frozenBalance' ? '冻结金额' : t('common.frozenBalance'))
const balanceTotalText = computed(() => t('common.totalBalance') === 'common.totalBalance' ? '总余额' : t('common.totalBalance'))
const balanceDisplay = computed(() => balanceFailed.value ? '$--' : formatHeaderMoney(availableBalance.value))
const frozenBalanceDisplay = computed(() => balanceFailed.value ? '$--' : formatHeaderMoney(frozenBalance.value))
const totalBalanceDisplay = computed(() => balanceFailed.value ? '$--' : formatHeaderMoney(totalBalance.value))
const themeToggleLabel = computed(() => t(isDark.value ? 'nav.lightMode' : 'nav.darkMode'))
const balanceAriaLabel = computed(() => {
  const label = `${balanceAvailableText.value}: ${balanceLoading.value ? t('common.loading') : balanceDisplay.value}`
  return paymentEnabled.value ? `${label}. ${t(isEnterprise.value ? 'enterpriseNav.recharge' : 'nav.buySubscription')}` : label
})

const routeMetaKeys = computed(() => resolveRouteMetaKeys(route, {
  billingMode: isEnterprise.value ? 'recharge_only' : resolveSiteBillingMode(appStore.cachedPublicSettings),
}))

const pageTitle = computed(() => {
  // For custom pages, use the menu item's label instead of generic "自定义页面"
  if (route.name === 'CustomPage') {
    const id = route.params.id as string
    const publicItems = appStore.cachedPublicSettings?.custom_menu_items ?? []
    const menuItem = publicItems.find((item) => item.id === id)
      ?? (authStore.isAdmin ? adminSettingsStore.customMenuItems.find((item) => item.id === id) : undefined)
    if (menuItem?.label) return menuItem.label
  }
  const titleKey = routeMetaKeys.value.titleKey
  if (titleKey) {
    return t(titleKey)
  }
  return (route.meta.title as string) || ''
})

const pageDescription = computed(() => {
  const descKey = routeMetaKeys.value.descriptionKey
  if (descKey) {
    return t(descKey)
  }
  return (route.meta.description as string) || ''
})

function toggleMobileSidebar() {
  appStore.toggleMobileSidebar()
}

function quickMenuPath(item: (typeof TOP_QUICK_MENU_OPTIONS)[number]): string {
  return authStore.isAdmin && 'adminPath' in item ? item.adminPath : item.path
}

function quickMenuTarget(item: (typeof TOP_QUICK_MENU_OPTIONS)[number]) {
  const path = quickMenuPath(item)
  return item.id === 'model_plaza' ? { path, query: { embedded: '1' } } : path
}

function isQuickMenuPathActive(path: string): boolean {
  return route.path === path || route.path.startsWith(`${path}/`)
}

function isQuickMenuItemActive(item: (typeof TOP_QUICK_MENU_OPTIONS)[number]): boolean {
  return ('routeName' in item && route.name === item.routeName)
    || isQuickMenuPathActive(quickMenuPath(item))
}

function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

function formatHeaderMoney(value: number) {
  if (!Number.isFinite(value)) return '$0.00'
  return `$${value.toFixed(2)}`
}

function openPurchase() {
  if (paymentEnabled.value) void router.push('/purchase')
}
</script>

<style scoped>
.app-header {
  container: app-header / inline-size;
}

@container app-header (max-width: 56rem) {
  .header-actions { display: contents; }
  .header-utilities { margin-inline-start: auto; }
}

@container app-header (max-width: 66rem) {
  .header-inner:has(.header-shared-credit) .header-model-plaza span,
  .header-inner:has(.header-shared-credit) .header-locale :deep(button > span:nth-child(2)),
  .header-inner:has(.header-shared-credit) .header-locale :deep(button > svg),
  .header-shared-credit :deep([data-testid="shared-credit-trigger"] > svg) { display: none; }
  .header-shared-credit :deep([data-testid="shared-credit-trigger"]) { width: 94px; }
}

.header-docs,
.header-subscription {
  display: none;
}

@container app-header (min-width: 56rem) {
  .header-docs {
    display: flex;
  }
}

@container app-header (min-width: 62rem) {
  .header-subscription {
    display: block;
  }
}

.quick-menu-slot {
  display: flex;
  flex: 1 0 10rem;
  min-width: 0;
  justify-content: center;
}

.quick-menu-arrow {
  @apply flex h-7 w-6 shrink-0 items-center justify-center rounded-full text-gray-600 disabled:opacity-30 dark:text-dark-300;
  @apply enabled:hover:bg-black/5 dark:enabled:hover:bg-white/10;
}

.quick-menu-scroll {
  mask-image: linear-gradient(to right, transparent, black var(--fade-left, 0px), black calc(100% - var(--fade-right, 0px)), transparent);
}

.quick-menu-arrow:enabled + .quick-menu-scroll { --fade-left: 0.875rem; }
.quick-menu-scroll:has(+ .quick-menu-arrow:enabled) { --fade-right: 0.875rem; }

.quick-menu-link {
  display: flex;
  align-items: center;
  outline-offset: -2px;
  gap: 0.375rem;
  border-radius: 9999px;
  padding: 0.375rem 0.625rem;
  font-size: 0.75rem;
  font-weight: 500;
  line-height: 1rem;
  transition: color 150ms, background-color 150ms;
}

.quick-menu-link-active {
  background: var(--surface-card);
  @apply text-gray-900 dark:text-white;
  border: 1px solid var(--surface-border-strong);
  box-shadow: inset 0 1px 0 var(--surface-highlight), 0 1px 2px rgb(0 0 0 / 0.06);
}

.quick-menu-link-idle {
  @apply text-gray-600 dark:text-dark-400;
  border: 1px solid transparent;
}

.quick-menu-link-idle:hover {
  @apply bg-black/[0.035] text-gray-900 dark:bg-white/[0.05] dark:text-white;
}

@media (max-width: 639px) {
  /* Keep every action reachable, including at 320px with a long balance. */
  .header-inner { column-gap: 0.25rem; }
  .header-leading,
  .quick-menu-slot,
  .header-shared-credit { order: -1; }
  .app-header :deep(.btn-icon) { width: 2rem; }
  .header-locale :deep(button > svg) { display: none; }
  .header-balance-icon { display: none; }
  .header-balance-value { max-width: clamp(4rem, calc(100vw - 18rem), 7rem); }

  .header-utilities {
    flex: 1 0 auto;
    justify-content: space-between;
  }
}

</style>
