import { ref, watch } from 'vue'
import { getBoxEntry } from '@/api/luckyBox'

// Server time drives both edges, even if the device clock or time zone is wrong.
export function useBoxEntry(identity: () => string | null) {
  const visible = ref(false)
  watch(identity, (key, _, onCleanup) => {
    visible.value = false
    if (!key) return
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout>
    let hideTimer: ReturnType<typeof setTimeout>

    const refresh = async () => {
      let delay = 5 * 60_000
      try {
        const entry = await getBoxEntry(controller.signal)
        if (controller.signal.aborted) return
        const now = Date.parse(entry.serverTime)
        const untilEnd = Date.parse(entry.endsAt ?? '') - now
        const untilChange = entry.visible ? untilEnd : Date.parse(entry.startsAt ?? '') - now
        if (untilChange > 0) delay = Math.min(delay, untilChange)
        visible.value = entry.visible && untilEnd > 0
        clearTimeout(hideTimer)
        // A slow or failed refresh must not keep a closed campaign visible.
        if (visible.value && untilEnd <= 2_147_483_647) {
          hideTimer = setTimeout(() => { visible.value = false }, untilEnd)
        }
      } catch {
        delay = 60_000
      }
      if (!controller.signal.aborted) timer = setTimeout(refresh, delay)
    }

    onCleanup(() => {
      controller.abort()
      clearTimeout(timer)
      clearTimeout(hideTimer)
    })
    void refresh()
  }, { immediate: true })
  return visible
}
