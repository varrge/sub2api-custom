<template>
  <main class="auth-entry">
    <div class="auth-sky" aria-hidden="true">
      <div class="auth-grid-mask"></div>
    </div>
    <div class="fixed right-4 top-4 z-30">
      <HolidayEffectsToggle variant="auth" />
    </div>

    <div class="auth-scene">
      <section class="auth-story" aria-labelledby="auth-story-title">
        <p class="auth-eyebrow">{{ siteName }} / AI GATEWAY</p>
        <h1 id="auth-story-title">{{ t('auth.scene.headline') }}<br />{{ t('auth.scene.headlineEnd') }}</h1>
        <p class="auth-description">{{ siteSubtitle || t('auth.scene.description', { siteName }) }}</p>
        <ul class="auth-features">
          <li v-for="feature in ['models', 'keys', 'usage']" :key="feature">
            <span class="auth-feature-dot" aria-hidden="true"></span> {{ t(`auth.scene.${feature}`) }}
          </li>
        </ul>
      </section>

      <section class="auth-panel" :aria-label="siteName">
        <div class="auth-content">
          <div class="auth-brand">
            <span class="holiday-brand-wrap">
              <HolidayLogoAccent size="md" />
              <img :src="siteLogo || '/logo.svg'" :alt="siteName" width="44" height="44" />
            </span>
          </div>
          <slot />
          <div v-if="$slots.footer" class="auth-footer"><slot name="footer" /></div>
          <p class="auth-copyright">&copy; {{ new Date().getFullYear() }} {{ siteName }}. All rights reserved.</p>
        </div>
      </section>
    </div>
  </main>
</template>

<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import HolidayLogoAccent from '@/components/common/HolidayLogoAccent.vue'
import HolidayEffectsToggle from '@/components/common/HolidayEffectsToggle.vue'

defineProps<{ siteName: string; siteLogo: string; siteSubtitle?: string }>()
const { t } = useI18n()

onMounted(() => {
  const savedTheme = localStorage.getItem('theme')
  if (
    savedTheme === 'dark' ||
    (!savedTheme && typeof window !== 'undefined' && window.matchMedia?.('(prefers-color-scheme: dark)')?.matches)
  ) {
    document.documentElement.classList.add('dark')
  }
})
</script>

<style scoped>
.auth-entry {
  --auth-gap: 12px;
  --auth-control: 42px;
  height: 100dvh;
  color: var(--auth-ink, #0f1117);
  background: var(--surface-page, #f2f3f6);
  position: relative;
  isolation: isolate;
}
:global(.dark) .auth-entry {
  --auth-ink: #f3f4f6;
}
.auth-sky {
  position: absolute;
  inset: 0;
  overflow: hidden;
  z-index: -1;
  background:
    radial-gradient(ellipse 75% 45% at 25% -5%, rgba(59, 91, 219, 0.085), transparent 65%),
    radial-gradient(ellipse 55% 40% at 85% 15%, rgba(56, 189, 248, 0.05), transparent 60%),
    var(--surface-page, #f2f3f6);
}
:global(.dark) .auth-sky {
  background:
    radial-gradient(ellipse 75% 45% at 25% -5%, rgba(130, 155, 255, 0.14), transparent 65%),
    radial-gradient(ellipse 55% 45% at 85% 18%, rgba(56, 189, 248, 0.065), transparent 60%),
    var(--surface-page, #08090c);
}
.auth-grid-mask {
  position: absolute;
  inset: 0;
  background-image:
    linear-gradient(to right, var(--surface-border, rgba(15, 23, 42, 0.075)) 1px, transparent 1px),
    linear-gradient(to bottom, var(--surface-border, rgba(15, 23, 42, 0.075)) 1px, transparent 1px);
  background-size: 56px 56px;
  mask-image: radial-gradient(ellipse at 32% 45%, black 18%, transparent 72%);
  -webkit-mask-image: radial-gradient(ellipse at 32% 45%, black 18%, transparent 72%);
  opacity: 0.7;
}
.auth-scene {
  width: min(1380px, 100%);
  height: 100%;
  margin-inline: auto;
  padding: 32px clamp(28px, 6vw, 88px);
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(390px, 460px);
  align-items: center;
  gap: clamp(40px, 7vw, 96px);
}
.auth-eyebrow {
  display: inline-flex;
  align-items: center;
  padding: 5px 12px;
  border-radius: 99px;
  background: var(--accent-focus-soft, rgba(59, 91, 219, 0.08));
  border: 1px solid var(--accent-focus-border, rgba(59, 91, 219, 0.2));
  color: var(--accent-focus, #3b5bdb);
  font-size: 11px;
  font-weight: 600;
  letter-spacing: .12em;
  overflow-wrap: anywhere;
}
.auth-story h1 {
  margin-top: 22px;
  font-size: clamp(34px, 3.5vw, 52px);
  line-height: 1.2;
  letter-spacing: -.03em;
  color: #0f1117;
  font-weight: 700;
}
:global(.dark) .auth-story h1 { color: #f3f4f6; }
.auth-description {
  max-width: 470px;
  margin-top: 22px;
  color: #525866;
  font-size: 16px;
  line-height: 1.75;
  overflow-wrap: anywhere;
}
:global(.dark) .auth-description { color: #9ca3af; }
.auth-features { display: flex; flex-wrap: wrap; gap: 10px; margin-top: 32px; }
.auth-features li {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  border: 1px solid var(--surface-border);
  border-radius: 99px;
  background: var(--surface-card);
  box-shadow: var(--surface-shadow);
  padding: 7px 14px;
  color: #344054;
  font-size: 12px;
  font-weight: 500;
}
:global(.dark) .auth-features li { color: #d1d5db; }
.auth-feature-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--accent-focus, #3b5bdb);
}
.auth-panel {
  height: min(740px, calc(100dvh - 64px));
  width: 100%;
  padding: 28px;
  display: flex;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--surface-border);
  border-radius: 22px;
  background: var(--surface-card);
  box-shadow: inset 0 1px 0 var(--surface-highlight), var(--canvas-shadow);
  backdrop-filter: blur(24px);
  -webkit-backdrop-filter: blur(24px);
}
.auth-content { width: 100%; max-width: 360px; flex-shrink: 0; }
.auth-brand { width: 42px; height: 42px; margin: 0 auto 14px; }
.auth-brand img { width: 100%; height: 100%; object-fit: contain; border-radius: 12px; }
.auth-footer { margin-top: 22px; text-align: center; font-size: 13px; line-height: 20px; }
.auth-copyright { margin-top: 16px; color: #868c98; text-align: center; font-size: 11px; line-height: 16px; overflow-wrap: anywhere; }
:global(.dark) .auth-copyright { color: #6b7280; }
.auth-content :deep(.auth-view) { display: flex; flex-direction: column; gap: 16px; }
.auth-content :deep(.auth-form) { display: flex; flex-direction: column; gap: var(--auth-gap); }
.auth-content :deep(.auth-heading h2) { font-size: 23px; line-height: 30px; letter-spacing: -.02em; }
.auth-content :deep(.auth-heading p) { font-size: 13px; line-height: 18px; margin-top: 6px; }
.auth-content :deep(.input-label) { font-size: 13px; line-height: 16px; margin-bottom: 6px; }
.auth-content :deep(.input) {
  height: var(--auth-control);
  padding-block: 0;
  font-size: 14px;
  border-radius: 11px;
}
.auth-content :deep(.input.border-green-500) { border-color: #34d399; }
.auth-content :deep(.input-error), .auth-content :deep(.input.border-red-500) { border-color: #f87171; }
.auth-content :deep(.input-hint) { font-size: 11px; line-height: 15px; margin-top: 5px; }
.auth-content :deep(.btn) { min-height: var(--auth-control); padding: 8px 12px; border-radius: 11px; font-size: 14px; line-height: 20px; transform: none; }
.auth-content :deep(a) { color: var(--accent-focus, #3b5bdb); }
.auth-content :deep(a:hover) { opacity: 0.85; }
.auth-content :deep(button:focus-visible), .auth-content :deep(a:focus-visible) { outline: 2px solid var(--accent-focus, #4f6ef7); outline-offset: 2px; }
.auth-content :deep(.auth-code-fields) { display: grid; grid-template-columns: repeat(auto-fit, minmax(130px, 1fr)); gap: 12px; }
.auth-content :deep(.auth-code-fields:empty) { display: none; }
.auth-content :deep(.auth-code-fields .input-label) { font-size: 12px; }
.auth-content :deep(.auth-code-fields .input-label span) { font-size: 10px; }
.auth-content :deep(.auth-code-feedback) { font-size: 11px; line-height: 16px; }
.auth-content :deep(.auth-alternative-trigger) { margin-top: 0; min-height: 24px; padding: 0; background: transparent; border: none; font-size: 13px; color: var(--accent-focus, #3b5bdb); }
.auth-content :deep(.auth-alternative-trigger:hover) { text-decoration: underline; }
.auth-panel:has(.auth-code-fields) .auth-brand,
.auth-panel:has(.auth-code-fields) .auth-copyright { display: none; }

@media (max-width: 991px) {
  .auth-story { display: none; }
  .auth-scene { display: flex; justify-content: center; padding: 16px; }
  .auth-panel { max-width: 440px; height: min(740px, calc(100dvh - 32px)); padding: 24px; }
  .auth-content :deep(.input) { font-size: 16px; }
}
@media (max-height: 800px) {
  .auth-entry { --auth-gap: 10px; --auth-control: 38px; }
  .auth-panel { padding-block: 20px; }
  .auth-brand { width: 36px; height: 36px; margin-bottom: 10px; }
  .auth-content :deep(.auth-view) { gap: 16px; }
  .auth-content :deep(.auth-heading h2) { font-size: 22px; line-height: 28px; }
  .auth-content :deep(.btn) { padding-block: 6px; }
  .auth-copyright { display: none; }
}
@media (max-height: 680px) {
  .auth-entry { --auth-gap: 8px; --auth-control: 36px; }
  .auth-scene { padding-block: 12px; }
  .auth-panel { height: calc(100dvh - 24px); padding-block: 16px; }
  .auth-brand, .auth-content :deep(.auth-heading p) { display: none; }
  .auth-content :deep(.auth-view) { gap: 12px; }
  .auth-content :deep(.input-label) { margin-bottom: 4px; }
  .auth-content :deep(.btn) { padding-block: 5px; }
  .auth-footer { margin-top: 20px; }
}
@media (max-width: 375px) {
  .auth-scene { padding-inline: 8px; }
  .auth-panel { padding-inline: 12px; border-radius: 16px; }
  .auth-content :deep(.auth-code-fields) { gap: 8px; }
}
@media (max-height: 600px) {
  .auth-entry { --auth-gap: 6px; --auth-control: 34px; }
  .auth-content :deep(.auth-view) { gap: 10px; }
  .auth-content :deep(.btn) { padding-block: 4px; }
  .auth-content :deep(.input-hint) { margin-top: 3px; }
  .auth-footer { margin-top: 16px; }
  .auth-panel:has(.auth-code-fields) { --auth-gap: 4px; }
  .auth-panel:has(.auth-code-fields) :deep(.auth-view) { gap: 8px; }
  .auth-panel:has(.auth-code-fields) :deep(.input-label) { margin-bottom: 3px; }
  .auth-panel:has(.auth-code-fields) :deep(.input-hint) { line-height: 14px; margin-top: 2px; }
  .auth-panel:has(.auth-code-fields) .auth-footer { margin-top: 12px; }
}
.auth-content :deep(.auth-alternative-trigger) { padding: 0; }
</style>
