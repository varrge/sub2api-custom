<template>
  <canvas
    v-if="shouldRenderCanvas"
    ref="canvasRef"
    class="holiday-effects-canvas"
    data-testid="holiday-effects-canvas"
    :data-theme="activeTheme"
    aria-hidden="true"
  />
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useAppStore } from '@/stores'
import type { HolidayTheme } from '@/utils/holidayTheme'

interface SnowParticle {
  x: number
  y: number
  radius: number
  speedY: number
  drift: number
  phase: number
  alpha: number
  crystal: boolean
  rotation: number
  rotationSpeed: number
}

interface EmberParticle {
  x: number
  y: number
  size: number
  speedY: number
  drift: number
  phase: number
  alpha: number
  star: boolean
  hue: 'gold' | 'vermilion' | 'champagne'
}

interface BurstSpark {
  x: number
  y: number
  vx: number
  vy: number
  life: number
  maxLife: number
  size: number
  color: string
}

const appStore = useAppStore()
const canvasRef = ref<HTMLCanvasElement | null>(null)
const reducedMotion = ref(false)
const isDark = ref(false)

const activeTheme = computed<HolidayTheme>(() => appStore.effectiveHolidayTheme ?? 'default')
const shouldRenderCanvas = computed(
  () => Boolean(appStore.holidayEffectsActive) && !reducedMotion.value
)

let rafId = 0
let lastFrameTime = 0
let viewportWidth = 0
let viewportHeight = 0
let snowParticles: SnowParticle[] = []
let emberParticles: EmberParticle[] = []
let burstSparks: BurstSpark[] = []
let nextBurstIn = 1.6
let motionQuery: MediaQueryList | null = null
let themeObserver: MutationObserver | null = null

function updateDarkFlag() {
  if (typeof document !== 'undefined') {
    isDark.value = document.documentElement.classList.contains('dark')
  }
}

function handleMotionChange(event: MediaQueryListEvent) {
  reducedMotion.value = event.matches
}

function createSnowParticle(width: number, height: number, randomY: boolean): SnowParticle {
  const crystal = Math.random() < 0.28
  return {
    x: Math.random() * width,
    y: randomY ? Math.random() * height : -12 - Math.random() * 24,
    radius: crystal ? 3.2 + Math.random() * 3.2 : 1.4 + Math.random() * 2.8,
    speedY: 16 + Math.random() * 26,
    drift: (Math.random() - 0.5) * 14,
    phase: Math.random() * Math.PI * 2,
    alpha: crystal ? 0.34 + Math.random() * 0.32 : 0.24 + Math.random() * 0.36,
    crystal,
    rotation: Math.random() * Math.PI,
    rotationSpeed: (Math.random() - 0.5) * 0.7
  }
}

function createEmberParticle(width: number, height: number, randomY: boolean): EmberParticle {
  const roll = Math.random()
  const hue: EmberParticle['hue'] = roll < 0.58 ? 'gold' : roll < 0.84 ? 'champagne' : 'vermilion'
  return {
    x: Math.random() * width,
    y: randomY ? Math.random() * height : height + 10 + Math.random() * 28,
    size: 1.6 + Math.random() * 3.1,
    speedY: 12 + Math.random() * 22,
    drift: (Math.random() - 0.5) * 12,
    phase: Math.random() * Math.PI * 2,
    alpha: 0.28 + Math.random() * 0.38,
    star: Math.random() < 0.38,
    hue
  }
}

function spawnNewYearBurst(width: number, height: number) {
  // Keep bursts near the upper left/right sky periphery so center content stays calm.
  const leftSide = Math.random() < 0.5
  const cx = leftSide
    ? width * (0.08 + Math.random() * 0.22)
    : width * (0.7 + Math.random() * 0.22)
  const cy = height * (0.1 + Math.random() * 0.24)
  const palette = isDark.value
    ? ['#f7cf72', '#ff8e6e', '#ffe9b0', '#f5b841']
    : ['#d98b1c', '#d43c32', '#e4a938', '#c82b2b']
  const count = width < 768 ? 10 : 15
  for (let i = 0; i < count; i++) {
    const angle = (Math.PI * 2 * i) / count + (Math.random() - 0.5) * 0.26
    const speed = 28 + Math.random() * 44
    burstSparks.push({
      x: cx,
      y: cy,
      vx: Math.cos(angle) * speed,
      vy: Math.sin(angle) * speed,
      life: 0,
      maxLife: 1.15 + Math.random() * 0.55,
      size: 1.3 + Math.random() * 1.5,
      color: palette[i % palette.length]
    })
  }
}

function initParticles(theme: HolidayTheme) {
  const compact = viewportWidth < 768
  snowParticles = []
  emberParticles = []
  burstSparks = []
  nextBurstIn = 1.4

  if (theme === 'christmas') {
    const count = compact ? 22 : 42
    for (let i = 0; i < count; i++) {
      snowParticles.push(createSnowParticle(viewportWidth, viewportHeight, true))
    }
  } else if (theme === 'new_year') {
    const count = compact ? 18 : 34
    for (let i = 0; i < count; i++) {
      emberParticles.push(createEmberParticle(viewportWidth, viewportHeight, true))
    }
  }
}

function resizeCanvas() {
  const canvas = canvasRef.value
  if (!canvas || typeof window === 'undefined') return
  viewportWidth = window.innerWidth
  viewportHeight = window.innerHeight
  const dpr = Math.min(window.devicePixelRatio || 1, 2)
  canvas.width = Math.max(1, Math.floor(viewportWidth * dpr))
  canvas.height = Math.max(1, Math.floor(viewportHeight * dpr))
  const ctx = canvas.getContext('2d')
  if (ctx) {
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  }
  initParticles(activeTheme.value)
}

function drawCrystalFlake(ctx: CanvasRenderingContext2D, p: SnowParticle) {
  ctx.save()
  ctx.translate(p.x, p.y)
  ctx.rotate(p.rotation)
  ctx.strokeStyle = isDark.value
    ? `rgba(244, 249, 255, ${p.alpha.toFixed(3)})`
    : `rgba(138, 162, 182, ${(p.alpha * 0.92).toFixed(3)})`
  ctx.lineWidth = 1
  ctx.lineCap = 'round'
  const r = p.radius
  for (let i = 0; i < 6; i++) {
    ctx.rotate(Math.PI / 3)
    ctx.beginPath()
    ctx.moveTo(0, 0)
    ctx.lineTo(0, -r)
    ctx.moveTo(0, -r * 0.58)
    ctx.lineTo(r * 0.28, -r * 0.78)
    ctx.moveTo(0, -r * 0.58)
    ctx.lineTo(-r * 0.28, -r * 0.78)
    ctx.stroke()
  }
  ctx.restore()
}

function drawSparkleStar(ctx: CanvasRenderingContext2D, x: number, y: number, r: number, color: string) {
  ctx.save()
  ctx.translate(x, y)
  ctx.fillStyle = color
  ctx.beginPath()
  ctx.moveTo(0, -r)
  ctx.quadraticCurveTo(0, 0, r, 0)
  ctx.quadraticCurveTo(0, 0, 0, r)
  ctx.quadraticCurveTo(0, 0, -r, 0)
  ctx.quadraticCurveTo(0, 0, 0, -r)
  ctx.closePath()
  ctx.fill()
  ctx.restore()
}

function renderFrame(timestamp: number) {
  const canvas = canvasRef.value
  if (!canvas || !shouldRenderCanvas.value) {
    stopLoop()
    return
  }
  if (document.hidden) {
    lastFrameTime = timestamp
    rafId = window.requestAnimationFrame(renderFrame)
    return
  }

  const dt = lastFrameTime ? Math.min((timestamp - lastFrameTime) / 1000, 0.05) : 0.016
  lastFrameTime = timestamp

  const ctx = canvas.getContext('2d')
  if (!ctx) {
    stopLoop()
    return
  }

  ctx.clearRect(0, 0, viewportWidth, viewportHeight)

  if (activeTheme.value === 'christmas') {
    for (const p of snowParticles) {
      p.phase += dt * 0.9
      p.y += p.speedY * dt
      p.x += (p.drift + Math.sin(p.phase) * 12) * dt
      p.rotation += p.rotationSpeed * dt

      if (p.y > viewportHeight + 14) {
        p.y = -12
        p.x = Math.random() * viewportWidth
      }
      if (p.x < -16) p.x = viewportWidth + 16
      if (p.x > viewportWidth + 16) p.x = -16

      if (p.crystal) {
        drawCrystalFlake(ctx, p)
      } else {
        const grad = ctx.createRadialGradient(p.x, p.y, 0, p.x, p.y, p.radius * 1.45)
        if (isDark.value) {
          grad.addColorStop(0, `rgba(255, 252, 245, ${p.alpha.toFixed(3)})`)
          grad.addColorStop(1, 'rgba(255, 252, 245, 0)')
        } else {
          grad.addColorStop(0, `rgba(148, 174, 196, ${(p.alpha * 0.9).toFixed(3)})`)
          grad.addColorStop(1, 'rgba(148, 174, 196, 0)')
        }
        ctx.fillStyle = grad
        ctx.beginPath()
        ctx.arc(p.x, p.y, p.radius * 1.45, 0, Math.PI * 2)
        ctx.fill()
      }
    }
  } else if (activeTheme.value === 'new_year') {
    for (const p of emberParticles) {
      p.phase += dt * 1.6
      p.y -= p.speedY * dt
      p.x += (p.drift + Math.sin(p.phase) * 9) * dt

      if (p.y < -14) {
        p.y = viewportHeight + 12
        p.x = Math.random() * viewportWidth
      }
      if (p.x < -14) p.x = viewportWidth + 14
      if (p.x > viewportWidth + 14) p.x = -14

      const twinkle = 0.62 + 0.38 * Math.sin(p.phase * 1.7)
      const alpha = p.alpha * twinkle
      let rgb = '245, 193, 86'
      if (p.hue === 'vermilion') {
        rgb = isDark.value ? '240, 108, 92' : '212, 58, 48'
      } else if (p.hue === 'champagne') {
        rgb = isDark.value ? '255, 232, 174' : '212, 152, 42'
      } else if (!isDark.value) {
        rgb = '204, 142, 32'
      }

      if (p.star) {
        drawSparkleStar(ctx, p.x, p.y, p.size * 1.65, `rgba(${rgb}, ${alpha.toFixed(3)})`)
      } else {
        const grad = ctx.createRadialGradient(p.x, p.y, 0, p.x, p.y, p.size * 1.6)
        grad.addColorStop(0, `rgba(${rgb}, ${alpha.toFixed(3)})`)
        grad.addColorStop(1, `rgba(${rgb}, 0)`)
        ctx.fillStyle = grad
        ctx.beginPath()
        ctx.arc(p.x, p.y, p.size * 1.6, 0, Math.PI * 2)
        ctx.fill()
      }
    }

    nextBurstIn -= dt
    if (nextBurstIn <= 0 && burstSparks.length < 40) {
      spawnNewYearBurst(viewportWidth, viewportHeight)
      nextBurstIn = 3.2 + Math.random() * 2.4
    }

    for (let i = burstSparks.length - 1; i >= 0; i--) {
      const s = burstSparks[i]
      s.life += dt
      if (s.life >= s.maxLife) {
        burstSparks.splice(i, 1)
        continue
      }
      s.vx *= 0.975
      s.vy = s.vy * 0.975 + 18 * dt
      s.x += s.vx * dt
      s.y += s.vy * dt
      const progress = s.life / s.maxLife
      const alpha = Math.max(0, (1 - progress) * (isDark.value ? 0.7 : 0.56))
      ctx.save()
      ctx.globalAlpha = alpha
      ctx.fillStyle = s.color
      ctx.beginPath()
      ctx.arc(s.x, s.y, s.size * (1 - progress * 0.45), 0, Math.PI * 2)
      ctx.fill()
      ctx.restore()
    }
  }

  rafId = window.requestAnimationFrame(renderFrame)
}

function stopLoop() {
  if (rafId) {
    window.cancelAnimationFrame(rafId)
    rafId = 0
  }
  lastFrameTime = 0
}

async function startLoop() {
  stopLoop()
  if (!shouldRenderCanvas.value || typeof window === 'undefined') return
  await nextTick()
  if (!canvasRef.value) return
  resizeCanvas()
  rafId = window.requestAnimationFrame(renderFrame)
}

watch([shouldRenderCanvas, activeTheme], ([active]) => {
  if (active) {
    void startLoop()
  } else {
    stopLoop()
  }
})

onMounted(() => {
  updateDarkFlag()
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    motionQuery = window.matchMedia('(prefers-reduced-motion: reduce)')
    reducedMotion.value = motionQuery.matches
    motionQuery.addEventListener?.('change', handleMotionChange)
  }
  if (typeof MutationObserver !== 'undefined') {
    themeObserver = new MutationObserver(updateDarkFlag)
    themeObserver.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['class']
    })
  }
  window.addEventListener('resize', resizeCanvas, { passive: true })
  if (shouldRenderCanvas.value) {
    void startLoop()
  }
})

onBeforeUnmount(() => {
  stopLoop()
  window.removeEventListener('resize', resizeCanvas)
  motionQuery?.removeEventListener?.('change', handleMotionChange)
  themeObserver?.disconnect()
})
</script>

<style scoped>
.holiday-effects-canvas {
  position: fixed;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
  z-index: 35;
}
</style>
