<template>
  <section class="space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-xl font-bold text-gray-900 dark:text-white">{{ t('groupBuy.purchase') }}</h2>
        <p class="mt-1 text-sm leading-6 text-gray-500 dark:text-gray-400">{{ t('groupBuy.independent') }}</p>
      </div>
      <RouterLink to="/group-buy" class="btn btn-secondary">{{ t('groupBuy.hall') }}</RouterLink>
    </div>
    <div v-if="groups.size > 1 || groupId" role="group" :aria-label="t('groupBuy.group')" class="gb-panel flex gap-1.5 overflow-x-auto p-2">
      <button type="button" class="gb-tab shrink-0" :class="{ 'gb-tab-active': !groupId }" :aria-pressed="!groupId"
        @click="$emit('filter', 0)">{{ t('groupBuy.allGroups') }}</button>
      <button v-for="[id, name] in groups" :key="id" type="button" class="gb-tab shrink-0"
        :class="{ 'gb-tab-active': groupId === id }" :aria-pressed="groupId === id" @click="$emit('filter', id)">{{ name }}</button>
    </div>
    <p v-if="error" class="gb-notice gb-notice-error p-3" role="alert">
      {{ error }} <button class="underline underline-offset-2" @click="load">{{ t('groupBuy.retry') }}</button>
    </p>
    <p v-else-if="loading" class="py-8 text-center text-gray-500 dark:text-gray-400">{{ t('common.loading') }}</p>
    <p v-else-if="!filteredProducts.length" class="gb-panel p-8 text-center text-gray-500 dark:text-gray-400">{{ t('groupBuy.noProducts') }}</p>
    <div v-else class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      <article v-for="product in filteredProducts" :key="product.id" class="gb-panel gb-panel-hover flex h-full min-w-0 flex-col p-4 sm:p-5">
        <div class="flex items-center justify-between gap-2">
          <p class="gb-label truncate">{{ product.group_name }} · {{ product.platform }}</p>
          <button type="button" class="gbp-rules shrink-0" @click="openDetails(product)">{{ t('groupBuy.viewRules') }} ›</button>
        </div>
        <h3 class="mt-2 break-words text-lg font-semibold text-gray-900 dark:text-white">{{ product.name }}</h3>
        <p class="mt-1 flex flex-wrap items-baseline gap-x-2">
          <span class="gb-accent text-xl font-bold">{{ cny(product.price_cny) }}</span>
          <span class="text-xs text-gray-500 dark:text-gray-400">/ {{ t('groupBuy.cardValidity') }}</span>
        </p>
        <p v-if="product.sale_ends_at" class="gb-accent mt-2 text-xs">{{ t('groupBuy.saleUntil') }} {{ formatBeijingDateTimeToMinute(product.sale_ends_at) }}</p>
        <dl class="mt-3 space-y-1 border-y border-gray-200/70 py-3 text-sm dark:border-dark-600">
          <div class="flex items-baseline justify-between gap-2"><dt class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('groupBuy.baseQuota') }}</dt><dd class="font-semibold tabular-nums text-gray-900 dark:text-white">{{ usd(product.base_quota_usd) }}</dd></div>
          <div class="flex items-baseline justify-between gap-2"><dt class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('groupBuy.weeklyQuota') }}</dt><dd class="tabular-nums text-gray-700 dark:text-gray-300">{{ usd(product.base_quota_usd / 4) }}</dd></div>
        </dl>
        <div v-if="product.tiers.length" class="mt-2.5">
          <p class="gb-label">{{ t('groupBuy.quotaPreview') }}</p>
          <div class="gbp-grid mt-1">
            <div v-for="(step, index) in previewSteps(product)" :key="step.members" class="gbp-cell" :class="{ 'gbp-cell-initial': index === 0 }">
              <span class="gbp-cell-label">{{ index === 0 ? t('groupBuy.previewInitial') : t('groupBuy.previewMembers', { members: step.members }) }}</span>
              <span class="gbp-cell-amount" :class="{ 'gb-accent': index === 0 }">{{ usdCompact(step.quota_usd) }}</span>
            </div>
            <button v-if="product.tiers.length > 3" type="button" class="gbp-cell gbp-more" @click="openDetails(product)">
              <span class="gbp-cell-label">{{ t('groupBuy.tierTotalCount', { count: product.tiers.length + 1 }) }}</span>
              <span class="gbp-cell-amount">{{ t('groupBuy.inspect') }} ›</span>
            </button>
          </div>
        </div>
        <div class="mt-auto grid grid-cols-2 gap-2 pt-5">
          <button type="button" class="btn btn-secondary flex-col !px-2" @click="$emit('select', { product, mode: 'solo' })">
            {{ t('groupBuy.solo') }}<span class="text-xs font-normal opacity-80">{{ t('groupBuy.soloActionSub') }}</span>
          </button>
          <button type="button" class="btn btn-primary flex-col !px-2" @click="$emit('select', { product, mode: 'create' })">
            {{ t('groupBuy.create') }}<span v-if="product.tiers.length" class="text-xs font-normal opacity-90">{{ t('groupBuy.createActionSub') }}</span>
          </button>
        </div>
      </article>
    </div>
    <ProductDetailsDialog :show="detailsOpen" :product="detailProduct" @close="detailsOpen = false" />
  </section>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { groupBuyAPI } from '@/api/groupBuy'
import type { GroupBuyProduct, MonthCardSelection } from '@/types/groupBuy'
import { useTimestamp } from '@vueuse/core'
import { formatBeijingDateTimeToMinute } from '@/utils/beijingDateTime'
import { cny, productSaleState, quotaSteps, usd } from './model'
import ProductDetailsDialog from './ProductDetailsDialog.vue'
import './glass.css'

const props = defineProps<{ groupId?: number }>()
defineEmits<{ select: [selection: MonthCardSelection]; filter: [groupId: number] }>()
const { t } = useI18n()
const products = ref<GroupBuyProduct[]>([])
const loading = ref(true)
const error = ref('')
const detailsOpen = ref(false)
const detailProduct = ref<GroupBuyProduct | null>(null)
const now = useTimestamp({ interval: 1000 })
const onSale = computed(() => products.value.filter(p => productSaleState(p, now.value) === 'saleOpen'))
const groups = computed(() => new Map(onSale.value.map(p => [p.group_id, p.group_name])))
const filteredProducts = computed(() => onSale.value.filter(p => !props.groupId || p.group_id === props.groupId))
const previewFormat = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', minimumFractionDigits: 0, maximumFractionDigits: 8 })
const usdCompact = (amount: number) => previewFormat.format(amount)
function previewSteps(product: GroupBuyProduct) {
  const steps = quotaSteps(product)
  return steps.length <= 4 ? steps : [steps[0], steps[1], steps[steps.length - 1]]
}
function openDetails(product: GroupBuyProduct) { detailProduct.value = product; detailsOpen.value = true }
async function load() {
  loading.value = true; error.value = ''
  try { products.value = await groupBuyAPI.products() } catch { error.value = t('groupBuy.loadFailed') } finally { loading.value = false }
}
onMounted(load)
// Upcoming products are deliberately absent from the public API. Refresh the
// open catalog on the minute without replacing the current list on a failure.
watch(() => Math.floor(now.value / 60_000), async () => {
  if (document.hidden || loading.value || error.value) return
  try {
    products.value = await groupBuyAPI.products()
  } catch {
    // Keep the last list. The sale-end filter above still applies.
  }
})
</script>

<style scoped>
.gbp-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: .375rem; }
.gbp-cell { display: flex; min-width: 0; flex-direction: column; align-items: center; justify-content: center; gap: .0625rem; border-radius: .5rem; padding: .375rem .25rem; text-align: center; background: var(--surface-inset); border: 1px solid var(--surface-border); }
.gbp-cell-initial { border-color: rgb(79 110 247 / .32); background: rgb(79 110 247 / .07); }
.dark .gbp-cell { background: var(--surface-inset); border-color: var(--surface-border); }
.dark .gbp-cell-initial { border-color: rgb(141 168 255 / .32); background: rgb(141 168 255 / .10); }
.gbp-cell-label, .gbp-cell-amount { max-width: 100%; overflow-wrap: anywhere; line-height: 1.25; }
.gbp-cell-label { font-size: .6875rem; color: rgb(102 112 133); }
.gbp-cell-amount { font-size: .75rem; font-weight: 600; font-variant-numeric: tabular-nums; color: rgb(15 23 42); }
.dark .gbp-cell-label { color: rgb(156 163 175); } .dark .gbp-cell-amount { color: #f8fafc; }
.gbp-more { cursor: pointer; color: rgb(59 91 219); } .dark .gbp-more, .dark .gbp-rules { color: rgb(141 168 255); }
.gbp-more:focus-visible, .gbp-rules:focus-visible { outline: 2px solid rgb(79 110 247 / .5); outline-offset: 2px; }
.gbp-rules { font-size: .75rem; font-weight: 500; color: rgb(59 91 219); text-decoration: underline dotted; text-underline-offset: 3px; }
</style>
