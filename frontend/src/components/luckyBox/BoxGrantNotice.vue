<template>
  <BaseDialog :show="true" :title="t('luckyBox.giftTitle')" width="narrow" @close="$emit('close')">
    <ul class="divide-y divide-gray-200 dark:divide-dark-600" data-testid="grant-notice">
      <li v-for="gift in gifts" :key="gift.batchId" class="flex items-center gap-3 py-3">
        <span class="shrink-0 rounded-lg bg-emerald-50 p-3 text-emerald-600 dark:bg-emerald-900/30 dark:text-emerald-300">
          <Icon name="gift" size="lg" />
        </span>
        <div>
          <strong class="text-base">{{ t(`luckyBox.tier${gift.cardTier[0].toUpperCase() + gift.cardTier.slice(1)}`) }} × {{ gift.remaining }}</strong>
          <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">{{ t('luckyBox.timedDeadline', { time: formatBeijingDateTime(gift.expiresAt) }) }}</p>
        </div>
      </li>
    </ul>
    <template #footer>
      <button type="button" class="btn btn-secondary" data-testid="grant-later" @click="$emit('close')">{{ t('luckyBox.later') }}</button>
      <button type="button" class="btn btn-primary" data-testid="grant-open" @click="$emit('open')">
        <Icon name="cube" size="sm" />{{ t('luckyBox.goOpen') }}
      </button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { BoxTimedGrant } from '@/api/luckyBox'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatBeijingDateTime } from '@/utils/beijingDateTime'

defineProps<{ gifts: BoxTimedGrant[] }>()
defineEmits<{ close: []; open: [] }>()
const { t } = useI18n()
</script>
