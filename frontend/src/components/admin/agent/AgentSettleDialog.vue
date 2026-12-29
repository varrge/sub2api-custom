<template>
  <BaseDialog show :title="t('admin.agents.settleForm.title', { email: agent.email })" @close="emit('close')">
    <form id="agent-settle-form" class="space-y-4" @submit.prevent="submit">
      <div class="rounded-xl bg-gray-50 p-4 text-sm dark:bg-dark-800">
        <span class="text-gray-500 dark:text-dark-400">{{ t('agent.balance.available') }}</span>
        <span class="ml-2 text-lg font-semibold text-gray-900 dark:text-white">{{ formatCurrency(agent.balance.available) }}</span>
      </div>
      <div>
        <label for="agent-settle-kind" class="input-label">{{ t('admin.agents.settleForm.kind') }}</label>
        <select id="agent-settle-kind" v-model="form.kind" class="input">
          <option v-for="kind in kinds" :key="kind" :value="kind">{{ t(`agent.ledger.kinds.${kind}`) }}</option>
        </select>
        <p class="input-hint">{{ t(`admin.agents.settleForm.hints.${form.kind}`) }}</p>
      </div>
      <div>
        <label for="agent-settle-amount" class="input-label">{{ t('admin.agents.settleForm.amount') }}</label>
        <div class="flex gap-2">
          <input id="agent-settle-amount" v-model.number="form.amount" type="number" class="input" step="any" required />
          <button
            v-if="form.kind !== 'adjust'"
            type="button"
            class="btn btn-secondary shrink-0"
            :disabled="agent.balance.available <= 0"
            @click="form.amount = agent.balance.available"
          >
            {{ t('common.all') }}
          </button>
        </div>
      </div>
      <div>
        <label for="agent-settle-note" class="input-label">{{ t('agent.ledger.note') }}</label>
        <input id="agent-settle-note" v-model="form.note" type="text" class="input" maxlength="500" :required="form.kind === 'adjust'" />
        <p class="input-hint">{{ t('admin.agents.settleForm.noteHint') }}</p>
      </div>
    </form>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button type="submit" form="agent-settle-form" class="btn btn-primary" :disabled="saving || !form.amount">
          {{ saving ? t('common.saving') : t('admin.agents.settleForm.submit') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import agentsAPI, { type AddAgentLedgerRequest, type AgentAdminSummary } from '@/api/admin/agents'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { formatCurrency } from '@/utils/format'

const props = defineProps<{ agent: AgentAdminSummary }>()
const emit = defineEmits<{ close: []; saved: [] }>()

const { t } = useI18n()
const appStore = useAppStore()

const kinds: AddAgentLedgerRequest['kind'][] = ['payout_balance', 'payout_offline', 'adjust']
const form = reactive<{ kind: AddAgentLedgerRequest['kind']; amount: number | null; note: string }>({
  kind: 'payout_balance',
  amount: null,
  note: '',
})
const saving = ref(false)

// 每次打开对话框只生成一次：请求超时后重试不会重复结算
const requestId = globalThis.crypto?.randomUUID?.() ?? `${Date.now()}-${Math.random().toString(36).slice(2)}`

async function submit(): Promise<void> {
  if (!form.amount) return
  saving.value = true
  try {
    await agentsAPI.addLedgerEntry(props.agent.user_id, {
      kind: form.kind,
      amount: form.amount,
      note: form.note,
      request_id: requestId,
    })
    appStore.showSuccess(t('admin.agents.saved'))
    emit('saved')
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('admin.agents.saveFailed')))
  } finally {
    saving.value = false
  }
}
</script>
