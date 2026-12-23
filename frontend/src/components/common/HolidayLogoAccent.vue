<template>
  <!-- 圣诞模式：Logo 角落迷你圣诞帽 -->
  <svg
    v-if="theme === 'christmas'"
    class="holiday-logo-accent holiday-santa-hat"
    :class="`holiday-logo-accent-${size}`"
    viewBox="0 0 32 26"
    fill="none"
    data-testid="holiday-logo-accent"
    data-theme="christmas"
    aria-hidden="true"
  >
    <path
      d="M5 18.5C6.5 9.2 14.2 3.4 23.4 4.2C25.3 4.4 26.8 6 26.4 7.8C25.9 9.8 24.4 10.6 23.2 11.4C24.5 14 25.1 16.4 25.2 18.5H5Z"
      fill="url(#santaHatRed)"
    />
    <rect x="3" y="17.2" width="23.4" height="5.2" rx="2.6" fill="#fffdf9" stroke="rgba(15, 23, 42, 0.08)" stroke-width="0.6" />
    <circle cx="27.2" cy="8.4" r="3.1" fill="#fffdf9" stroke="rgba(15, 23, 42, 0.08)" stroke-width="0.6" />
    <defs>
      <linearGradient id="santaHatRed" x1="6" y1="5" x2="25" y2="19" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#e03946" />
        <stop offset="100%" stop-color="#9e1c26" />
      </linearGradient>
    </defs>
  </svg>

  <!-- 元旦模式：Logo 角落鎏金星芒微章 -->
  <svg
    v-else-if="theme === 'new_year'"
    class="holiday-logo-accent holiday-ny-star holiday-animated"
    :class="`holiday-logo-accent-${size}`"
    viewBox="0 0 24 24"
    fill="none"
    data-testid="holiday-logo-accent"
    data-theme="new_year"
    aria-hidden="true"
  >
    <circle cx="12" cy="12" r="9.5" fill="url(#nySealBg)" stroke="#f8d478" stroke-width="1.2" />
    <path
      d="M12 4.8L13.6 10.4L19.2 12L13.6 13.6L12 19.2L10.4 13.6L4.8 12L10.4 10.4L12 4.8Z"
      fill="#fff5d6"
    />
    <defs>
      <linearGradient id="nySealBg" x1="4" y1="3" x2="20" y2="21" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#e84534" />
        <stop offset="100%" stop-color="#b51c24" />
      </linearGradient>
    </defs>
  </svg>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useAppStore } from '@/stores'

withDefaults(defineProps<{ size?: 'sm' | 'md' | 'lg' }>(), {
  size: 'sm'
})

const appStore = useAppStore()
const theme = computed(() => appStore.effectiveHolidayTheme ?? 'default')
</script>

<style scoped>
.holiday-logo-accent {
  position: absolute;
  pointer-events: none;
  z-index: 4;
}

.holiday-santa-hat {
  transform: rotate(-16deg);
  filter: drop-shadow(0 2px 3px rgba(0, 0, 0, 0.22));
}

.holiday-santa-hat.holiday-logo-accent-sm {
  width: 22px;
  height: 18px;
  top: -10px;
  left: -6px;
}

.holiday-santa-hat.holiday-logo-accent-md {
  width: 28px;
  height: 22px;
  top: -12px;
  left: -7px;
}

.holiday-santa-hat.holiday-logo-accent-lg {
  width: 38px;
  height: 30px;
  top: -16px;
  left: -8px;
}

.holiday-ny-star {
  filter: drop-shadow(0 2px 4px rgba(184, 32, 36, 0.3));
  animation: holiday-star-pulse 3.6s ease-in-out infinite;
}

.holiday-ny-star.holiday-logo-accent-sm {
  width: 15px;
  height: 15px;
  top: -5px;
  right: -5px;
}

.holiday-ny-star.holiday-logo-accent-md {
  width: 18px;
  height: 18px;
  top: -6px;
  right: -6px;
}

.holiday-ny-star.holiday-logo-accent-lg {
  width: 22px;
  height: 22px;
  top: -7px;
  right: -7px;
}
</style>
