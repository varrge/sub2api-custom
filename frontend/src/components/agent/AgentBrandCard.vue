<template>
  <div class="card p-6">
    <div v-if="loading" class="flex justify-center py-8"><LoadingSpinner /></div>
    <form v-else-if="form" @submit.prevent="save">
      <fieldset :disabled="disabled || saving" class="space-y-6">
        <p v-if="!domain" class="text-sm text-amber-600 dark:text-amber-400">{{ t('agent.brand.noDomain') }}</p>
        <div
          v-if="submission"
          role="status"
          class="rounded-xl p-4 text-sm"
          :class="
            submission.status === 'rejected'
              ? 'bg-red-50 text-red-700 dark:bg-red-900/20 dark:text-red-300'
              : 'bg-amber-50 text-amber-800 dark:bg-amber-900/20 dark:text-amber-300'
          "
        >
          <p class="font-medium">{{ t(`agent.brand.${submission.status}.title`) }}</p>
          <p v-if="submission.status === 'rejected'" class="mt-1 whitespace-pre-wrap break-words">
            {{ t('agent.brand.rejected.reason', { reason: submission.reject_reason }) }}
          </p>
          <p class="mt-1">{{ t(`agent.brand.${submission.status}.hint`) }}</p>
        </div>

        <div class="max-w-md">
          <Input id="agent-site-name" v-model="form.site_name" :label="t('agent.brand.siteName')" :hint="t('agent.brand.siteNameHint')" />
        </div>

        <div>
          <p class="input-label">{{ t('agent.brand.logo') }}</p>
          <ImageUpload v-model="form.site_logo" :hint="t('agent.brand.logoHint')" :max-size="100 * 1024" />
        </div>

        <div class="max-w-md space-y-4">
          <Input id="agent-contact-info" v-model="form.contact_info" :label="t('agent.brand.contactInfo')" :hint="t('agent.brand.contactInfoHint')" />
          <Input
            id="agent-doc-url"
            v-model="form.doc_url"
            :label="t('agent.brand.docUrl')"
            :hint="t('agent.brand.docUrlHint')"
            placeholder="https://docs.example.com"
          />
        </div>

        <div class="space-y-4 border-t border-gray-100 pt-6 dark:border-dark-700">
          <div>
            <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('agent.brand.announcement') }}</h3>
            <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ t('agent.brand.announcementHint') }}</p>
          </div>
          <Input id="agent-announcement-title" v-model="form.announcement_title" :label="t('agent.brand.announcementTitle')" />
          <TextArea
            id="agent-announcement-content"
            v-model="form.announcement_content"
            :label="t('agent.brand.announcementContent')"
            :hint="t('agent.brand.announcementContentHint')"
            :rows="6"
          />
        </div>

        <button type="submit" class="btn btn-primary">{{ t('agent.brand.submit') }}</button>
      </fieldset>
    </form>
    <EmptyState v-else :title="t('agent.loadFailed')" :action-text="t('common.refresh')" :action-icon="false" @action="load" />
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getBrand, setBrand, type AgentBrand, type AgentBrandState, type AgentBrandSubmission } from '@/api/agent'
import EmptyState from '@/components/common/EmptyState.vue'
import ImageUpload from '@/components/common/ImageUpload.vue'
import Input from '@/components/common/Input.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import TextArea from '@/components/common/TextArea.vue'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'

defineProps<{ domain: string; disabled: boolean }>()

const { t } = useI18n()
const appStore = useAppStore()

const form = ref<AgentBrand | null>(null)
const submission = ref<AgentBrandSubmission | null>(null)
const loading = ref(true)
const saving = ref(false)

/** 有未生效的提交时接着改那一份，否则从已生效的内容改起 */
function show(state: AgentBrandState): void {
  submission.value = state.submission
  form.value = { ...(state.submission?.brand ?? state.live) }
}

async function load(): Promise<void> {
  loading.value = true
  try {
    show(await getBrand())
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('agent.loadFailed')))
  } finally {
    loading.value = false
  }
}

async function save(): Promise<void> {
  if (!form.value) return
  saving.value = true
  try {
    show(await setBrand(form.value))
    appStore.showSuccess(t(submission.value ? 'agent.brand.submitted' : 'agent.brand.saved'))
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('agent.saveFailed')))
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>
