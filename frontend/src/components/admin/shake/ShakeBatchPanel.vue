<template>
  <section class="space-y-3 border-t border-gray-200 pt-4 text-sm dark:border-dark-700">
    <div class="flex flex-wrap items-center gap-2">
      <h3 class="mr-auto font-semibold">{{ t('shakeAdmin.batches') }}</h3>
      <button class="btn btn-secondary btn-sm" type="button" :title="t('common.refresh')" :aria-label="t('common.refresh')" @click="refresh">
        <Icon name="refresh" size="sm" />
      </button>
      <button v-if="campaign.status !== 'ended'" class="btn btn-primary btn-sm" data-testid="new-batch" type="button" @click="start">
        <Icon name="gift" size="sm" />{{ t('shakeAdmin.batchGrant') }}
      </button>
    </div>
    <div v-if="batches.length" class="max-h-80 overflow-auto">
      <table class="block w-full text-left text-xs tabular-nums xl:table">
        <thead class="hidden text-gray-500 dark:text-dark-400 xl:table-header-group">
          <tr><th v-for="label in columns" :key="label" class="pb-2 pr-3 font-medium">{{ t('shakeAdmin.' + label) }}</th><th /></tr>
        </thead>
        <tbody class="block xl:table-row-group">
          <tr v-for="b in batches" :key="b.id" class="grid grid-cols-2 items-center gap-3 border-t border-gray-100 py-3 dark:border-dark-700 xl:table-row">
            <td class="col-span-2 min-w-0 break-words xl:max-w-52 xl:py-3 xl:pr-3">
              <p class="font-medium">{{ audienceName(b.plan.audience) }} · {{ tierName(b.plan.card_tier) }} × {{ b.plan.quantity }}</p>
              <p class="mt-1 text-gray-500 dark:text-dark-400">{{ b.plan.reason }}</p>
              <code class="text-[11px] text-gray-500" :title="b.id">#{{ b.id.slice(0, 8) }}</code>
            </td>
            <td class="col-span-2 xl:pr-3">
              <span class="block text-gray-500 xl:hidden">{{ t('shakeAdmin.batchPeriod') }}</span>
              {{ fmt(b.send_at) }}<br class="hidden xl:block" /><span class="xl:hidden"> / </span>{{ fmt(b.expires_at) }}
            </td>
            <td class="row-start-5 xl:pr-3" :class="b.status === 'issued' ? 'text-emerald-600 dark:text-emerald-400' : 'text-gray-500'">{{ t(`shakeAdmin.batch_${b.status}`) }}</td>
            <td v-for="(value, key) in batchStats(b)" :key="key" class="break-all">
              <span class="mb-1 block break-normal text-gray-500 dark:text-dark-400 xl:hidden">{{ t(`shakeAdmin.${key}`) }}</span>
              {{ value }}
            </td>
            <td class="row-start-5 text-right">
              <button v-if="b.status === 'scheduled' || b.available > 0" type="button" class="btn btn-secondary btn-sm" data-testid="revoke-batch" @click="revoke = b">
                {{ t(b.status === 'scheduled' ? 'shakeAdmin.cancelBatch' : 'shakeAdmin.revokeBatch') }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else class="text-xs text-gray-500">{{ t('shakeAdmin.noBatches') }}</p>

    <BaseDialog :show="open" :title="t(preview ? 'shakeAdmin.batchReview' : 'shakeAdmin.batchGrant')" width="wide"
      :close-on-escape="!busy" :show-close-button="!busy" @close="open = false">
      <div class="space-y-4 text-sm">
        <div class="flex flex-wrap items-center justify-between gap-1">
          <strong class="break-all">{{ campaign.config.name }}</strong>
          <span class="text-xs text-gray-500 dark:text-dark-400">{{ t('shakeAdmin.batchEnd') }} {{ fmt(campaign.config.ends_at) }}</span>
        </div>
        <template v-if="preview">
          <dl data-testid="batch-summary" class="grid grid-cols-3 gap-2 rounded-lg bg-primary-50 p-3 text-primary-900 dark:bg-primary-900/20 dark:text-primary-100">
            <div v-for="item in summary" :key="item.label" class="min-w-0">
              <dt class="text-xs">{{ t('shakeAdmin.' + item.label) }}</dt>
              <dd class="mt-1 break-all text-lg font-semibold tabular-nums">{{ item.value }}</dd>
            </div>
          </dl>
          <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2">
            <dt>{{ t('shakeAdmin.batchAudience') }}</dt><dd class="break-words">{{ audienceName(preview.plan.audience) }} {{ preview.plan.user_ids?.join(', ') }}</dd>
            <dt>{{ t('shakeAdmin.perUser') }}</dt><dd>{{ tierName(preview.plan.card_tier) }} × {{ preview.plan.quantity }}</dd>
            <dt>{{ t('shakeAdmin.sendTime') }}</dt><dd>{{ preview.plan.send_at ? fmt(preview.send_at) : t('shakeAdmin.now') }}</dd>
            <dt>{{ t('shakeAdmin.expires') }}</dt><dd>{{ fmt(preview.expires_at) }}</dd>
            <dt>{{ t('shakeAdmin.batchReason') }}</dt><dd class="min-w-0 break-all">{{ preview.plan.reason }}</dd>
          </dl>
          <p class="text-xs leading-5 text-gray-500 dark:text-dark-400">{{ t('shakeAdmin.estimateHint') }}</p>
        </template>
        <fieldset v-else :disabled="busy" class="grid min-w-0 grid-cols-1 gap-4 sm:grid-cols-2">
          <label class="sm:col-span-2">{{ t('shakeAdmin.batchAudience') }}
            <select v-model="form.audience" data-testid="batch-audience" class="input mt-1 w-full">
              <option disabled value="">{{ t('shakeAdmin.chooseAudience') }}</option>
              <option v-for="scope in audiences" :key="scope" :value="scope">{{ audienceName(scope) }}</option>
            </select>
            <span class="mt-1 block text-xs text-gray-500 dark:text-dark-400">{{ t(form.audience === 'monthly' ? 'shakeAdmin.monthlyHint' : 'shakeAdmin.cutoffHint') }}</span>
          </label>
          <label v-if="form.audience === 'selected'" class="sm:col-span-2">{{ t('shakeAdmin.userIDs') }}
            <textarea v-model="ids" class="input mt-1 w-full" rows="2" placeholder="103, 205, 312" data-testid="batch-ids" />
          </label>
          <label>{{ t('shakeAdmin.cardTier') }}
            <select v-model="form.card_tier" data-testid="batch-tier" class="input mt-1 w-full">
              <option v-for="tier in tiers" :key="tier" :value="tier">{{ tierName(tier) }}</option>
            </select>
          </label>
          <label>{{ t('shakeAdmin.perUser') }}
            <input v-model.number="form.quantity" data-testid="batch-quantity" class="input mt-1 w-full" type="number" min="1" max="100" step="1" />
          </label>
          <label>{{ t('shakeAdmin.sendTime') }}
            <select v-model="timing" class="input mt-1 w-full" data-testid="batch-timing">
              <option value="now">{{ t('shakeAdmin.now') }}</option>
              <option value="scheduled">{{ t('shakeAdmin.scheduled') }}</option>
            </select>
          </label>
          <label>{{ t('shakeAdmin.validity') }}
            <select v-model="form.validity" class="input mt-1 w-full" data-testid="batch-validity">
              <option v-for="key in validities" :key="key" :value="key">{{ t(`shakeAdmin.valid_${key}`) }}</option>
            </select>
          </label>
          <label v-if="timing === 'scheduled'" class="min-w-0">{{ t('shakeAdmin.sendTime') }}
            <input v-model="send" data-testid="batch-send" type="datetime-local" class="input mt-1 w-full" />
          </label>
          <label v-if="form.validity === 'custom'" class="min-w-0">{{ t('shakeAdmin.expires') }}
            <input v-model="until" data-testid="batch-until" type="datetime-local" class="input mt-1 w-full" />
          </label>
          <label class="sm:col-span-2">{{ t('shakeAdmin.reason') }}
            <input v-model.trim="form.reason" data-testid="batch-reason" maxlength="500" class="input mt-1 w-full" />
          </label>
        </fieldset>
        <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
      </div>
      <template #footer>
        <button class="btn btn-secondary" :disabled="busy" @click="preview ? back() : open = false">{{ t(preview ? 'shakeAdmin.edit' : 'common.cancel') }}</button>
        <button v-if="preview" data-testid="confirm-batch" class="btn btn-primary" :disabled="busy" @click="submit">
          {{ t(preview.plan.send_at ? 'shakeAdmin.scheduleBatch' : 'shakeAdmin.confirmBatch') }}
        </button>
        <button v-else data-testid="preview-batch" class="btn btn-primary" :disabled="busy" @click="getPreview">{{ t('shakeAdmin.previewBatch') }}</button>
      </template>
    </BaseDialog>

    <BaseDialog :show="!!revoke" :title="t(revoke?.status === 'scheduled' ? 'shakeAdmin.cancelBatch' : 'shakeAdmin.revokeBatch')" width="narrow"
      :close-on-escape="!busy" :show-close-button="!busy" @close="revoke = null">
      <div v-if="revoke" class="space-y-2 text-sm">
        <p class="break-all font-medium">#{{ revoke.id.slice(0, 8) }} · {{ revoke.plan.reason }}</p>
        <p>{{ t(revoke.status === 'scheduled' ? 'shakeAdmin.cancelWarning' : 'shakeAdmin.revokeWarning', { count: revoke.available }) }}</p>
      </div>
      <template #footer>
        <button class="btn btn-secondary" :disabled="busy" @click="revoke = null">{{ t('common.cancel') }}</button>
        <button data-testid="confirm-revoke" class="btn btn-danger" :disabled="busy" @click="submit">{{ t('common.confirm') }}</button>
      </template>
    </BaseDialog>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import * as api from '@/api/admin/shake'
import type { BatchPlan, ShakeBatch, ShakeCampaign } from '@/api/admin/shake'
import type { BoxCardTier } from '@/api/luckyBox'
import type { StepUpController } from '@/composables/useStepUp'
import { beijingDateTimeLocalToRfc3339, formatBeijingDateTimeToMinute as fmt, toBeijingDateTimeLocal } from '@/utils/beijingDateTime'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{ campaign: ShakeCampaign; stepUp: StepUpController }>()
const emit = defineEmits<{ changed: [message: string]; error: [error: unknown] }>()
const { t } = useI18n()
const columns = ['batchDetails', 'batchPeriod', 'status', 'batchUsers', 'usedTotal', 'available', 'directPaid']
function batchStats(batch: ShakeBatch) {
  const pending = batch.status === 'scheduled'
  const total = pending ? '~' + batch.preview_users * batch.plan.quantity : batch.total
  return {
    batchUsers: pending ? '~' + batch.preview_users : batch.recipients,
    usedTotal: `${batch.used} / ${total}`,
    available: batch.available,
    directPaid: '$' + batch.paid_usd.toFixed(2),
  }
}
const audiences = ['all', 'personal', 'enterprise', 'monthly', 'selected'] as const
const tiers = ['low', 'medium', 'high'] as const
const validities = ['today', '24h', 'custom', 'campaign'] as const
const audienceName = (scope: string) => t('shakeAdmin.' + scope)
const tierName = (tier: BoxCardTier) => t(`luckyBox.tier${tier[0].toUpperCase() + tier.slice(1)}`)
const defaults = () => ({ audience: '' as BatchPlan['audience'] | '', card_tier: 'low' as BoxCardTier, quantity: 1, reason: '', validity: 'today' as BatchPlan['validity'] })
const form = ref(defaults())
const ids = ref('')
const timing = ref<'scheduled' | 'now'>('now')
const send = ref('')
const until = ref('')
const busy = ref(false)
const error = ref('')
const open = ref(false)
const batches = ref<ShakeBatch[]>([])
const preview = ref<ShakeBatch | null>(null)
const revoke = ref<ShakeBatch | null>(null)
const summary = computed(() => preview.value ? [
  { label: 'batchUsers', value: preview.value.preview_users },
  { label: 'batchCards', value: preview.value.total },
  { label: 'estimate', value: '$' + preview.value.estimate_usd.toFixed(2) }
] : [])
let request = 0
async function refresh() {
  const n = ++request
  try {
    const data = await api.listBatches(props.campaign.id)
    if (request === n) batches.value = data
  } catch (e) { if (request === n) emit('error', e) }
}
onMounted(refresh)
function back() {
  preview.value = null
  error.value = ''
}
function start() {
  back()
  form.value = defaults()
  ids.value = ''
  timing.value = props.campaign.status === 'scheduled' ? 'scheduled' : 'now'
  send.value = toBeijingDateTimeLocal(props.campaign.config.starts_at)
  until.value = toBeijingDateTimeLocal(props.campaign.config.ends_at)
  open.value = true
}
async function getPreview() {
  if (busy.value) return
  const f = form.value
  const date = timing.value === 'scheduled' ? beijingDateTimeLocalToRfc3339(send.value) : null
  const end = f.validity === 'custom' ? beijingDateTimeLocalToRfc3339(until.value) : null
  if (!f.audience || f.reason.length < 2 || !Number.isInteger(f.quantity) || f.quantity < 1 || f.quantity > 100 ||
    (timing.value === 'scheduled' && !date) || (f.validity === 'custom' && !end) || (date && end && Date.parse(date) >= Date.parse(end))) {
    error.value = t('shakeAdmin.invalidBatch')
    return
  }
  const plan: BatchPlan = { ...f, audience: f.audience }
  if (f.audience === 'selected') {
    const values = ids.value.trim().split(/[\s,，]+/)
    if (!values.length || values.length > 1000 || values.some(id => !/^[1-9]\d*$/.test(id) || !Number.isSafeInteger(Number(id)))) {
      error.value = t('shakeAdmin.invalidIDs')
      return
    }
    plan.user_ids = [...new Set(values.map(Number))]
  }
  if (date) plan.send_at = date
  if (end) plan.expires_at = end
  busy.value = true
  error.value = ''
  try { preview.value = await api.previewBatch(props.campaign.id, plan) }
  catch (e) { error.value = extractApiErrorMessage(e, t('shakeAdmin.failed')) }
  finally { busy.value = false }
}
async function submit() {
  const batch = revoke.value ?? preview.value
  if (!batch || busy.value) return
  const removing = !!revoke.value
  const id = props.campaign.id
  busy.value = true
  try {
    await props.stepUp.run(() => removing ? api.revokeBatch(id, batch.id) : api.confirmBatch(id, batch.id))
    open.value = false
    revoke.value = null
    back()
    const status = removing ? 'revoked' : batch.plan.send_at ? 'scheduled' : 'issued'
    emit('changed', t(`shakeAdmin.batch_${status}`))
    await refresh()
  } catch (e) { emit('error', e) }
  finally { busy.value = false }
}
</script>
