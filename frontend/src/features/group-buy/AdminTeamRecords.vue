<template>
  <div class="space-y-4">
    <div class="gb-panel flex flex-wrap items-center justify-between gap-3 p-3 sm:p-4">
      <div class="flex max-w-full flex-wrap gap-1" role="group" :aria-label="t('groupBuy.recruitmentStatus')">
        <button v-for="value in statuses" :key="value" type="button" class="gb-tab shrink-0 !px-2 !py-1.5 !text-xs sm:!px-3"
          :aria-pressed="status === value" :class="{ 'gb-tab-active': status === value }" @click="status = value">
          {{ t(value ? `groupBuy.${value}` : 'groupBuy.allStatuses') }}
        </button>
      </div>
      <label class="relative w-full sm:w-72">
        <Icon name="search" size="sm" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
        <input v-model="input" type="search" maxlength="200" class="input w-full !pl-9" :placeholder="t('groupBuy.filterTeamsPlaceholder')"
          :aria-label="t('groupBuy.filterTeamsPlaceholder')" />
      </label>
    </div>
    <div v-if="error" class="gb-notice gb-notice-error p-3" role="alert">
      {{ error }} <button class="underline" @click="load">{{ t('groupBuy.retry') }}</button>
    </div>
    <p v-if="detailError" role="alert" class="gb-notice gb-notice-error p-3">{{ detailError }}</p>
    <div v-if="!error" class="gb-panel overflow-hidden" :aria-busy="loading">
      <p v-if="!teams.length" class="p-8 text-center text-sm text-gray-500 dark:text-gray-400" role="status">
        {{ t(loading ? 'common.loading' : 'groupBuy.noMatchingTeams') }}
      </p>
      <div v-else class="overflow-x-auto" :inert="loading" :class="{ 'opacity-60': loading }">
        <table class="gb-table team-records w-full text-left text-sm text-gray-700 dark:text-gray-300">
          <thead class="max-md:sr-only"><tr>
            <th scope="col">{{ t('groupBuy.teamProduct') }}</th>
            <th scope="col">{{ t('groupBuy.recruitmentStatus') }}</th>
            <th scope="col">{{ t('groupBuy.membersProgress') }}</th>
            <th scope="col">{{ t('groupBuy.totalQuota') }}</th>
            <th scope="col">{{ t('groupBuy.closes') }}</th>
            <th scope="col">{{ t('common.actions') }}</th>
          </tr></thead>
          <tbody>
            <tr v-for="team in teams" :key="team.id" class="max-md:grid max-md:grid-cols-2 max-md:gap-3 max-md:border-b max-md:border-gray-200/60 max-md:p-4 dark:max-md:border-dark-600">
              <td class="min-w-0 [overflow-wrap:anywhere]">
                <p class="mb-1 font-medium text-gray-900 dark:text-white">{{ team.product.name }} · {{ team.product.group_name }}</p>
                <span class="gb-code">{{ team.code }}</span>
              </td>
              <td class="max-md:text-right"><span class="gb-pill" :class="team.status === 'recruiting' ? 'gb-pill-teal' : team.status === 'full' ? 'gb-pill-sky' : 'gb-pill-gray'">{{ t(`groupBuy.${team.status}`) }}</span></td>
              <td class="tabular-nums">
                <span class="gb-label mr-1 md:hidden">{{ t('groupBuy.membersProgress') }}</span>
                {{ team.member_count }} / {{ team.product.max_members }}
                <div class="gb-progress mt-1.5"><div class="gb-progress-fill" :style="{width: progress(team.member_count, team.product.max_members) + '%'}" /></div>
              </td>
              <td class="gb-accent font-semibold tabular-nums max-md:text-right">
                <span class="gb-label mr-1 md:hidden">{{ t('groupBuy.totalQuota') }}</span>
                {{ usd(team.current_quota_usd) }}
              </td>
              <td class="col-span-2 text-xs tabular-nums">
                <span class="gb-label mr-1 md:hidden">{{ t('groupBuy.closes') }}</span>
                {{ exactDate(team.closes_at) }}
              </td>
              <td class="col-span-2"><div class="flex flex-wrap gap-2 whitespace-nowrap max-md:gap-x-5 max-md:leading-8">
                <button type="button" class="gb-accent font-medium hover:underline" @click="openMembers(team)">{{ t('groupBuy.memberEntitlements') }}</button>
                <button type="button" class="hover:underline" :disabled="inspection?.code === team.code" @click="inspectTeam(team.code)">
                  {{ t(inspection?.code === team.code ? 'common.loading' : 'groupBuy.inspect') }}
                </button>
                <button v-if="team.status === 'recruiting'" type="button" class="text-red-600 hover:underline dark:text-red-400" :disabled="cancelling" @click="openCancellation(team)">{{ t('groupBuy.cancelRecruitment') }}</button>
              </div></td>
            </tr>
          </tbody>
        </table>
      </div>
      <Pagination v-if="total > 0" v-model:page="page" :total="total" :page-size="pageSize" :show-page-size-selector="false" />
    </div>
  </div>
  <BaseDialog
    :show="!!teamDetail" :close-on-escape="!cancelTarget"
    :title="`${t('groupBuy.teamCode')} ${teamDetail?.code || ''}`"
    @close="teamDetail = null"
  >
    <div v-if="teamDetail" class="space-y-4 text-sm text-gray-700 [overflow-wrap:anywhere] dark:text-gray-300">
      <h3 class="font-semibold text-gray-900 dark:text-white">
        {{ t('groupBuy.frozenRules') }} · {{ teamDetail.product.name }}
      </h3>
      <p>
        {{ teamDetail.product.group_name }} ·
        {{ cny(teamDetail.product.price_cny) }} ·
        {{ t('groupBuy.baseQuota') }}
        {{ usd(teamDetail.product.base_quota_usd) }}
      </p>
      <QuotaLadder :product="teamDetail.product" />
      <p>
        {{ t('groupBuy.members') }} {{ teamDetail.member_count }} /
        {{ teamDetail.product.max_members }}
      </p>
      <p>
        {{ t('groupBuy.closes') }} {{ exactDate(teamDetail.closes_at) }}
      </p>
      <p>
        {{ t('groupBuy.endedReason') }}:
        {{ t(`groupBuy.${teamDetail.status}`) }}
      </p>
      <button type="button" class="btn btn-secondary mr-2" @click="openMembers(teamDetail)">{{ t('groupBuy.memberEntitlements') }}</button>
      <button v-if="teamDetail.status === 'recruiting'" class="btn btn-secondary" :disabled="cancelling" @click="openCancellation(teamDetail)">
        {{ t('groupBuy.cancelRecruitment') }}
      </button>
      <div
        v-for="card in teamDetail.cards || []"
        :key="card.id"
        class="gb-strip p-3"
      >
        <p>
          {{ t('groupBuy.userId') }} {{ card.user_id }} · {{ card.code }} ·
          {{ t(`groupBuy.${card.status}`) }}
        </p>
        <RouterLink
          :to="{
            path: '/admin/orders',
            query: { order_id: card.order_id, order_type: 'month_card' }
          }"
          class="gb-accent font-medium hover:underline"
        >
          {{ t('groupBuy.order') }} #{{ card.order_id }}
        </RouterLink>
      </div>
    </div>
  </BaseDialog>
  <BaseDialog :show="!!cancelTarget" :title="t('groupBuy.cancelRecruitment')" @close="!cancelling && (cancelTarget = null)">
    <p class="text-sm leading-6">{{ t('groupBuy.cancelRecruitmentHint', { code: cancelTarget?.code || '' }) }}</p>
    <p v-if="cancelError" role="alert" class="mt-3 text-sm text-red-600">{{ cancelError }}</p>
    <template #footer>
      <button class="btn btn-secondary" :disabled="cancelling" @click="cancelTarget = null">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" :disabled="cancelling" @click="cancelTeam">{{ t('groupBuy.cancelRecruitment') }}</button>
    </template>
  </BaseDialog>
  <AdminEntitlementsPanel v-if="memberTeam" :initial-team="memberTeam" @close="memberTeam = null" @changed="load" />
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { refDebounced } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import { adminGroupBuyAPI } from '@/api/groupBuy'
import { useAppStore } from '@/stores/app'
import type { GroupBuyTeam } from '@/types/groupBuy'
import { extractApiErrorMessage } from '@/utils/apiError'
import AdminEntitlementsPanel from './AdminEntitlementsPanel.vue'
import QuotaLadder from './QuotaLadder.vue'
import { cny, exactDate, progress, usd } from './model'

const { t } = useI18n()
const app = useAppStore()
const statuses = ['', 'recruiting', 'full', 'closed', 'cancelled'] as const
const status = ref<typeof statuses[number]>('')
const input = ref('')
const search = refDebounced(input, 250)
const page = ref(1)
const pageSize = 20
const total = ref(0)
const teams = ref<GroupBuyTeam[]>([])
const loading = ref(false)
const error = ref('')
const detailError = ref('')
const inspection = shallowRef<{ code: string; controller: AbortController } | null>(null)
const teamDetail = ref<GroupBuyTeam | null>(null)
const memberTeam = ref<GroupBuyTeam | null>(null)
const cancelTarget = ref<GroupBuyTeam | null>(null)
const cancelling = ref(false)
const cancelError = ref('')
let controller: AbortController | undefined

async function load() {
  cancelInspection()
  controller?.abort()
  controller = new AbortController()
  const { signal } = controller
  loading.value = true
  error.value = ''
  try {
    const result = await adminGroupBuyAPI.entitlementTeams({
      page: page.value, page_size: pageSize, validity: 'all', search: search.value.trim() || undefined,
      team_status: status.value || undefined
    }, signal)
    if (signal.aborted) return
    teams.value = result.items
    total.value = result.total
    if (page.value > 1 && !result.items.length) page.value = Math.max(1, Math.ceil(result.total / pageSize))
  } catch (err) {
    if (!signal.aborted) error.value = extractApiErrorMessage(err, t('groupBuy.loadFailed'))
  } finally {
    if (!signal.aborted) loading.value = false
  }
}
watch([search, status], () => { page.value = 1 }, { flush: 'sync' })
watch([search, status, page], load, { immediate: true })
onBeforeUnmount(() => { controller?.abort(); cancelInspection() })
defineExpose({ refresh: load })

function cancelInspection() {
  inspection.value?.controller.abort()
  inspection.value = null
  detailError.value = ''
}

function openMembers(team: GroupBuyTeam) {
  cancelInspection()
  teamDetail.value = null
  memberTeam.value = team
}

async function inspectTeam(code: string) {
  cancelInspection()
  const controller = new AbortController()
  inspection.value = { code, controller }
  const { signal } = controller
  try {
    const detail = await adminGroupBuyAPI.team(code.trim(), signal)
    if (!signal.aborted) teamDetail.value = detail
  } catch (err) {
    if (!signal.aborted) detailError.value = extractApiErrorMessage(err, t('groupBuy.loadFailed'))
  } finally {
    if (!signal.aborted) inspection.value = null
  }
}
function openCancellation(team: GroupBuyTeam) {
  cancelInspection()
  cancelError.value = ''
  cancelTarget.value = team
}
async function cancelTeam() {
  if (!cancelTarget.value || cancelling.value) return
  const code = cancelTarget.value.code
  cancelling.value = true
  cancelError.value = ''
  try {
    const team = await adminGroupBuyAPI.cancelTeam(code)
    void load()
    if (teamDetail.value?.code === code) teamDetail.value = { ...teamDetail.value, ...team }
    cancelTarget.value = null
    app.showSuccess(t('groupBuy.cancelled'))
  } catch (err) {
    cancelError.value = extractApiErrorMessage(err, t('groupBuy.cancelRecruitmentFailed'))
  } finally { cancelling.value = false }
}
</script>

<style scoped>
@media (max-width: 767px) {
  .team-records, .team-records tbody { display: block; min-width: 0; }
  .team-records td { padding: 0; border: 0; }
}
</style>
