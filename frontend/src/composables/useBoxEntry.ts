import { ref, watch } from 'vue'
import { getBoxEntry, type BoxTimedGrant } from '@/api/luckyBox'

// Server time drives both edges, even if the device clock or time zone is wrong.
export function useBoxEntry(identity: () => string | null) {
  const visible = ref(false)
  const gifts = ref<BoxTimedGrant[]>([])
  let storageKey = ''
  let seen = new Set<string>()
  function dismiss() {
    if (!gifts.value.length) return
    for (const gift of gifts.value) seen.add(gift.batchId)
    gifts.value = []
    try {
      localStorage.setItem(storageKey, JSON.stringify([...seen].slice(-200)))
    } catch { /* The reminder can still be closed without persistent storage. */ }
  }
  watch(identity, (key, _, onCleanup) => {
    visible.value = false
    gifts.value = []
    if (!key) return
    storageKey = 'sub2api_box_notices:' + key
    try {
      seen = new Set(JSON.parse(localStorage.getItem(storageKey) ?? '[]'))
    } catch { seen = new Set() }
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout>
    let hideTimer: ReturnType<typeof setTimeout>
    let giftTimer: ReturnType<typeof setTimeout>

    const refresh = async () => {
      let delay = 5 * 60_000
      try {
        const entry = await getBoxEntry(controller.signal)
        if (controller.signal.aborted) return
        const now = Date.parse(entry.serverTime)
        gifts.value = (entry.grants ?? []).filter(g => g.remaining > 0 && !seen.has(g.batchId) && Date.parse(g.expiresAt) > now)
        clearTimeout(giftTimer)
        if (gifts.value.length) {
          const untilExpiry = Date.parse(gifts.value[0].expiresAt) - now
          delay = Math.min(delay, untilExpiry)
          if (untilExpiry <= 2_147_483_647) {
            giftTimer = setTimeout(() => { gifts.value = [] }, untilExpiry)
          }
        }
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
      clearTimeout(giftTimer)
    })
    void refresh()
  }, { immediate: true })
  return { visible, gifts, dismiss }
}
