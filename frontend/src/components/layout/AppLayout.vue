<template>
  <div class="app-canvas min-h-screen">
    <!-- 全局背景：发丝级动态线条（颜色随 .dark 主题切换，reduced-motion 时静止） -->
    <AmbientLines />

    <!-- Sidebar -->
    <AppSidebar />

    <!-- Main Content Area (Floating Inset Canvas on lg+) -->
    <div
      class="relative min-h-screen transition-all duration-300 lg:py-2.5 lg:pr-2.5"
      :class="[sidebarCollapsed ? 'lg:ml-[72px]' : 'lg:ml-64']"
    >
      <div class="app-floating-canvas relative z-10 flex min-h-screen flex-col lg:min-h-[calc(100vh-1.25rem)]">
        <!-- Header -->
        <AppHeader />

        <!-- Main Content -->
        <main class="relative z-10 flex-1 p-4 md:p-6 lg:p-7">
          <slot />
        </main>
      </div>
    </div>

    <!-- Hidden Whale Challenge (Wave 3) -->
    <HiddenWhaleChallenge />
  </div>
</template>

<script setup lang="ts">
import '@/styles/onboarding.css'
import { computed, onMounted } from 'vue'
import { useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import { useOnboardingTour } from '@/composables/useOnboardingTour'
import { useOnboardingStore } from '@/stores/onboarding'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'
import AmbientLines from '@/components/common/AmbientLines.vue'
import HiddenWhaleChallenge from '@/features/activity-campaigns/HiddenWhaleChallenge.vue'

const appStore = useAppStore()
const authStore = useAuthStore()
const sidebarCollapsed = computed(() => appStore.sidebarCollapsed)
const isAdmin = computed(() => authStore.user?.role === 'admin')

const { replayTour } = useOnboardingTour({
  storageKey: isAdmin.value ? 'admin_guide' : 'user_guide',
  autoStart: !(authStore.isEnterprise && !isAdmin.value)
})

const onboardingStore = useOnboardingStore()

onMounted(() => {
  onboardingStore.setReplayCallback(replayTour)
})

defineExpose({ replayTour })
</script>
