<template>
  <BaseDialog show :title="t('admin.agents.brandReview.title')" width="extra-wide" @close="emit('close')">
    <p class="mb-4 text-sm text-gray-500 dark:text-dark-400">{{ t('admin.agents.brandReview.hint') }}</p>
    <div class="space-y-6">
      <section
        v-for="review in reviews"
        :key="review.id"
        :aria-label="review.email"
        class="rounded-xl border border-gray-100 p-4 dark:border-dark-700"
      >
        <p class="font-medium text-gray-900 dark:text-white">{{ review.email || `#${review.agent_id}` }}</p>
        <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
          {{ review.domain || t('admin.agents.brandReview.noDomain') }} ·
          {{ t('admin.agents.brandReview.submittedAt', { time: formatDateTime(review.submitted_at) }) }}
        </p>

        <table class="mt-3 w-full table-fixed text-left text-sm">
          <thead class="text-xs text-gray-500 dark:text-dark-400">
            <tr>
              <th class="w-28 py-2 pr-3 font-medium">{{ t('admin.agents.brandReview.field') }}</th>
              <th class="py-2 pr-3 font-medium">{{ t('admin.agents.brandReview.current') }}</th>
              <th class="py-2 font-medium">{{ t('admin.agents.brandReview.proposed') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
            <tr v-for="field in changedFields(review)" :key="field.key" class="align-top text-gray-900 dark:text-gray-100">
              <th class="py-2 pr-3 font-normal text-gray-500 dark:text-dark-400">{{ t(field.label) }}</th>
              <td v-for="side in sides" :key="side" class="py-2 pr-3">
                <span v-if="!review[side][field.key]" class="text-gray-400 dark:text-dark-500">{{ t('admin.agents.brandReview.empty') }}</span>
                <img
                  v-else-if="field.key === 'site_logo'"
                  :src="review[side].site_logo"
                  :alt="t(field.label)"
                  class="h-16 w-16 rounded-lg bg-gray-50 object-contain dark:bg-dark-800"
                />
                <!-- 公告按原文显示，藏在链接文字下面的真实地址才看得到 -->
                <div v-else class="max-h-60 overflow-y-auto whitespace-pre-wrap break-words">{{ review[side][field.key] }}</div>
              </td>
            </tr>
          </tbody>
        </table>

        <form v-if="rejectingId === review.id" class="mt-4 space-y-3" @submit.prevent="reject(review)">
          <TextArea
            :id="`agent-reject-reason-${review.id}`"
            v-model="reason"
            :label="t('admin.agents.brandReview.rejectReason')"
            :rows="2"
            required
          />
          <div class="flex justify-end gap-3">
            <button type="button" class="btn btn-secondary btn-sm" :disabled="saving" @click="rejectingId = null">{{ t('common.cancel') }}</button>
            <button type="submit" class="btn btn-danger btn-sm" :disabled="saving || !reason.trim()">
              {{ t('admin.agents.brandReview.confirmReject') }}
            </button>
          </div>
        </form>
        <div v-else class="mt-4 flex justify-end gap-3">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="saving" @click="startReject(review)">
            {{ t('admin.agents.brandReview.reject') }}
          </button>
          <button type="button" class="btn btn-primary btn-sm" :disabled="saving" @click="approve(review)">
            {{ t('admin.agents.brandReview.approve') }}
          </button>
        </div>
      </section>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import agentsAPI, { type AgentBrandReview } from '@/api/admin/agents'
import type { AgentBrand } from '@/api/agent'
import BaseDialog from '@/components/common/BaseDialog.vue'
import TextArea from '@/components/common/TextArea.vue'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { formatDateTime } from '@/utils/format'

defineProps<{ reviews: AgentBrandReview[] }>()
const emit = defineEmits<{ close: []; reviewed: [] }>()

const { t } = useI18n()
const appStore = useAppStore()

const saving = ref(false)
const rejectingId = ref<number | null>(null)
const reason = ref('')

const sides = ['live', 'brand'] as const
const fields: { key: keyof AgentBrand; label: string }[] = [
  { key: 'site_name', label: 'agent.brand.siteName' },
  { key: 'site_logo', label: 'agent.brand.logo' },
  { key: 'contact_info', label: 'agent.brand.contactInfo' },
  { key: 'doc_url', label: 'agent.brand.docUrl' },
  { key: 'announcement_title', label: 'agent.brand.announcementTitle' },
  { key: 'announcement_content', label: 'agent.brand.announcementContent' },
]

function changedFields(review: AgentBrandReview) {
  return fields.filter(({ key }) => review.live[key] !== review.brand[key])
}

function startReject(review: AgentBrandReview): void {
  rejectingId.value = review.id
  reason.value = ''
}

async function submit(action: () => Promise<void>, message: string): Promise<void> {
  saving.value = true
  try {
    await action()
    rejectingId.value = null
    appStore.showSuccess(t(message))
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'agent.errors', t('admin.agents.saveFailed')))
  } finally {
    saving.value = false
  }
  // 失败也刷新：最常见的失败是代理刚刚又提交了一版
  emit('reviewed')
}

const approve = (review: AgentBrandReview) => submit(() => agentsAPI.approveBrand(review.id), 'admin.agents.brandReview.approved')
const reject = (review: AgentBrandReview) =>
  submit(() => agentsAPI.rejectBrand(review.id, reason.value), 'admin.agents.brandReview.rejected')
</script>
