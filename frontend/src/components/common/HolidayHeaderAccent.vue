<template>
  <!-- 圣诞模式：顶部柔光暖色小彩灯串 -->
  <div
    v-if="theme === 'christmas'"
    class="holiday-header-garland holiday-animated"
    data-testid="holiday-header-accent"
    data-theme="christmas"
    aria-hidden="true"
  >
    <svg viewBox="0 0 1200 22" preserveAspectRatio="none" class="holiday-garland-svg">
      <path
        d="M0 3 Q 150 15 300 5 T 600 6 T 900 5 T 1200 4"
        fill="none"
        class="holiday-garland-wire"
        stroke-width="1"
      />
      <g v-for="bulb in christmasBulbs" :key="bulb.x">
        <circle
          :cx="bulb.x"
          :cy="bulb.y"
          r="5.5"
          :fill="bulb.glow"
          class="holiday-bulb-glow"
          :style="{ animationDelay: bulb.delay }"
        />
        <circle
          :cx="bulb.x"
          :cy="bulb.y"
          r="2.2"
          :fill="bulb.core"
          class="holiday-bulb-core"
          :style="{ animationDelay: bulb.delay }"
        />
      </g>
    </svg>
  </div>

  <!-- 元旦模式：顶部星辉流光 + 两侧精致迷你灯笼挂饰 -->
  <div
    v-else-if="theme === 'new_year'"
    class="holiday-header-newyear holiday-animated"
    data-testid="holiday-header-accent"
    data-theme="new_year"
    aria-hidden="true"
  >
    <svg class="holiday-lantern holiday-lantern-left" viewBox="0 0 28 38" fill="none">
      <line x1="14" y1="0" x2="14" y2="7" stroke="#d49a2a" stroke-width="1.3" />
      <rect x="9.5" y="6.5" width="9" height="2.4" rx="1.2" fill="#e6b042" />
      <ellipse cx="14" cy="17" rx="8.5" ry="8.5" fill="url(#nyLanternGrad)" />
      <ellipse cx="14" cy="17" rx="4.2" ry="8.3" stroke="#f7cf72" stroke-opacity="0.55" stroke-width="0.9" />
      <rect x="10" y="25" width="8" height="2.2" rx="1.1" fill="#e6b042" />
      <line x1="14" y1="27.2" x2="14" y2="35" stroke="#e6b042" stroke-width="1.4" stroke-linecap="round" />
      <line x1="12" y1="27.6" x2="11.2" y2="33.5" stroke="#d93829" stroke-width="1.1" stroke-linecap="round" />
      <line x1="16" y1="27.6" x2="16.8" y2="33.5" stroke="#d93829" stroke-width="1.1" stroke-linecap="round" />
      <defs>
        <radialGradient id="nyLanternGrad" cx="40%" cy="35%" r="65%">
          <stop offset="0%" stop-color="#ff6b4a" />
          <stop offset="55%" stop-color="#d62828" />
          <stop offset="100%" stop-color="#9b161c" />
        </radialGradient>
      </defs>
    </svg>
    <svg class="holiday-lantern holiday-lantern-right" viewBox="0 0 28 38" fill="none">
      <line x1="14" y1="0" x2="14" y2="7" stroke="#d49a2a" stroke-width="1.3" />
      <rect x="9.5" y="6.5" width="9" height="2.4" rx="1.2" fill="#e6b042" />
      <ellipse cx="14" cy="17" rx="8.5" ry="8.5" fill="url(#nyLanternGradRight)" />
      <ellipse cx="14" cy="17" rx="4.2" ry="8.3" stroke="#f7cf72" stroke-opacity="0.55" stroke-width="0.9" />
      <rect x="10" y="25" width="8" height="2.2" rx="1.1" fill="#e6b042" />
      <line x1="14" y1="27.2" x2="14" y2="35" stroke="#e6b042" stroke-width="1.4" stroke-linecap="round" />
      <line x1="12" y1="27.6" x2="11.2" y2="33.5" stroke="#d93829" stroke-width="1.1" stroke-linecap="round" />
      <line x1="16" y1="27.6" x2="16.8" y2="33.5" stroke="#d93829" stroke-width="1.1" stroke-linecap="round" />
      <defs>
        <radialGradient id="nyLanternGradRight" cx="40%" cy="35%" r="65%">
          <stop offset="0%" stop-color="#ff6b4a" />
          <stop offset="55%" stop-color="#d62828" />
          <stop offset="100%" stop-color="#9b161c" />
        </radialGradient>
      </defs>
    </svg>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useAppStore } from '@/stores'

const appStore = useAppStore()
const theme = computed(() => appStore.effectiveHolidayTheme ?? 'default')

const christmasBulbs = [
  { x: 64, y: 7.5, core: '#f6c366', glow: 'rgba(246, 195, 102, 0.32)', delay: '0s' },
  { x: 162, y: 10.5, core: '#dc3d48', glow: 'rgba(220, 61, 72, 0.28)', delay: '0.7s' },
  { x: 266, y: 6.5, core: '#2e9e6d', glow: 'rgba(46, 158, 109, 0.28)', delay: '1.4s' },
  { x: 374, y: 5.5, core: '#f6c366', glow: 'rgba(246, 195, 102, 0.34)', delay: '2.1s' },
  { x: 482, y: 8.5, core: '#dc3d48', glow: 'rgba(220, 61, 72, 0.28)', delay: '0.4s' },
  { x: 592, y: 6.5, core: '#f6c366', glow: 'rgba(246, 195, 102, 0.34)', delay: '1.1s' },
  { x: 702, y: 8.5, core: '#2e9e6d', glow: 'rgba(46, 158, 109, 0.28)', delay: '1.8s' },
  { x: 812, y: 6, core: '#dc3d48', glow: 'rgba(220, 61, 72, 0.28)', delay: '2.5s' },
  { x: 922, y: 6.5, core: '#f6c366', glow: 'rgba(246, 195, 102, 0.34)', delay: '0.9s' },
  { x: 1030, y: 9, core: '#2e9e6d', glow: 'rgba(46, 158, 109, 0.28)', delay: '1.6s' },
  { x: 1136, y: 6, core: '#dc3d48', glow: 'rgba(220, 61, 72, 0.28)', delay: '2.3s' }
]
</script>

<style scoped>
.holiday-header-garland {
  position: absolute;
  inset-inline: 0;
  top: 0;
  height: 20px;
  pointer-events: none;
  overflow: hidden;
  border-top-left-radius: inherit;
  border-top-right-radius: inherit;
  z-index: 1;
}

.holiday-garland-svg {
  width: 100%;
  height: 20px;
  display: block;
}

.holiday-garland-wire {
  stroke: rgba(24, 92, 64, 0.3);
}

:global(.dark) .holiday-garland-wire {
  stroke: rgba(240, 196, 120, 0.24);
}

.holiday-bulb-glow,
.holiday-bulb-core {
  transform-box: fill-box;
  transform-origin: center;
  animation: holiday-twinkle 3.6s ease-in-out infinite;
}

.holiday-header-newyear {
  position: absolute;
  inset-inline: 0;
  top: 0;
  height: 0;
  pointer-events: none;
  z-index: 2;
  display: none;
}

@media (min-width: 1024px) {
  .holiday-header-newyear {
    display: block;
  }
}

.holiday-lantern {
  position: absolute;
  top: 1px;
  width: 22px;
  height: 30px;
  transform-origin: top center;
  opacity: 0.88;
  filter: drop-shadow(0 2px 5px rgba(180, 32, 32, 0.22));
  animation: holiday-lantern-sway 5.2s ease-in-out infinite;
}

.holiday-lantern-left {
  left: 6px;
}

.holiday-lantern-right {
  right: 6px;
  animation-delay: -2.4s;
}
</style>
