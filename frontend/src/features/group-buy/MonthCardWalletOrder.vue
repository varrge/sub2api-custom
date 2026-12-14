<template>
  <div class="wallet-orders">
    <section v-for="group in draft" :key="group.id" class="wallet-order-group" :aria-label="group.name">
      <p class="wallet-order-group-name">{{ group.name }}</p>
      <VueDraggable v-model="group.items" :animation="180" filter=".wallet-no-drag" :prevent-on-filter="false" :disabled="saving" :force-fallback="true"
        :delay-on-touch-only="true" :delay="100" :touch-start-threshold="5" ghost-class="wallet-drag-ghost"
        class="wallet-order-list" role="list" @start="dragging = true; emit('dragging', true)" @end="finish(group.id)">
        <article v-for="(item, index) in group.items" :key="refKey(item)" class="wallet-order-item" role="listitem"
          :class="{ selected: item.card?.id === selectedId, frozen: item.card?.status === 'frozen', legacy: item.kind === 'legacy', clickable: !!item.card }"
          :data-testid="`wallet-item-${refKey(item)}`"
          @click="item.card && selectCard(item.card.id)">
          <div class="wallet-order-top">
            <div class="wallet-order-badges">
              <span class="wallet-order-index">{{ String(index + 1).padStart(2, '0') }}</span>
              <span v-if="firstSpendable.get(group.id) === index" class="wallet-order-first">{{ t('groupBuy.first') }}</span>
            </div>
            <button type="button" class="wallet-grip" :disabled="saving" :aria-label="t('groupBuy.wallet.dragCard', { name: item.card?.product_name ?? t('groupBuy.legacy') })"
              :title="t('groupBuy.wallet.keyboardSort')" @click.stop @keydown.up.prevent="move(group,index,index-1)" @keydown.left.prevent="move(group,index,index-1)"
              @keydown.down.prevent="move(group,index,index+1)" @keydown.right.prevent="move(group,index,index+1)">
              <svg viewBox="0 0 20 20" width="18" height="18" fill="currentColor" aria-hidden="true"><circle v-for="point in dots" :key="point.join(',')" :cx="point[0]" :cy="point[1]" r="1.4" /></svg>
            </button>
          </div>
          <button v-if="item.card" type="button" class="wallet-card-select" :aria-pressed="item.card.id === selectedId"
            :data-testid="`wallet-select-${item.card.id}`" @click.stop="selectCard(item.card.id)">
            <div class="wallet-card-row-main">
              <div class="wallet-card-meta">
                <strong>{{ item.card.product_name }}</strong>
                <span class="wallet-card-tail">{{ t('groupBuy.cardCode') }} ···· {{ item.card.code.slice(-6) }}</span>
              </div>
              <span class="wallet-card-available" :class="{ 'wallet-card-paused': item.card.status === 'frozen' }">
                {{ item.card.status === 'frozen' ? t('groupBuy.frozenInOrder') : usd(spendableQuota(item.card, now)) }}
              </span>
            </div>
          </button>
          <div v-else class="wallet-legacy-info"><strong>{{ t('groupBuy.legacy') }} #{{ item.id }}</strong><span>{{ t('groupBuy.wallet.legacyHint') }}</span></div>
          <div v-if="item.card" class="wallet-price wallet-no-drag" @pointerenter="onPriceEnter($event, item.id)" @pointerleave="onPriceLeave(item.id)" @click.stop>
            <button type="button" :aria-label="t('groupBuy.wallet.priceDetails')" :data-testid="`wallet-price-${item.id}`"
              :aria-expanded="isPriceVisible(item.id)" :aria-controls="`wallet-price-tip-${item.id}`"
              @click.stop="togglePrice(item.id)"
              @blur="closePrice(item.id)" @keydown.esc.stop="closePrice(item.id)">
              <span>{{ item.card.card_kind === 'gift' ? t('groupBuy.giftSource') : item.card.purchase_price_cny != null ? cny(item.card.purchase_price_cny) : t('groupBuy.wallet.priceDetails') }}</span>
              <span aria-hidden="true">{{ isPriceVisible(item.id) ? '▴' : 'ⓘ' }}</span>
            </button>
            <div v-if="isPriceVisible(item.id)" :id="`wallet-price-tip-${item.id}`" class="wallet-price-tooltip" role="tooltip">
              <p>{{ t('groupBuy.wallet.originalPrice') }} <strong>{{ item.card.original_price_cny != null ? cny(item.card.original_price_cny) : t('groupBuy.wallet.noPrice') }}</strong></p>
              <p>{{ t('groupBuy.wallet.purchasePrice') }} <strong>{{ item.card.purchase_price_cny != null ? cny(item.card.purchase_price_cny) : t('groupBuy.wallet.noPrice') }}</strong></p>
              <small>{{ t(item.card.card_kind === 'gift' ? 'groupBuy.giftNoReset' : 'groupBuy.wallet.feeHint') }}</small>
            </div>
          </div>
        </article>
      </VueDraggable>
    </section>
  </div>
</template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { VueDraggable } from 'vue-draggable-plus'
import type { EntitlementRef } from '@/types/groupBuy'
import { cny, refKey, usd } from './model'
import { spendableQuota, type WalletGroup } from './walletModel'
const props = defineProps<{ groups: WalletGroup[]; now: number; selectedId: number | null; saving: boolean }>()
const emit = defineEmits<{ select: [id: number]; reorder: [groupId: number, items: EntitlementRef[]]; dragging: [value: boolean] }>()
const { t } = useI18n()
const dots = [[7,4],[13,4],[7,10],[13,10],[7,16],[13,16]]
const draft = ref<WalletGroup[]>([])
const dragging = ref(false)
const priceOpen = ref<number | null>(null)
const hoverPrice = ref<number | null>(null)
const suppressedHover = ref<number | null>(null)

function sync() { draft.value = props.groups.map(group => ({ ...group, items: [...group.items] })) }
watch(() => props.groups, () => { if (!dragging.value) sync() }, { immediate: true })
watch(() => props.saving, value => { if (!value && !dragging.value) sync() })

const firstSpendable = computed(() => new Map(draft.value.map(group => [
  group.id,
  group.items.findIndex(item => item.kind === 'legacy' || (item.card && spendableQuota(item.card, props.now) > 0))
])))

function selectCard(id: number) {
  priceOpen.value = null
  hoverPrice.value = null
  emit('select', id)
}

function isPriceVisible(id: number) {
  return priceOpen.value === id || (hoverPrice.value === id && suppressedHover.value !== id)
}

function onPriceEnter(event: PointerEvent, id: number) {
  if (event.pointerType === 'mouse' && suppressedHover.value !== id) {
    hoverPrice.value = id
  }
}

function onPriceLeave(id: number) {
  if (hoverPrice.value === id) hoverPrice.value = null
  if (suppressedHover.value === id) suppressedHover.value = null
}

function togglePrice(id: number) {
  if (priceOpen.value === id) {
    priceOpen.value = null
    hoverPrice.value = null
    suppressedHover.value = id
  } else {
    priceOpen.value = id
    suppressedHover.value = null
  }
}

function closePrice(id: number) {
  if (priceOpen.value === id) priceOpen.value = null
  if (hoverPrice.value === id) hoverPrice.value = null
}

function finish(groupId: number) {
  dragging.value = false
  emit('dragging', false)
  if (props.saving) { sync(); return }
  // Sortable can retain an end callback from before the wallet clock replaced the group objects.
  const group = draft.value.find(item => item.id === groupId)
  if (!group) return
  emit('reorder', group.id, group.items.map(({kind,id}) => ({kind,id})))
}
function move(group: WalletGroup, from: number, to: number) {
  if (props.saving || to < 0 || to >= group.items.length) return
  const [item] = group.items.splice(from,1)
  group.items.splice(to,0,item)
  finish(group.id)
}
</script>
<style scoped>
.wallet-orders{display:flex;flex-direction:column;gap:18px}
.wallet-order-group-name{font-size:12px;font-weight:600;color:#8c7f73;margin-bottom:10px}
.wallet-order-list{display:grid;grid-template-columns:1fr;gap:10px}
.wallet-order-item{position:relative;min-width:0;padding:12px 14px;border:1px solid #e7d6c4;background:#fffdfa;border-radius:14px;box-shadow:0 2px 6px #67411c05;transition:border-color .15s,box-shadow .15s;cursor:grab}
.wallet-order-item.clickable{cursor:pointer}
.wallet-order-item:hover{border-color:#c9976f}
.wallet-order-item.selected{border:2px solid #b17a50;padding:11px 13px;box-shadow:0 6px 18px #b17a5018}
.wallet-order-top{display:flex;align-items:center;justify-content:space-between;gap:8px;color:#b2a59a;margin-bottom:6px}
.wallet-order-badges{display:flex;align-items:center;gap:6px}
.wallet-order-index{font:600 11px ui-monospace,monospace;padding:2px 6px;border-radius:5px;background:#f5ede4;color:#6e5b4b}
.wallet-order-first{font-size:11px;font-weight:600;padding:2px 7px;border-radius:5px;background:#f7e6d8;color:#8a5c24}
.wallet-grip{display:grid;place-items:center;cursor:grab;touch-action:none;width:28px;height:24px;border-radius:6px;color:#a79585;background:#f6efe7}
.wallet-grip:active{cursor:grabbing}.wallet-grip:disabled{opacity:.45;cursor:wait}
.wallet-card-select{display:block;text-align:left;width:100%;cursor:pointer}
.wallet-card-row-main{display:flex;align-items:baseline;justify-content:space-between;gap:12px}
.wallet-card-meta{display:flex;flex-direction:column;gap:3px;min-width:0}
.wallet-card-select strong,.wallet-legacy-info strong{font-size:14px;font-weight:600;color:#2f2a27;line-height:1.4;overflow-wrap:anywhere}
.wallet-card-tail{color:#9b9591;font-size:11px;font-family:ui-monospace,monospace}
.wallet-card-available{color:#a9754e;font-size:16px;font-weight:700;font-variant-numeric:tabular-nums;flex-shrink:0}
.wallet-card-paused{color:#63859b;font-size:12px;font-weight:600}
.wallet-legacy-info{display:flex;flex-direction:column;gap:4px}
.wallet-legacy-info span{font-size:12px;color:#99928b;line-height:1.5}
.wallet-order-item.legacy{background:#f6f4f1;border-style:dashed}
.wallet-price{font-size:11px;color:#9f8772;margin-top:8px;border-top:1px solid #eee5db;padding-top:7px}
.wallet-price>button{cursor:pointer;display:flex;justify-content:space-between;align-items:center;width:100%;text-align:left}
.wallet-price-tooltip{position:absolute;left:10px;right:10px;bottom:36px;z-index:20;padding:12px;border-radius:12px;background:#fffdf9;border:1px solid #e1cbb4;box-shadow:0 8px 24px #3d24192b;color:#706256}
.wallet-price-tooltip p{display:flex;justify-content:space-between;gap:10px;margin-bottom:6px;line-height:1.45}.wallet-price-tooltip strong{white-space:nowrap;font-weight:600}.wallet-price-tooltip small{display:block;font-size:11px;color:#a2968a;line-height:1.45}
.wallet-drag-ghost{opacity:.35;background:#eddbc8}
button:focus-visible{outline:2px solid #b17a50;outline-offset:3px}
.dark .wallet-order-group-name{color:#b5a495}
.dark .wallet-order-item{background:#292521;border-color:#5b493b}
.dark .wallet-order-item:hover{border-color:#c7996f}
.dark .wallet-order-item.selected{border-color:#e5b99a}
.dark .wallet-order-index{background:#3b3027;color:#e5d0bc}
.dark .wallet-order-first{background:rgba(229,185,154,.18);color:#e5b99a}
.dark .wallet-card-select strong,.dark .wallet-legacy-info strong{color:#eee4da}
.dark .wallet-card-available{color:#e5b99a}
.dark .wallet-card-paused{color:#7dd3fc}
.dark .wallet-grip{background:#3b3027;color:#c4ac94}
.dark .wallet-price-tooltip{background:#302820;border-color:#6b503a;color:#e5d0bc}
.dark .wallet-price{border-color:#4b3d30;color:#c4ac94}
@media(max-width:1023px) and (min-width:601px){.wallet-order-list{grid-template-columns:repeat(2,minmax(0,1fr))}}
@media(max-width:600px){.wallet-order-item{padding:11px 12px}.wallet-order-item.selected{padding:10px 11px}.wallet-card-select strong{font-size:13px}.wallet-price-tooltip{left:6px;right:6px;padding:10px}}
@media(prefers-reduced-motion:reduce){.wallet-order-item{transition:none}}
</style>
