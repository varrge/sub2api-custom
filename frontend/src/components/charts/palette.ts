import { onMounted, onUnmounted, ref } from 'vue'

// Obsidian & Mist cool ice-indigo leads; balanced secondary hues keep adjacent series clear.
export const chartPalette = [
  '#6e8efb', '#38bdf8', '#34d399', '#a78bfa', '#60a5fa', '#2dd4bf',
  '#93c5fd', '#6ee7b7', '#c4b5fd', '#818cf8', '#5eead4', '#94a3b8',
]

export function useChartDarkMode() {
  const isDark = ref(document.documentElement.classList.contains('dark'))
  let observer: MutationObserver | undefined
  onMounted(() => {
    observer = new MutationObserver(() => {
      isDark.value = document.documentElement.classList.contains('dark')
    })
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
  })
  onUnmounted(() => observer?.disconnect())
  return isDark
}
