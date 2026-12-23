<template>
  <button
    v-if="activeTheme !== 'default'"
    type="button"
    :class="buttonClass"
    :title="toggleLabel"
    :aria-label="toggleLabel"
    :aria-pressed="!isMuted"
    data-testid="holiday-effects-toggle"
    @click="appStore.toggleHolidayEffectsMuted()"
  >
    <!-- 圣诞模式：雪花图标 -->
    <svg
      v-if="activeTheme === 'christmas'"
      class="h-[18px] w-[18px]"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.7"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M12 2.5v19M3.8 7.25l16.4 9.5M20.2 7.25l-16.4 9.5" />
      <path d="M9.5 5l2.5 2 2.5-2M9.5 19l2.5-2 2.5 2" />
      <path d="M5 10.6l2.6-.7-.6-2.6M19 13.4l-2.6.7.6 2.6" />
      <path d="M19 10.6l-2.6-.7.6-2.6M5 13.4l2.6.7-.6 2.6" />
      <line v-if="isMuted" x1="3.5" y1="3.5" x2="20.5" y2="20.5" stroke-width="2" />
    </svg>

    <!-- 元旦模式：烟花星芒图标 -->
    <svg
      v-else
      class="h-[18px] w-[18px]"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.7"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M12 3l1.7 5.3L19 10l-5.3 1.7L12 17l-1.7-5.3L5 10l5.3-1.7L12 3z" />
      <path d="M18.5 15.5l.7 2.1 2.1.7-2.1.7-.7 2.1-.7-2.1-2.1-.7 2.1-.7.7-2.1z" />
      <line v-if="isMuted" x1="3.5" y1="3.5" x2="20.5" y2="20.5" stroke-width="2" />
    </svg>
  </button>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores'

const props = withDefaults(
  defineProps<{
    variant?: 'header' | 'landing' | 'compact' | 'auth'
  }>(),
  {
    variant: 'header'
  }
)

const { t } = useI18n()
const appStore = useAppStore()

const activeTheme = computed(() => appStore.effectiveHolidayTheme ?? 'default')
const isMuted = computed(() => Boolean(appStore.holidayEffectsMuted))

const toggleLabel = computed(() =>
  isMuted.value ? t('common.holidayEffects.enable') : t('common.holidayEffects.disable')
)

const buttonClass = computed(() => {
  const stateClass = isMuted.value
    ? 'holiday-effect-toggle-muted'
    : 'holiday-effect-toggle-active'
  if (props.variant === 'landing') {
    return ['holiday-effect-toggle', 'holiday-landing-toggle', stateClass]
  }
  if (props.variant === 'compact') {
    return [
      'holiday-effect-toggle',
      'flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800',
      stateClass
    ]
  }
  if (props.variant === 'auth') {
    return [
      'holiday-effect-toggle',
      'holiday-auth-toggle',
      'inline-flex h-9 w-9 items-center justify-center rounded-full border backdrop-blur-md transition-colors',
      stateClass
    ]
  }
  return ['holiday-effect-toggle', 'btn-ghost btn-icon shrink-0', stateClass]
})
</script>

<style scoped>
.holiday-landing-toggle {
  display: grid;
  place-items: center;
  min-width: 38px;
  min-height: 38px;
  border-radius: 50%;
  transition: background 0.15s, color 0.15s, opacity 0.15s;
}

.holiday-landing-toggle:hover {
  background: var(--soft, rgba(0, 0, 0, 0.05));
}

.holiday-auth-toggle {
  background: var(--surface-header, rgba(255, 255, 255, 0.8));
  border-color: var(--surface-border, rgba(15, 23, 42, 0.1));
}

.holiday-auth-toggle:hover {
  border-color: var(--accent-focus-border, rgba(180, 35, 44, 0.25));
}
</style>
