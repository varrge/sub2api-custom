<template>
  <BaseDialog show :title="t('admin.agents.domainTarget.title')" @close="emit('close')">
    <form id="agent-domain-target" class="space-y-2" @submit.prevent="save">
      <label for="agent-domain-target-input" class="input-label">{{ t('admin.agents.domainTarget.label') }}</label>
      <input id="agent-domain-target-input" v-model.trim="target" class="input" placeholder="203.0.113.10" autocomplete="off" :disabled="loading" />
      <p class="input-hint">{{ t('admin.agents.domainTarget.hint') }}</p>
    </form>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button type="submit" form="agent-domain-target" class="btn btn-primary" :disabled="loading || saving">{{ t('common.save') }}</button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import agentsAPI from '@/api/admin/agents'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'

const emit = defineEmits<{ close: [] }>()

const { t } = useI18n()
const appStore = useAppStore()
const target = ref('')
const loading = ref(true)
const saving = ref(false)

onMounted(async () => {
  try {
    target.value = await agentsAPI.getDomainTarget()
    loading.value = false
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('agent.loadFailed')))
  }
})

async function save(): Promise<void> {
  saving.value = true
  try {
    await agentsAPI.setDomainTarget(target.value)
    appStore.showSuccess(t('admin.agents.saved'))
    emit('close')
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('admin.agents.saveFailed')))
  } finally {
    saving.value = false
  }
}
</script>
