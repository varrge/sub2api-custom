<template>
  <div class="landing" :class="{ 'is-dark': isDark }" data-testid="marketing-home">
    <a href="#home-main" class="skip-link">{{ t('home.marketing.skip') }}</a>
    <header class="landing-header">
      <HolidayHeaderAccent />
      <nav class="page-width nav-inner" :aria-label="t('home.marketing.navigation')">
        <a href="#home-main" class="brand">
          <span class="holiday-brand-wrap">
            <HolidayLogoAccent size="sm" />
            <img :src="siteLogo || '/logo.svg'" alt="" width="28" height="28" />
          </span>
          <span>{{ siteName }}</span>
        </a>
        <div class="nav-links">
          <a href="#home-highlights">{{ t('home.marketing.nav.highlights') }}</a>
          <RouterLink v-if="showModelPlazaEntry" to="/model-plaza">{{ t('nav.modelPlaza') }}</RouterLink>
          <RouterLink v-if="showPurchaseEntry" to="/purchase" data-testid="home-purchase-cta">{{ t('home.marketing.pricing.plans') }}</RouterLink>
          <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer">{{ t('home.docs') }}</a>
        </div>
        <div class="nav-actions">
          <LocaleSwitcher />
          <HolidayEffectsToggle variant="landing" />
          <button type="button" class="theme-button" :aria-label="isDark ? t('home.switchToLight') : t('home.switchToDark')" @click="$emit('toggleTheme')">
            <Icon :name="isDark ? 'sun' : 'moon'" size="sm" />
          </button>
          <RouterLink :to="entryPath" class="button button-entry">{{ isAuthenticated ? t('home.dashboard') : t('home.login') }}</RouterLink>
        </div>
      </nav>
    </header>

    <main id="home-main" tabindex="-1" class="page-width">
      <section class="hero" aria-labelledby="home-title">
        <p class="eyebrow">{{ siteSubtitle.trim() || t('home.marketing.eyebrow') }}</p>
        <h1 id="home-title">{{ t('home.marketing.heroFirst') }}<br />{{ t('home.marketing.heroSecond') }}</h1>
        <p class="hero-description">{{ t('home.marketing.description') }}</p>
        <div class="actions">
          <RouterLink :to="entryPath" class="button button-primary" data-testid="home-primary-cta">{{ entryLabel }} <span aria-hidden="true">↗</span></RouterLink>
          <a href="#home-highlights" class="button button-secondary">{{ t('home.marketing.explore') }} <span aria-hidden="true">↓</span></a>
        </div>
      </section>

      <HomeShowcase :site-name="siteName" />

      <section id="home-highlights" class="features-section" :aria-label="t('home.marketing.nav.highlights')">
        <article class="feature-card feature-models">
          <div>
            <p class="feature-index">01 / {{ t('home.marketing.models.label') }}</p>
            <h2>{{ t('home.marketing.models.title') }}</h2>
            <p class="feature-description">{{ t('home.marketing.models.description') }}</p>
          </div>
          <div class="model-visual" aria-hidden="true">
            <span>{ } &nbsp; ✳ &nbsp; ↗</span>
            <small>CODE / CREATE / BUILD</small>
          </div>
          <RouterLink v-if="showModelPlazaEntry" to="/model-plaza" class="text-link">{{ t('home.marketing.browseModels') }} <span aria-hidden="true">↗</span></RouterLink>
        </article>
        <div class="feature-stack">
          <article class="feature-card">
            <p class="feature-index">02 / {{ t('home.marketing.tools.label') }}</p>
            <h2>{{ t('home.marketing.tools.title') }}</h2>
            <p class="feature-description">{{ t('home.marketing.tools.description') }}</p>
            <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="text-link">{{ t('home.viewDocs') }} <span aria-hidden="true">↗</span></a>
          </article>
          <article class="feature-card">
            <p class="feature-index">03 / {{ t('home.marketing.usage.label') }}</p>
            <h2>{{ t('home.marketing.usage.title') }}</h2>
            <p class="feature-description">{{ t('home.marketing.usage.description') }}</p>
            <RouterLink v-if="showPurchaseEntry" to="/purchase" class="text-link">{{ t('home.marketing.pricing.plans') }} <span aria-hidden="true">↗</span></RouterLink>
          </article>
        </div>
      </section>

      <section class="closing" aria-labelledby="closing-title">
        <p class="eyebrow">{{ t('home.marketing.closing.eyebrow') }}</p>
        <h2 id="closing-title">{{ t('home.marketing.closing.title') }}</h2>
        <p class="closing-description">{{ t('home.marketing.closing.description') }}</p>
        <RouterLink :to="entryPath" class="button button-primary">{{ entryLabel }} <span aria-hidden="true">↗</span></RouterLink>
      </section>
    </main>

    <footer class="footer">
      <div class="page-width footer-content">
        <p>&copy; {{ new Date().getFullYear() }} {{ siteName }}</p>
        <div class="footer-links">
          <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer">{{ t('home.docs') }}</a>
          <RouterLink v-if="showModelPlazaEntry" to="/model-plaza">{{ t('nav.modelPlaza') }}</RouterLink>
          <RouterLink v-if="showPurchaseEntry" to="/purchase">{{ t('home.marketing.pricing.plans') }}</RouterLink>
          <RouterLink :to="entryPath">{{ entryLabel }}</RouterLink>
        </div>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import HolidayHeaderAccent from '@/components/common/HolidayHeaderAccent.vue'
import HolidayLogoAccent from '@/components/common/HolidayLogoAccent.vue'
import HolidayEffectsToggle from '@/components/common/HolidayEffectsToggle.vue'
import Icon from '@/components/icons/Icon.vue'
import HomeShowcase from './HomeShowcase.vue'

const props = defineProps<{
  siteName: string
  siteLogo: string
  siteSubtitle: string
  docUrl: string
  isAuthenticated: boolean
  dashboardPath: string
  showModelPlazaEntry: boolean
  showPurchaseEntry: boolean
  isDark: boolean
}>()
defineEmits<{ toggleTheme: [] }>()
const { t } = useI18n()
const entryPath = computed(() => props.isAuthenticated ? props.dashboardPath : '/login')
const entryLabel = computed(() => props.isAuthenticated ? t('home.goToDashboard') : t('home.getStarted'))
</script>

<style scoped>
.landing {
  --ink: #0f1117;
  --muted: #525866;
  --accent: #3b5bdb;
  --accent-soft: rgba(59, 91, 219, 0.08);
  --accent-border: rgba(59, 91, 219, 0.18);
  --border: rgba(15, 23, 42, 0.08);
  --card: #ffffff;
  --soft: #f2f3f6;
  --header: rgba(255, 255, 255, 0.82);
  --model-surface: linear-gradient(145deg, #eef2ff 0%, #ffffff 68%);
  --glass: linear-gradient(135deg, rgba(255, 255, 255, 0.94), rgba(245, 246, 250, 0.88));
  --glass-ink: #0f1117;
  --glass-border: rgba(15, 23, 42, 0.09);
  --glass-shadow: rgba(15, 23, 42, 0.08);
  --inset: #f5f6f9;
  min-height: 100vh;
  background-color: #f8f9fb;
  background-image:
    radial-gradient(ellipse 75% 40% at 50% -8%, rgba(59, 91, 219, 0.075), transparent 65%),
    radial-gradient(ellipse 40% 30% at 85% 8%, rgba(56, 189, 248, 0.05), transparent 60%);
  color: var(--ink);
  color-scheme: light;
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', sans-serif;
  overflow-x: clip;
}
.landing.is-dark {
  --ink: #f3f4f6;
  --muted: #9ca3af;
  --accent: #8da8ff;
  --accent-soft: rgba(141, 168, 255, 0.12);
  --accent-border: rgba(141, 168, 255, 0.24);
  --border: rgba(255, 255, 255, 0.08);
  --card: #13161d;
  --soft: #0c0e13;
  --header: rgba(14, 16, 21, 0.78);
  --model-surface: linear-gradient(145deg, rgba(141, 168, 255, 0.10) 0%, #13161d 68%);
  --glass: linear-gradient(135deg, rgba(22, 26, 35, 0.92), rgba(14, 16, 21, 0.92));
  --glass-ink: #f3f4f6;
  --glass-border: rgba(255, 255, 255, 0.10);
  --glass-shadow: rgba(0, 0, 0, 0.52);
  --inset: #0b0d12;
  color-scheme: dark;
  background-color: #08090c;
  background-image:
    radial-gradient(ellipse 75% 42% at 50% -8%, rgba(130, 155, 255, 0.13), transparent 68%),
    radial-gradient(ellipse 45% 35% at 88% 12%, rgba(56, 189, 248, 0.06), transparent 60%);
}
.page-width { width: min(1200px, calc(100% - 48px)); margin-inline: auto; }
.landing-header { position: sticky; top: 0; z-index: 30; background: var(--header); border-bottom: 1px solid var(--border); backdrop-filter: blur(20px); -webkit-backdrop-filter: blur(20px); }
.nav-inner { min-height: 60px; display: flex; align-items: center; justify-content: space-between; gap: 24px; }
.brand { display: flex; align-items: center; gap: 10px; min-width: 0; font-size: 15px; font-weight: 650; letter-spacing: -.01em; }
.brand img { flex-shrink: 0; object-fit: contain; border-radius: 7px; }
.brand span { max-width: 200px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.nav-links { display: flex; gap: 24px; align-items: center; margin-left: auto; color: var(--muted); font-size: 13px; }
.nav-actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
.theme-button { display: grid; place-items: center; min-width: 38px; min-height: 38px; border-radius: 50%; color: var(--muted); transition: background .15s, color .15s; }
.theme-button:hover { background: var(--soft); color: var(--ink); }
.nav-links a { padding-block: 12px; transition: color .15s; }
.nav-links a:hover, .footer-links a:hover { color: var(--ink); }
.button { display: inline-flex; align-items: center; justify-content: center; gap: 6px; min-height: 44px; padding: 11px 26px; border-radius: 99px; font-size: 14px; font-weight: 500; line-height: 1.4; text-align: center; transition: background .18s, box-shadow .18s, border-color .18s, transform .18s; }
.button-entry { min-height: 36px; padding: 7px 16px; background: var(--ink); color: var(--card); font-size: 13px; }
.button-entry:hover { opacity: 0.9; }
.button-primary { background: #111319; color: #ffffff; border: 1px solid rgba(255, 255, 255, 0.12); box-shadow: 0 2px 6px rgba(9, 10, 15, 0.12), 0 8px 20px rgba(9, 10, 15, 0.06); }
.button-primary:hover { background: #1f232e; transform: translateY(-0.5px); box-shadow: 0 4px 12px rgba(9, 10, 15, 0.18); }
.is-dark .button-primary { background: #f4f5f8; color: #090a0f; border-color: rgba(255, 255, 255, 0.9); box-shadow: 0 2px 8px rgba(0, 0, 0, 0.4), 0 8px 24px rgba(255, 255, 255, 0.06); }
.is-dark .button-primary:hover { background: #ffffff; }
.button-secondary { background: var(--card); border: 1px solid var(--border); color: var(--ink); }
.button-secondary:hover { background: var(--soft); border-color: var(--accent-border); }
.hero { padding: 92px 0 28px; text-align: center; }
.eyebrow { display: inline-block; max-width: 700px; margin: 0 auto 22px; padding: 5px 14px; border-radius: 99px; background: var(--accent-soft); border: 1px solid var(--accent-border); color: var(--accent); font-size: 11px; font-weight: 600; letter-spacing: .14em; overflow-wrap: anywhere; }
.hero h1 { margin-bottom: 22px; font-size: clamp(42px, 5.4vw, 76px); font-weight: 700; letter-spacing: -.04em; line-height: 1.14; text-wrap: balance; background: linear-gradient(160deg, var(--ink) 40%, var(--muted)); background-clip: text; -webkit-text-fill-color: transparent; }
.hero-description { max-width: 620px; margin: 0 auto 34px; font-size: 17px; line-height: 1.7; white-space: pre-line; color: var(--muted); }
.actions { display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 14px; }
.features-section { display: grid; grid-template-columns: 1fr 1.2fr; gap: 20px; margin-bottom: 80px; scroll-margin-top: 90px; }
.feature-card { min-width: 0; padding: 38px; border-radius: 20px; border: 1px solid var(--border); background: var(--card); box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.05), 0 6px 24px rgba(0, 0, 0, 0.03); transition: border-color .2s; }
.feature-card:hover { border-color: var(--accent-border); }
.feature-index { color: var(--accent); font-family: ui-monospace, monospace; font-size: 11px; letter-spacing: .12em; margin-bottom: 26px; }
.feature-card h2 { font-size: 28px; line-height: 1.35; font-weight: 650; letter-spacing: -.025em; margin-bottom: 12px; text-wrap: balance; white-space: pre-line; }
.feature-description { font-size: 15px; line-height: 1.75; color: var(--muted); }
.feature-models { display: flex; flex-direction: column; background: var(--model-surface); border-color: var(--border); }
.model-visual { display: flex; flex-direction: column; gap: 10px; padding: 28px; margin: auto 0 0; background: var(--inset); border: 1px solid var(--border); border-radius: 14px; }
.model-visual span { font-size: 36px; line-height: 1.4; letter-spacing: -.03em; }
.model-visual small { color: var(--muted); font-family: ui-monospace, monospace; font-size: 11px; }
.feature-models > div:first-child { margin-bottom: 60px; }
.feature-stack { display: flex; flex-direction: column; gap: 24px; }
.text-link { display: inline-flex; align-items: center; gap: 5px; min-height: 40px; margin-top: 18px; font-size: 13px; color: var(--accent); }
.text-link:hover { text-decoration: underline; text-underline-offset: 4px; }
.closing { text-align: center; padding: 80px 0 100px; border-top: 1px solid var(--border); }
.closing h2 { margin-bottom: 18px; font-size: clamp(30px, 4vw, 48px); line-height: 1.3; letter-spacing: -.035em; font-weight: 650; text-wrap: balance; }
.closing-description { max-width: 520px; color: var(--muted); margin: 0 auto 28px; font-size: 16px; line-height: 1.6; }
.footer { border-top: 1px solid var(--border); padding: 28px 0; background: var(--soft); }
.footer-content { display: flex; justify-content: space-between; align-items: center; gap: 24px; color: var(--muted); font-size: 12px; }
.footer-content p { overflow-wrap: anywhere; min-width: 0; }
.footer-links { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px 24px; }
.footer-links a { display: inline-flex; align-items: center; min-height: 40px; }
a:focus-visible, button:focus-visible { outline: 2px solid var(--accent); outline-offset: 4px; }
.skip-link { position: absolute; z-index: 40; left: 16px; top: 8px; padding: 12px 18px; border-radius: 8px; background: var(--ink); color: var(--card); transform: translateY(-150%); }
.skip-link:focus { transform: none; }
@media (max-width: 1100px) {
  .nav-links { display: none; }
  .nav-inner { gap: 16px; }
}
@media (max-width: 768px) {
  .page-width { width: calc(100% - 36px); }
  .brand span { max-width: 140px; font-size: 14px; }
  .hero { padding-top: 64px; }
  .hero h1 { font-size: clamp(34px, 6vw, 48px); }
  .hero-description { font-size: 16px; }
  .eyebrow { font-size: 10px; letter-spacing: .1em; }
  .features-section { grid-template-columns: 1fr; gap: 20px; margin-bottom: 56px; }
  .feature-card { padding: 28px; }
  .feature-card h2 { font-size: 27px; }
  .feature-stack { gap: 20px; }
  .feature-models > div:first-child { margin-bottom: 36px; }
  .actions { gap: 10px; }
  .actions .button { padding-inline: 20px; }
  .closing { padding: 64px 0; }
  .footer-content { flex-direction: column; gap: 12px; text-align: center; }
  .footer-links { justify-content: center; }
}
@media (max-width: 400px) {
  .page-width { width: calc(100% - 28px); }
  .nav-inner { gap: 8px; }
  .brand { flex: 1; gap: 6px; }
  .brand span { max-width: 78px; }
  .brand img { width: 24px; height: 24px; }
  .nav-actions { gap: 2px; }
  .button-entry { padding-inline: 12px; }
  .hero h1 { font-size: 34px; }
  .actions .button { padding-inline: 16px; font-size: 14px; }
  .feature-card { padding: 24px; }
}
@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after { transition: none !important; }
}
@media (forced-colors: active) {
  .hero h1 { background: none; -webkit-text-fill-color: CanvasText; }
}
</style>
