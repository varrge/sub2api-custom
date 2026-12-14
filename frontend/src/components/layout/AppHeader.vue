<template>
  <header class="app-header sticky top-0 z-30 border-b backdrop-blur-xl lg:top-2.5 lg:rounded-t-[17px]" style="background: var(--surface-header); border-color: var(--surface-border);">
    <div class="header-inner relative flex h-14 items-center justify-between gap-2 px-2 sm:px-4 md:px-6">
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
        <div class="quick-menu-pill inline-flex max-w-full items-center overflow-hidden rounded-full border p-0.5" style="background: var(--surface-inset); border-color: var(--surface-border);">
          <router-link
            :to="dashboardPath"
            class="quick-menu-link shrink-0"
            :class="isQuickMenuPathActive(dashboardPath) ? 'quick-menu-link-active' : 'quick-menu-link-idle'"
            :aria-current="isQuickMenuPathActive(dashboardPath) ? 'page' : undefined"
            :title="t('topQuickMenu.dashboard')"
            data-testid="top-quick-menu-dashboard"
          >
            <Icon name="home" size="sm" />
            <span class="quick-menu-dashboard-label">{{ t('topQuickMenu.dashboard') }}</span>
          </router-link>
          <router-link
            v-for="(item, index) in visibleTopQuickMenuItems"
            :key="item.id"
            :to="quickMenuTarget(item)"
            class="quick-menu-link quick-menu-optional shrink-0"
            :class="[
              `quick-menu-optional-${index + 1}`,
              isQuickMenuItemActive(item) ? 'quick-menu-link-active' : 'quick-menu-link-idle',
            ]"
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
      </nav>

      <!-- Right: Docs + Language + Subscriptions + Announcements + Theme + Leaderboard + Balance -->
      <div class="header-actions flex min-w-0 items-center gap-1 sm:gap-3">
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

        <!-- The configured quick menu is hidden on phones; retain its model entry. -->
        <router-link
          v-if="user && modelPlazaEnabled && modelPlazaInQuickMenu"
          :to="{ path: '/model-plaza', query: { embedded: '1' } }"
          :title="t('nav.modelPlaza')"
          :aria-label="t('nav.modelPlaza')"
          data-testid="model-plaza-mobile-entry"
          class="flex shrink-0 items-center rounded-lg px-2 py-1.5 text-gray-600 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800 sm:hidden"
        >
          <Icon name="grid" size="sm" />
        </router-link>

        <SharedCreditMini v-if="user" :key="user.id" :user-id="user.id" class="header-shared-credit shrink-0" />

        <div class="header-utilities flex min-w-0 items-center gap-0.5 rounded-xl border p-0.5 sm:gap-1" style="background: var(--surface-inset); border-color: var(--surface-border);">
          <!-- Language Switcher -->
          <LocaleSwitcher class="header-locale" />

          <!-- Subscription Progress (for users with active subscriptions) -->
          <SubscriptionProgressMini v-if="user && subscriptionFeatureEnabled && !isEnterprise" class="header-subscription" />

          <!-- Announcement Bell -->
          <AnnouncementBell v-if="user" data-testid="header-announcement" />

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
import { computed, ref } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore } from '@/stores'
import { useAdminSettingsStore } from '@/stores/adminSettings'
import { useSupportTicketStore } from '@/stores/supportTickets'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import SubscriptionProgressMini from '@/components/common/SubscriptionProgressMini.vue'
import SharedCreditMini from '@/components/common/SharedCreditMini.vue'
import AnnouncementBell from '@/components/common/AnnouncementBell.vue'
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

.app-header:has(.header-shared-credit, [data-testid="header-voting"]) .header-leading { flex-shrink: 1; }
.app-header:has(.header-shared-credit, [data-testid="header-voting"]) .header-actions { flex-shrink: 0; }

@container app-header (max-width: 56rem) {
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
  flex: 1 1 0;
  min-width: 0;
  justify-content: center;
  container-type: inline-size;
}

.quick-menu-link {
  display: flex;
  align-items: center;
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

.quick-menu-dashboard-label,
.quick-menu-optional {
  display: none;
}

@container (min-width: 8rem) {
  .quick-menu-dashboard-label {
    display: inline;
  }
}

@container (min-width: 15rem) {
  .quick-menu-optional-1 {
    display: flex;
  }
}

@container (min-width: 25rem) {
  .quick-menu-optional-2 {
    display: flex;
  }
}

@container (min-width: 35rem) {
  .quick-menu-optional-3 {
    display: flex;
  }
}

@media (max-width: 639px) {
  /* Keep every action reachable, including at 320px with a long balance. */
  .app-header :deep(.btn-icon) { width: 2rem; }
  .header-locale :deep(button > svg) { display: none; }
  .header-balance-icon { display: none; }
  .header-balance-value { max-width: clamp(2.5rem, calc(100vw - 18rem), 7rem); }

  .quick-menu-slot { display: none; }

  .quick-menu-dashboard-label,
  .quick-menu-optional { display: none; }

  /* Extra header entries share the existing two-row phone layout. */
  .app-header:has(.header-shared-credit, [data-testid="header-voting"]) .header-inner {
    height: auto;
    min-height: 4rem;
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    row-gap: 0.375rem;
    padding-top: 0.375rem;
    padding-bottom: 0.375rem;
  }

  .app-header:has(.header-shared-credit, [data-testid="header-voting"]) .header-actions {
    display: contents;
  }

  .app-header:has(.header-shared-credit, [data-testid="header-voting"]) .header-leading {
    grid-row: 1;
    grid-column: 1;
  }

  .app-header:has(.header-shared-credit, [data-testid="header-voting"]) .header-model-plaza,
  .app-header:has(.header-shared-credit, [data-testid="header-voting"]) [data-testid="model-plaza-mobile-entry"] {
    grid-row: 1;
    grid-column: 2;
    justify-self: start;
  }

  .app-header:has(.header-shared-credit, [data-testid="header-voting"]) .header-shared-credit {
    grid-row: 1;
    grid-column: 3;
    justify-self: end;
  }

  .app-header:has(.header-shared-credit, [data-testid="header-voting"]) .header-utilities {
    grid-row: 2;
    grid-column: 1 / -1;
    width: 100%;
    justify-content: space-between;
  }
}

</style>
