<template>
  <AppLayout>
    <div class="mx-auto max-w-6xl space-y-5 2xl:max-w-[104rem]">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 class="text-2xl font-bold text-gray-900 dark:text-white">
            {{ t('groupBuy.hall') }}
          </h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
            {{ t('groupBuy.activeTeams', { count: activeTeams.length }) }}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <RouterLink :to="purchaseHref" class="btn btn-primary" data-testid="hall-purchase-cta">
            {{ t('groupBuy.purchaseOrCreate') }}
          </RouterLink>
          <RouterLink to="/my-group-buy" class="btn btn-secondary">
            {{ t('groupBuy.myGroupBuy') }}
          </RouterLink>
          <button type="button" class="btn btn-secondary" :disabled="loading" @click="load">
            {{ t('common.refresh') }}
          </button>
        </div>
      </div>

      <div class="gb-notice gb-notice-info p-4">
        <p v-if="announcement.trim()" class="whitespace-pre-wrap break-words">{{ announcement }}</p>
        <template v-else>
          <p>{{ t('groupBuy.subtitle') }}</p>
          <p>{{ t('groupBuy.rules') }}</p>
        </template>
      </div>

      <!-- Decoupled Group Filter Pills & Exact Team Code Lookup -->
      <div class="gb-panel flex flex-col justify-between gap-3 p-3 sm:flex-row sm:items-center sm:p-4">
        <div class="flex min-w-0 items-center gap-1.5 overflow-x-auto pb-0.5 sm:pb-0" role="group" :aria-label="t('groupBuy.group')">
          <button
            type="button"
            :aria-pressed="groupId === 0 && !detail"
            class="gb-tab shrink-0 whitespace-nowrap !px-3 !py-1.5 !text-xs"
            :class="{ 'gb-tab-active': groupId === 0 && !detail }"
            @click="selectGroup(0)"
          >
            {{ t('groupBuy.allGroups') }} ({{ activeTeams.length }})
          </button>
          <button
            v-for="group in groups"
            :key="group.id"
            type="button"
            :aria-pressed="groupId === group.id && !detail"
            class="gb-tab shrink-0 whitespace-nowrap !px-3 !py-1.5 !text-xs"
            :class="{ 'gb-tab-active': groupId === group.id && !detail }"
            @click="selectGroup(group.id)"
          >
            {{ group.name }} ({{ group.count }})
          </button>
        </div>

        <form class="flex shrink-0 items-center gap-2" @submit.prevent="lookup()">
          <input
            v-model="code"
            class="input min-w-0 flex-1 sm:w-52"
            :placeholder="t('groupBuy.teamCode')"
            :aria-label="t('groupBuy.teamCode')"
          />
          <button type="submit" class="btn btn-secondary shrink-0" :disabled="!code.trim() || searching">
            {{ t('groupBuy.lookup') }}
          </button>
        </form>
      </div>

      <p v-if="error" class="gb-notice gb-notice-error p-4" role="alert">
        {{ error }}
      </p>
      <div v-if="loading" class="py-12 text-center" role="status">
        {{ t('common.loading') }}
      </div>
      <template v-else>
        <div v-if="detail" class="space-y-3">
          <button
            type="button"
            class="gb-accent inline-flex items-center gap-1 text-sm font-medium hover:underline"
            @click="clearDetail"
          >
            <span aria-hidden="true">←</span>
            <span>{{ t('groupBuy.browse') }}</span>
          </button>
          <div class="grid items-start gap-5 md:grid-cols-2">
            <TeamCard :team="detail" :now="now" @join="join" />
          </div>
        </div>
        <div v-else-if="filteredTeams.length" class="grid items-start gap-5 md:grid-cols-2 2xl:grid-cols-3">
          <TeamCard
            v-for="team in filteredTeams"
            :key="team.id"
            :team="team"
            :now="now"
            @join="join"
          />
        </div>
        <div v-else-if="!error" class="gb-panel p-12 text-center">
          <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
            {{ t('groupBuy.noTeams') }}
          </h2>
          <p class="my-3 text-sm text-gray-500 dark:text-gray-400">
            {{ t('groupBuy.noTeamsHint') }}
          </p>
          <RouterLink :to="purchaseHref" class="btn btn-primary">
            {{ t('groupBuy.purchase') }}
          </RouterLink>
        </div>
      </template>
    </div>
  </AppLayout>
</template>
<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import { groupBuyAPI } from '@/api/groupBuy'
import type { GroupBuyProduct, GroupBuyTeam } from '@/types/groupBuy'
import TeamCard from './TeamCard.vue'
import './glass.css'
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const teams = ref<GroupBuyTeam[]>([])
const catalogProducts = ref<GroupBuyProduct[]>([])
const announcement = ref('')
const detail = ref<GroupBuyTeam | null>(null)
const groupId = ref(0)
const code = ref('')
const loading = ref(true)
const searching = ref(false)
const error = ref('')
const now = ref(Date.now())

const purchaseHref = computed(() =>
  groupId.value
    ? { path: '/purchase', query: { tab: 'group-buy', group: String(groupId.value) } }
    : '/purchase?tab=group-buy'
)

const activeTeams = computed(() =>
  teams.value.filter(
    (team) =>
      team.status === 'recruiting' &&
      Date.parse(team.closes_at) > now.value &&
      team.member_count < team.product.max_members
  )
)

const groups = computed(() => {
  const map = new Map<number, { id: number; name: string; count: number }>()
  for (const product of catalogProducts.value) {
    if (product.for_sale && !map.has(product.group_id)) {
      map.set(product.group_id, { id: product.group_id, name: product.group_name, count: 0 })
    }
  }
  for (const team of teams.value) {
    if (!map.has(team.product.group_id)) {
      map.set(team.product.group_id, { id: team.product.group_id, name: team.product.group_name, count: 0 })
    }
  }
  for (const team of activeTeams.value) {
    const entry = map.get(team.product.group_id)
    if (entry) entry.count += 1
  }
  return Array.from(map.values())
})

const filteredTeams = computed(() =>
  activeTeams.value.filter(
    (team) => !groupId.value || team.product.group_id === groupId.value
  )
)

function selectGroup(id: number) {
  groupId.value = id
  if (detail.value || code.value || searching.value || route.query.team_code) {
    clearDetail()
  }
}

let announcementRequest = 0
async function loadAnnouncement() {
  const request = ++announcementRequest
  try {
    const value = await groupBuyAPI.announcement()
    if (request === announcementRequest) announcement.value = value.content
  } catch {
    // A notice outage must not block team browsing; keep the last known notice.
  }
}

let productRequest = 0
async function loadProductsForGroups() {
  const request = ++productRequest
  try {
    const products = await groupBuyAPI.products()
    if (request === productRequest) catalogProducts.value = products
  } catch {
    // Optional enrichment for group filter tabs.
  }
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    void loadAnnouncement()
    void loadProductsForGroups()
    teams.value = await groupBuyAPI.teams()
    if (typeof route.query.team_code === 'string') {
      code.value = route.query.team_code
      await lookup(false)
    }
  } catch {
    error.value = t('groupBuy.loadFailed')
  } finally {
    loading.value = false
  }
}
let lookupRequest = 0
async function lookup(updateRoute = true) {
  if (!code.value.trim()) return
  const request = ++lookupRequest
  searching.value = true
  error.value = ''
  detail.value = null
  try {
    const team = await groupBuyAPI.team(code.value.trim())
    if (request !== lookupRequest) return
    detail.value = team
    if (updateRoute)
      await router.replace({ query: { team_code: detail.value.code } })
  } catch (err: unknown) {
    if (request !== lookupRequest) return
    error.value =
      ((err as { status?: number }).status ?? (err as { response?: { status?: number } }).response?.status) === 404
        ? t('groupBuy.noResults')
        : t('groupBuy.loadFailed')
  } finally {
    if (request === lookupRequest) searching.value = false
  }
}
function join(team: GroupBuyTeam) {
  router.push({
    path: '/purchase',
    query: { tab: 'group-buy', mode: 'join', team_code: team.code }
  })
}
function clearDetail() {
  ++lookupRequest
  searching.value = false
  detail.value = null
  code.value = ''
  error.value = ''
  router.replace({ query: {} })
}
watch(
  () => route.query.team_code,
  (value) => {
    if (typeof value === 'string' && value !== detail.value?.code) {
      code.value = value
      lookup(false)
    }
  }
)
let tick: ReturnType<typeof setInterval>
let poll: ReturnType<typeof setInterval>
onMounted(() => {
  load()
  tick = setInterval(() => {
    now.value = Date.now()
  }, 1000)
  poll = setInterval(() => {
    if (!loading.value && !searching.value) load()
  }, 30000)
})
onUnmounted(() => {
  clearInterval(tick)
  clearInterval(poll)
})
</script>
