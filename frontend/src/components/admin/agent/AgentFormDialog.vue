<template>
  <BaseDialog show :title="agent ? t('admin.agents.editTitle') : t('admin.agents.create')" @close="emit('close')">
    <form id="agent-form" class="space-y-4" @submit.prevent="submit">
      <div v-if="agent" class="text-sm text-gray-700 dark:text-gray-300">{{ agent.email }}</div>
      <template v-else>
        <div>
          <label for="agent-user" class="input-label">{{ t('admin.agents.form.user') }}</label>
          <input
            id="agent-user"
            v-model="keyword"
            type="text"
            class="input"
            autocomplete="off"
            :placeholder="t('admin.agents.form.userPlaceholder')"
            @input="searchUsers"
          />
          <ul v-if="users.length > 0" class="mt-2 max-h-48 overflow-y-auto rounded-xl border border-gray-200 dark:border-dark-700">
            <li v-for="user in users" :key="user.id">
              <button
                type="button"
                class="w-full px-4 py-2 text-left text-sm text-gray-700 hover:bg-gray-50 dark:text-gray-300 dark:hover:bg-dark-700"
                @click="selectUser(user)"
              >
                {{ user.email }} <span class="text-xs text-gray-500 dark:text-dark-400">#{{ user.id }} {{ user.username }}</span>
              </button>
            </li>
          </ul>
        </div>
        <div>
          <label for="agent-cost-rate" class="input-label">{{ t('admin.agents.form.costRate') }}</label>
          <input id="agent-cost-rate" v-model.number="form.costPercent" type="number" class="input" min="0.01" max="100" step="0.01" required />
          <p class="input-hint">{{ t('admin.agents.form.costRateHint') }}</p>
        </div>
      </template>
      <div>
        <label for="agent-domain" class="input-label">{{ t('admin.agents.form.domain') }}</label>
        <input id="agent-domain" v-model="form.domain" type="text" class="input" placeholder="agent.example.com" />
        <p class="input-hint">{{ t('admin.agents.form.domainHint') }}</p>
      </div>
      <div>
        <label for="agent-freeze" class="input-label">{{ t('admin.agents.form.freezeDays') }}</label>
        <input id="agent-freeze" v-model.number="form.freezeDays" type="number" class="input" min="0" max="365" step="1" required />
        <p class="input-hint">{{ t('admin.agents.form.freezeDaysHint') }}</p>
      </div>
    </form>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button type="submit" form="agent-form" class="btn btn-primary" :disabled="saving || (!agent && !selectedUser)">
          {{ saving ? t('common.saving') : t('common.save') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { onBeforeUnmount, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { lookupUsers, type SimpleUser } from '@/api/admin/affiliates'
import agentsAPI, { type AgentAdminSummary } from '@/api/admin/agents'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'

const props = defineProps<{ agent: AgentAdminSummary | null }>()
const emit = defineEmits<{ close: []; saved: [] }>()

const { t } = useI18n()
const appStore = useAppStore()

const keyword = ref('')
const users = ref<SimpleUser[]>([])
const selectedUser = ref<SimpleUser | null>(null)
const saving = ref(false)
const form = reactive({
  costPercent: 80,
  domain: props.agent?.domain ?? '',
  freezeDays: props.agent?.freeze_days ?? 7,
})

let searchTimer: ReturnType<typeof setTimeout> | undefined
onBeforeUnmount(() => clearTimeout(searchTimer))

function searchUsers(): void {
  selectedUser.value = null
  clearTimeout(searchTimer)
  const q = keyword.value.trim()
  if (!q) {
    users.value = []
    return
  }
  searchTimer = setTimeout(async () => {
    try {
      const result = await lookupUsers(q)
      // 输入已经变化时丢弃过期结果
      if (q === keyword.value.trim() && !selectedUser.value) users.value = result
    } catch (error) {
      appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('agent.loadFailed')))
    }
  }, 300)
}

function selectUser(user: SimpleUser): void {
  selectedUser.value = user
  keyword.value = user.email
  users.value = []
}

async function submit(): Promise<void> {
  const common = { domain: form.domain.trim(), freeze_days: form.freezeDays }
  saving.value = true
  try {
    if (props.agent) {
      await agentsAPI.update(props.agent.user_id, common)
    } else if (selectedUser.value) {
      await agentsAPI.create({ ...common, user_id: selectedUser.value.id, cost_rate: form.costPercent / 100 })
    }
    appStore.showSuccess(t('admin.agents.saved'))
    emit('saved')
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('admin.agents.saveFailed')))
  } finally {
    saving.value = false
  }
}
</script>
