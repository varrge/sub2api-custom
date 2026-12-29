<template>
  <form class="flex flex-wrap items-center gap-2" @submit.prevent="emit('save', draft)">
    <input
      v-model.number="draft"
      type="number"
      class="input w-28"
      :min="min"
      :max="max"
      step="0.01"
      required
      :disabled="disabled"
      :aria-label="label"
    />
    <button type="submit" class="btn btn-secondary btn-sm" :disabled="disabled">{{ t('common.save') }}</button>
    <template v-if="overridden !== null">
      <button v-if="overridden" type="button" class="btn btn-ghost btn-sm" :disabled="disabled" @click="reset">
        {{ t('agent.useDefault') }}
      </button>
      <span v-else class="text-xs text-gray-500 dark:text-dark-400">{{ t('agent.followingDefault') }}</span>
    </template>
  </form>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

const props = withDefaults(
  defineProps<{
    value: number
    label: string
    min: number
    max: number
    disabled?: boolean
    /** 分组是否单独设置过；null 表示这里编辑的就是默认值，不显示"恢复默认" */
    overridden?: boolean | null
  }>(),
  { overridden: null },
)
/** 保存新值；null 表示恢复默认 */
const emit = defineEmits<{ save: [value: number | null] }>()

const { t } = useI18n()
const draft = ref(props.value)
watch(() => props.value, (value) => { draft.value = value })

function reset(): void {
  draft.value = props.value
  emit('save', null)
}
</script>
