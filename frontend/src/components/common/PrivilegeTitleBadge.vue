<template>
  <span
    v-if="title"
    data-testid="user-privilege-title"
    class="inline-flex max-w-full items-center gap-1 rounded-full border px-2 py-0.5 text-xs font-semibold"
    :title="title"
  >
    <svg class="h-3 w-3 flex-shrink-0" viewBox="0 0 16 16" fill="none" aria-hidden="true">
      <path d="M8 1.5 9.9 6.1 14.5 8 9.9 9.9 8 14.5 6.1 9.9 1.5 8 6.1 6.1 8 1.5Z" fill="currentColor" opacity="0.9" />
    </svg>
    <span class="truncate">{{ title }}</span>
  </span>
</template>

<script setup lang="ts">
import { useUserPrivilegeTitle } from '@/composables/useUserPrivilegeTitle'

const title = useUserPrivilegeTitle()
</script>

<style scoped>
span[data-testid='user-privilege-title'] {
  border-color: rgba(59, 91, 219, 0.22);
  background: rgba(59, 91, 219, 0.07);
  color: #3b5bdb;
  box-shadow: 0 1px 4px rgba(15, 23, 42, 0.04);
}

.dark span[data-testid='user-privilege-title'] {
  border-color: rgba(141, 168, 255, 0.25);
  background: rgba(141, 168, 255, 0.11);
  color: #8da8ff;
}
</style>
