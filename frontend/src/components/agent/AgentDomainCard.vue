<template>
  <div class="card space-y-6 p-6">
    <div v-if="loading" class="flex justify-center py-8"><LoadingSpinner /></div>
    <template v-else-if="binding">
      <div>
        <p class="text-sm text-gray-500 dark:text-dark-400">{{ t('agent.domain.current') }}</p>
        <p class="mt-1 text-lg font-semibold text-gray-900 dark:text-white">{{ binding.domain || t('agent.domain.none') }}</p>
        <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ t('agent.domain.description') }}</p>
      </div>

      <form v-if="!binding.pending_domain" class="space-y-2" @submit.prevent="request(draft)">
        <label for="agent-domain" class="input-label">{{ t(binding.domain ? 'agent.domain.change' : 'agent.domain.add') }}</label>
        <div class="flex flex-wrap gap-2">
          <input
            id="agent-domain"
            v-model.trim="draft"
            class="input w-full sm:w-80"
            placeholder="api.example.com"
            autocapitalize="off"
            autocomplete="off"
            spellcheck="false"
            required
            :disabled="disabled || busy"
          />
          <button type="submit" class="btn btn-primary" :disabled="disabled || busy">{{ t('agent.domain.next') }}</button>
        </div>
      </form>

      <div v-if="records.length" class="space-y-3">
        <p class="text-sm text-gray-700 dark:text-gray-300">
          {{ binding.pending_domain ? t('agent.domain.pendingHint', { domain: binding.pending_domain }) : t('agent.domain.activeHint') }}
        </p>
        <p v-if="binding.pending_domain && binding.domain" class="text-sm text-amber-600 dark:text-amber-400">
          {{ t('agent.domain.replaceHint', { domain: binding.domain }) }}
        </p>
        <div v-for="record in records" :key="record.key" class="rounded-xl border border-gray-200 p-4 dark:border-dark-700" :data-testid="`agent-dns-${record.key}`">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <p class="text-sm font-medium text-gray-900 dark:text-white">{{ t(`agent.domain.records.${record.key}`) }}</p>
            <span v-if="record.ok !== null" class="badge" :class="record.ok ? 'badge-success' : 'badge-warning'">
              {{ t(`agent.domain.status.${record.key}.${record.ok ? 'ok' : 'missing'}`) }}
            </span>
          </div>
          <dl class="mt-3 grid gap-x-4 gap-y-2 text-sm sm:grid-cols-[6rem_minmax(0,1fr)]">
            <dt class="text-gray-500 dark:text-dark-400">{{ t('agent.domain.type') }}</dt>
            <dd class="text-gray-900 dark:text-white">{{ record.type }}</dd>
            <template v-for="field in record.fields" :key="field.key">
              <dt class="text-gray-500 dark:text-dark-400">{{ t(`agent.domain.${field.key}`) }}</dt>
              <dd class="flex min-w-0 items-center gap-2">
                <code class="min-w-0 break-all text-gray-900 dark:text-white">{{ field.value }}</code>
                <button
                  type="button"
                  class="btn btn-ghost btn-sm shrink-0"
                  :aria-label="`${t('common.copy')} ${field.value}`"
                  @click="copyToClipboard(field.value, t('common.copiedToClipboard'))"
                >
                  <Icon name="copy" size="sm" />
                </button>
              </dd>
            </template>
          </dl>
          <p v-if="record.note" class="mt-3 text-xs text-gray-500 dark:text-dark-400">{{ record.note }}</p>
        </div>

        <div class="flex flex-wrap gap-2">
          <button class="btn btn-primary" :disabled="disabled || busy" @click="check">
            {{ busy ? t('agent.domain.checking') : t(binding.pending_domain ? 'agent.domain.verify' : 'agent.domain.recheck') }}
          </button>
          <button v-if="binding.pending_domain" class="btn btn-secondary" :disabled="disabled || busy" @click="request('')">
            {{ t('agent.domain.cancel') }}
          </button>
        </div>
      </div>
      <p v-if="binding.domain" class="text-xs text-gray-500 dark:text-dark-400">{{ t('agent.domain.httpsHint') }}</p>
    </template>
    <EmptyState v-else :title="t('agent.loadFailed')" :action-text="t('common.refresh')" :action-icon="false" @action="load" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { checkDomain, getDomain, requestDomain, type AgentDomainBinding, type AgentDomainCheck } from '@/api/agent'
import EmptyState from '@/components/common/EmptyState.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'

defineProps<{ disabled: boolean }>()
/** 新域名生效后通知父组件刷新推广链接 */
const emit = defineEmits<{ activated: [] }>()

const { t } = useI18n()
const appStore = useAppStore()
const { copyToClipboard } = useClipboard()

const binding = ref<AgentDomainBinding | null>(null)
const lastCheck = ref<AgentDomainCheck | null>(null)
const draft = ref('')
const loading = ref(true)
const busy = ref(false)

const records = computed(() => {
  const b = binding.value
  const domain = b?.pending_domain || b?.domain
  if (!b || !domain) return []
  const result = lastCheck.value
  const pointing = {
    key: 'pointing',
    type: b.target_type || '-',
    ok: result ? result.pointed : null,
    fields: [
      { key: 'host', value: domain },
      { key: 'value', value: b.target },
    ].filter((field) => field.value),
    note: pointingNote(b, result),
  }
  if (!b.pending_domain) return [pointing]
  return [
    {
      key: 'ownership',
      type: 'TXT',
      ok: result ? result.txt_verified : null,
      fields: [
        { key: 'host', value: b.txt_name },
        { key: 'value', value: b.txt_value },
      ],
      note: t('agent.domain.ownershipNote'),
    },
    pointing,
  ]
})

function pointingNote(b: AgentDomainBinding, result: AgentDomainCheck | null): string {
  if (!b.target) return t('agent.domain.noTarget')
  if (!result || result.pointed) return ''
  return result.resolved_ips.length
    ? t('agent.domain.pointedElsewhere', { ips: result.resolved_ips.join(', ') })
    : t('agent.domain.notResolved')
}

async function run(action: () => Promise<void>): Promise<void> {
  busy.value = true
  try {
    await action()
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('agent.saveFailed')))
  } finally {
    busy.value = false
  }
}

const request = (domain: string) => run(async () => {
  binding.value = await requestDomain(domain)
  lastCheck.value = null
  draft.value = ''
})

const check = () => run(async () => {
  const wasPending = Boolean(binding.value?.pending_domain)
  const result = await checkDomain()
  binding.value = result
  lastCheck.value = result
  if (!wasPending) return
  if (result.txt_verified) {
    appStore.showSuccess(t('agent.domain.activated', { domain: result.domain }))
    emit('activated')
  } else {
    appStore.showError(t('agent.domain.txtMissing'))
  }
})

async function load(): Promise<void> {
  loading.value = true
  try {
    binding.value = await getDomain()
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('agent.loadFailed')))
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>
