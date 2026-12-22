<template>
  <AppLayout>
    <div class="space-y-5">
      <div class="flex flex-wrap justify-between gap-3">
        <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{{ t('groupBuy.admin') }}</h1>
        <div class="flex flex-wrap items-center gap-2">
          <button type="button" class="btn btn-secondary gap-2" data-testid="freeze-policy-toggle"
            :disabled="policyLoading || !policy" aria-haspopup="dialog" @click="openFreezePolicy">
            {{ t('groupBuy.freezePolicy') }}
            <span v-if="policy" class="gb-pill" :class="policyStatus === 'freezePolicyActive' ? 'gb-pill-teal' : 'gb-pill-gray'">
              {{ t(`groupBuy.${policyStatus}`) }}
            </span>
            <Icon name="chevronRight" size="sm" />
          </button>
          <RouterLink
            to="/admin/orders?order_type=month_card"
            class="btn btn-secondary"
          >
            {{ t('groupBuy.ordersLink') }}
          </RouterLink>
          <button class="btn btn-secondary" :disabled="loading" @click="refresh">
            {{ t('common.refresh') }}
          </button>
        </div>
      </div>
      <div class="gb-tabs" role="tablist">
        <button
          v-for="key in ['products', 'teams', 'cards', 'giftCards', 'coupons', 'ruleManagement', 'announcement'] as const"
          :key="key"
          class="gb-tab"
          :class="{ 'gb-tab-active': tab === key }"
          role="tab"
          :aria-selected="tab === key"
          @click="tab = key"
        >
          {{ t(`groupBuy.${key}`) }}
        </button>
      </div>
      <p v-if="error" class="gb-notice gb-notice-error p-3" role="alert">
        {{ error }}
      </p>
      <p v-if="policyLoadError" class="gb-notice gb-notice-error p-3" role="alert">
        {{ t('groupBuy.freezePolicy') }} · {{ policyLoadError }}
        <button type="button" class="underline" @click="loadPolicy">{{ t('groupBuy.retry') }}</button>
      </p>
      <BaseDialog :show="policyOpen" :title="t('groupBuy.freezePolicy')" :show-close-button="!freezePolicySaving"
        @close="!freezePolicySaving && (policyOpen = false)">
        <div class="space-y-4">
          <label class="flex items-center gap-2 text-sm font-medium">
            <input v-model="freezePolicyEnabled" type="checkbox" :disabled="freezePolicySaving" />
            {{ t('groupBuy.freezePolicyEnabled') }}
          </label>
          <p class="gb-strip p-3 text-sm leading-6">{{ t('groupBuy.freezePolicyHint') }}</p>
          <div class="grid gap-3 sm:grid-cols-2">
            <label class="min-w-0 text-sm">{{ t('groupBuy.freezePolicyStarts') }}
              <input v-model="freezePolicyStarts" type="datetime-local" step="1" class="input mt-1 w-full" :disabled="freezePolicySaving" />
            </label>
            <label class="min-w-0 text-sm">{{ t('groupBuy.freezePolicyEnds') }}
              <input v-model="freezePolicyEnds" type="datetime-local" step="1" class="input mt-1 w-full" :disabled="freezePolicySaving" />
            </label>
          </div>
          <p v-if="policyError" class="gb-notice gb-notice-error p-3" role="alert">{{ policyError }}</p>
        </div>
        <template #footer>
          <button type="button" class="btn btn-secondary" :disabled="freezePolicySaving" @click="policyOpen = false">{{ t('common.cancel') }}</button>
          <button type="button" class="btn btn-primary" :disabled="freezePolicySaving" @click="saveFreezePolicy">
            {{ freezePolicySaving ? t('common.processing') : t('groupBuy.saveFreezePolicy') }}
          </button>
        </template>
      </BaseDialog>
      <AdminAnnouncementPanel v-if="tab === 'announcement'" ref="announcementPanel" />
      <div v-else-if="loading" class="py-10 text-center">
        {{ t('common.loading') }}
      </div>
      <template v-else-if="tab === 'products'">
        <div class="flex justify-end">
          <button class="btn btn-primary" @click="editProduct()">
            {{ t('groupBuy.newProduct') }}
          </button>
        </div>
        <p class="gb-notice gb-notice-info p-4">
          {{ t('groupBuy.productHint') }}
        </p>
        <div class="gb-panel overflow-x-auto">
          <table class="gb-table w-full text-left text-sm text-gray-700 dark:text-gray-300">
            <thead>
              <tr>
                <th>{{ t('groupBuy.name') }}</th>
                <th>{{ t('groupBuy.group') }}</th>
                <th>{{ t('groupBuy.price') }}</th>
                <th>{{ t('groupBuy.baseQuota') }}</th>
                <th>{{ t('groupBuy.forSale') }}</th>
                <th>{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="product in products" :key="product.id">
                <td class="font-medium text-gray-900 dark:text-white">{{ product.name }}</td>
                <td>{{ product.group_name }}</td>
                <td>{{ cny(product.price_cny) }}</td>
                <td>{{ usd(product.base_quota_usd) }}</td>
                <td>
                  <span class="gb-pill" :class="productSaleState(product, now) === 'saleOpen' ? 'gb-pill-teal' : 'gb-pill-gray'">
                    {{ t(`groupBuy.${productSaleState(product, now)}`) }}
                  </span>
                  <p v-if="product.sale_starts_at" class="mt-1 text-xs">{{ t('groupBuy.saleFrom') }} {{ formatBeijingDateTimeToMinute(product.sale_starts_at) }}</p>
                  <p v-if="product.sale_ends_at" class="text-xs">{{ t('groupBuy.saleUntil') }} {{ formatBeijingDateTimeToMinute(product.sale_ends_at) }}</p>
                </td>
                <td>
                  <button
                    class="btn btn-secondary btn-sm"
                    @click="editProduct(product)"
                  >
                    {{ t('common.edit') }}
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
          <p v-if="!products.length" class="p-8 text-center text-gray-500 dark:text-gray-400">
            {{ t('groupBuy.noProducts') }}
          </p>
        </div>
      </template>
      <AdminCoupons v-else-if="tab === 'coupons'" :products="products" />
      <AdminGiftCards v-else-if="tab === 'giftCards'" ref="giftCardsPanel" :groups="groups" />
      <AdminRulesManager v-else-if="tab === 'ruleManagement'" />
      <AdminTeamRecords v-else-if="tab === 'teams'" ref="recordsPanel" />
      <AdminEntitlementsPanel v-else-if="tab === 'cards'" ref="entitlementsPanel" :groups="groups" />
      <BaseDialog
        :show="!!draft"
        :title="t(draft?.id ? 'groupBuy.editProduct' : 'groupBuy.newProduct')"
        @close="draft = null"
      >
        <form
          v-if="draft"
          id="group-buy-product-form"
          class="space-y-4"
          @submit.prevent="saveProduct"
        >
          <label class="block text-sm">
            {{ t('groupBuy.name') }}
            <input
              v-model="draft.name"
              class="input mt-1 w-full"
              required
              maxlength="100"
            />
          </label>
          <label class="block text-sm">
            {{ t('groupBuy.group') }}
            <select
              v-model.number="draft.group_id"
              class="input mt-1 w-full"
              required
            >
              <option :value="0" disabled>{{ t('groupBuy.group') }}</option>
              <option
                v-for="group in groups.filter(
                  (group) => group.subscription_type === 'subscription'
                )"
                :key="group.id"
                :value="group.id"
              >
                {{ group.name }} · {{ group.platform }}
              </option>
            </select>
          </label>
          <label class="block text-sm">
            {{ t('groupBuy.description') }}
            <textarea
              v-model="draft.description"
              class="input mt-1 w-full"
              rows="2"
            />
          </label>
          <div class="grid grid-cols-2 gap-3">
            <label
              v-for="field in productFields"
              :key="field.key"
              class="block text-sm"
            >
              {{ t(`groupBuy.${field.label}`) }}
              <input
                v-model.number="draft[field.key]"
                type="number"
                :min="field.min"
                :step="field.step"
                class="input mt-1 w-full"
                required
              />
            </label>
          </div>
          <div class="gb-strip space-y-2 p-3">
            <label class="block text-sm font-medium">
              {{ t('groupBuy.base') }}
              <input
                v-model.number="draft.base_quota_usd"
                type="number"
                min="0"
                :step="Number.isInteger(draft.base_quota_usd) ? 1 : 'any'"
                class="input mt-1 w-full"
                required
              />
            </label>
            <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('groupBuy.initialQuotaHint') }}</p>
          </div>
          <div class="space-y-2">
            <p class="text-sm font-medium">{{ t('groupBuy.tiers') }}</p>
            <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('groupBuy.tierConfigHint') }}</p>
            <div
              v-for="(tier, index) in draft.tiers"
              :key="index"
              class="flex items-center gap-2"
            >
              <label class="min-w-0 flex-1 text-xs">
                {{ t('groupBuy.tierMembers') }}
                <input
                  v-model.number="tier.members"
                  type="number"
                  min="2"
                  step="1"
                  required
                  class="input mt-1 w-full"
                />
              </label>
              <label class="min-w-0 flex-1 text-xs">
                {{ t('groupBuy.tierQuota') }}
                <input
                  v-model.number="tier.quota_usd"
                  type="number"
                  min="0"
                  :step="Number.isInteger(tier.quota_usd) ? 1 : 'any'"
                  required
                  class="input mt-1 w-full"
                />
              </label>
              <button
                type="button"
                class="btn btn-secondary mt-5"
                :aria-label="t('common.delete')"
                @click="draft.tiers.splice(index, 1)"
              >
                ×
              </button>
            </div>
            <button
              type="button"
              class="btn btn-secondary"
              @click="
                draft.tiers.push({
                  members: (draft.tiers.at(-1)?.members ?? 1) + 1,
                  quota_usd:
                    (draft.tiers.at(-1)?.quota_usd ?? draft.base_quota_usd) + 1
                })
              "
            >
              {{ t('groupBuy.addTier') }}
            </button>
          </div>
          <QuotaLadder v-if="validQuotaPreview" :product="draft" />
          <fieldset class="gb-strip space-y-3 p-3 text-sm">
            <label class="flex items-center gap-2 font-medium">
              <input v-model="draft.for_sale" type="checkbox" />
              {{ t('groupBuy.forSale') }}
            </label>
            <div class="grid gap-3 sm:grid-cols-2">
              <label class="min-w-0">{{ t('groupBuy.saleFrom') }}
                <input v-model="saleStart" data-testid="sale-start" class="input mt-1 w-full" type="datetime-local" step="1" />
              </label>
              <label class="min-w-0">{{ t('groupBuy.saleUntil') }}
                <input v-model="saleEnd" data-testid="sale-end" class="input mt-1 w-full" type="datetime-local" step="1" />
              </label>
            </div>
            <p class="text-xs leading-5 text-gray-500 dark:text-dark-400">{{ t(draft.for_sale ? 'groupBuy.saleWindowHint' : 'groupBuy.saleOffHint') }}</p>
            <label class="flex items-center gap-2">
              <input v-model="draft.block_join_after_sale" data-testid="block-join" type="checkbox" />
              {{ t('groupBuy.blockLateJoin') }}
            </label>
            <label class="flex items-center gap-2">
              <input v-model="draft.disable_coupons" data-testid="disable-coupons" type="checkbox" />
              {{ t('groupBuy.noCoupons') }}
            </label>
          </fieldset>
          <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">
            {{ t('groupBuy.rules') }} {{ t('groupBuy.productHint') }}
          </p>
          <p v-if="formError" class="gb-notice gb-notice-error p-3" role="alert">
            {{ formError }}
          </p>
        </form>
        <template #footer>
          <button
            class="btn btn-secondary"
            :disabled="saving"
            @click="draft = null"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            form="group-buy-product-form"
            type="submit"
            class="btn btn-primary"
            :disabled="saving"
          >
            {{ t('common.save') }}
          </button>
        </template>
      </BaseDialog>
    </div>
  </AppLayout>
</template>
<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useTimestamp } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import AdminTeamRecords from './AdminTeamRecords.vue'
import AdminEntitlementsPanel from './AdminEntitlementsPanel.vue'
import AdminCoupons from './AdminCoupons.vue'
import AdminRulesManager from './AdminRulesManager.vue'
import AdminAnnouncementPanel from './AdminAnnouncementPanel.vue'
import AdminGiftCards from './AdminGiftCards.vue'
import QuotaLadder from './QuotaLadder.vue'
import { adminGroupBuyAPI } from '@/api/groupBuy'
import adminAPI from '@/api/admin'
import { useAppStore } from '@/stores/app'
import type { GroupBuyProduct } from '@/types/groupBuy'
import type { AdminGroup } from '@/types'
import { cny, productSaleState, usd } from './model'
import { extractApiErrorMessage } from '@/utils/apiError'
import { beijingDateTimeLocalToRfc3339, toBeijingDateTimeLocal, formatBeijingDateTimeToMinute } from '@/utils/beijingDateTime'
import './glass.css'
const { t } = useI18n()
const app = useAppStore()
const tab = ref<'products' | 'teams' | 'cards' | 'giftCards' | 'coupons' | 'ruleManagement' | 'announcement'>('products')
const giftCardsPanel = ref<InstanceType<typeof AdminGiftCards> | null>(null)
const announcementPanel = ref<InstanceType<typeof AdminAnnouncementPanel> | null>(null)
const loading = ref(true)
const error = ref('')
const formError = ref('')
const saving = ref(false)
const products = ref<GroupBuyProduct[]>([])
const recordsPanel = ref<InstanceType<typeof AdminTeamRecords> | null>(null)
const groups = ref<AdminGroup[]>([])
const entitlementsPanel = ref<InstanceType<typeof AdminEntitlementsPanel> | null>(null)
const policy = ref<Awaited<ReturnType<typeof adminGroupBuyAPI.freezePolicy>> | null>(null)
const policyLoading = ref(false)
const policyLoadError = ref('')
const now = useTimestamp({ interval: 1000 })
const policyStatus = computed(() => {
  const window = policy.value
  if (!window?.enabled) return 'freezePolicyInactive'
  if (window.starts_at && now.value < Date.parse(window.starts_at)) return 'freezePolicyScheduled'
  if (window.ends_at && now.value >= Date.parse(window.ends_at)) return 'freezePolicyEnded'
  return 'freezePolicyActive'
})
const policyOpen = ref(false)
const policyError = ref('')
const freezePolicyEnabled = ref(false)
const freezePolicyStarts = ref('')
const freezePolicyEnds = ref('')
const freezePolicySaving = ref(false)
const draft = ref<GroupBuyProduct | null>(null)
const validQuotaPreview = computed(() => {
  const product = draft.value
  return product && product.price_cny > 0 && product.base_quota_usd > 0 && product.tiers.every(
    (tier, index) => Number.isFinite(tier.quota_usd) && tier.quota_usd > (product.tiers[index - 1]?.quota_usd ?? product.base_quota_usd)
  )
})
const productFields = [
  { key: 'price_cny', label: 'price', min: 0.01, step: 0.01 },
  { key: 'max_members', label: 'maxMembers', min: 2, step: 1 },
  { key: 'recruitment_hours', label: 'recruitmentHours', min: 1, step: 1 },
  { key: 'sort_order', label: 'sortOrder', min: 0, step: 1 }
] as const
function refresh() {
  void loadPolicy()
  if (tab.value === 'announcement' && announcementPanel.value) void announcementPanel.value.refresh()
  else if (tab.value === 'giftCards' && giftCardsPanel.value) void giftCardsPanel.value.refresh()
  else if (tab.value === 'teams' && recordsPanel.value) void recordsPanel.value.refresh()
  else if (tab.value === 'cards' && entitlementsPanel.value) void entitlementsPanel.value.refresh()
  else void load()
}
async function load() {
  loading.value = true
  error.value = ''
  try {
    [products.value, groups.value] = await Promise.all([adminGroupBuyAPI.products(), adminAPI.groups.getAll()])
  } catch (err) {
    error.value = extractApiErrorMessage(err, t('groupBuy.loadFailed'))
  } finally {
    loading.value = false
  }
}
async function loadPolicy() {
  if (policyLoading.value || policyOpen.value) return
  policyLoading.value = true
  policyLoadError.value = ''
  try {
    policy.value = await adminGroupBuyAPI.freezePolicy()
  } catch (err) {
    policy.value = null
    policyLoadError.value = extractApiErrorMessage(err, t('groupBuy.loadFailed'))
  } finally {
    policyLoading.value = false
  }
}
function openFreezePolicy() {
  if (!policy.value) return
  freezePolicyEnabled.value = policy.value.enabled
  freezePolicyStarts.value = toBeijingDateTimeLocal(policy.value.starts_at)
  freezePolicyEnds.value = toBeijingDateTimeLocal(policy.value.ends_at)
  policyError.value = ''
  policyOpen.value = true
}
async function saveFreezePolicy() {
  if (freezePolicySaving.value) return
  policyError.value = ''
  const startsAt = beijingDateTimeLocalToRfc3339(freezePolicyStarts.value)
  const endsAt = beijingDateTimeLocalToRfc3339(freezePolicyEnds.value)
  if ((freezePolicyStarts.value && !startsAt) || (freezePolicyEnds.value && !endsAt)) {
    policyError.value = t('groupBuy.freezePolicyFailed')
    return
  }
  if (startsAt && endsAt && Date.parse(endsAt) <= Date.parse(startsAt)) {
    policyError.value = t('groupBuy.freezeInvalidRange')
    return
  }
  freezePolicySaving.value = true
  try {
    const update = { enabled: freezePolicyEnabled.value, starts_at: startsAt, ends_at: endsAt }
    await adminGroupBuyAPI.setFreezePolicy(update)
    policy.value = update
    policyOpen.value = false
    app.showSuccess(t('groupBuy.freezePolicySaved'))
  } catch (err) {
    policyError.value = extractApiErrorMessage(err, t('groupBuy.freezePolicyFailed'))
  } finally { freezePolicySaving.value = false }
}
const saleStart = ref('')
const saleEnd = ref('')
function editProduct(product?: GroupBuyProduct) {
  saleStart.value = toBeijingDateTimeLocal(product?.sale_starts_at)
  saleEnd.value = toBeijingDateTimeLocal(product?.sale_ends_at)
  formError.value = ''
  draft.value = product
    ? { ...product, tiers: product.tiers.map((tier) => ({ ...tier })) }
    : {
        id: 0,
        group_id: 0,
        group_name: '',
        platform: '',
        name: '',
        description: '',
        price_cny: 0,
        base_quota_usd: 0,
        tiers: [],
        max_members: 10,
        recruitment_hours: 48,
        for_sale: false,
        block_join_after_sale: false,
        disable_coupons: false,
        sort_order: 0
      }
}
async function saveProduct() {
  if (!draft.value || saving.value) return
  const starts = beijingDateTimeLocalToRfc3339(saleStart.value)
  const ends = beijingDateTimeLocalToRfc3339(saleEnd.value)
  if ((saleStart.value && !starts) || (saleEnd.value && !ends) || (starts && ends && Date.parse(ends) <= Date.parse(starts))) {
    formError.value = t('groupBuy.saleInvalidRange')
    return
  }
  const product = { ...draft.value, sale_starts_at: starts, sale_ends_at: ends }
  let members = 1
  let quota = product.base_quota_usd
  const validTiers = product.tiers.every((tier) => {
    const valid =
      Number.isInteger(tier.members) &&
      tier.members > members &&
      tier.members <= product.max_members &&
      Number.isFinite(tier.quota_usd) &&
      tier.quota_usd > quota
    members = tier.members
    quota = tier.quota_usd
    return valid
  })
  if (
    !product.name.trim() ||
    !product.group_id ||
    !Number.isFinite(product.price_cny) ||
    product.price_cny <= 0 ||
    !Number.isFinite(product.base_quota_usd) ||
    product.base_quota_usd <= 0 ||
    !validTiers ||
    !Number.isInteger(product.max_members) ||
    product.max_members < 2 ||
    !Number.isInteger(product.recruitment_hours) ||
    product.recruitment_hours < 1
  ) {
    formError.value = t('groupBuy.invalidProduct')
    return
  }
  saving.value = true
  formError.value = ''
  try {
    await adminGroupBuyAPI.saveProduct(product)
    draft.value = null
    app.showSuccess(t('groupBuy.saved'))
    products.value = await adminGroupBuyAPI.products()
  } catch (err) {
    formError.value = extractApiErrorMessage(err, t('groupBuy.loadFailed'))
  } finally {
    saving.value = false
  }
}
onMounted(refresh)
</script>

<style scoped>
.gb-tabs {
  max-width: 100%;
}
</style>
