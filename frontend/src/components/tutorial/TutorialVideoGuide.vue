<template>
  <section class="min-w-0 overflow-hidden text-sm">
    <header class="space-y-3 border-b border-gray-200 p-5 dark:border-gray-800">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h2 class="text-base font-semibold">{{ seedance ? 'Seedance' : 'Grok' }} · {{ t(imageMode ? 'videoGeneration.imageToVideo' : 'videoGeneration.textToVideo') }}</h2>
        <div class="flex gap-1 rounded-lg bg-gray-100 p-1 dark:bg-dark-950">
          <button v-for="item in languages" :key="item" type="button" class="rounded-md px-3 py-1.5 text-xs font-medium" :class="language === item ? 'bg-white text-primary-700 shadow-sm dark:bg-dark-800 dark:text-primary-300' : 'text-gray-500 dark:text-gray-400'" :aria-pressed="language === item" @click="language = item">{{ item }}</button>
        </div>
      </div>
      <p class="note">{{ t('tutorial.video.intro') }}</p>
      <p v-if="!model" class="rounded-lg bg-amber-50 p-3 text-xs leading-5 text-amber-900 dark:bg-amber-950/40 dark:text-amber-200">{{ t('tutorial.video.preview', { model: seedance ? 'seedance-2.5-720p' : 'grok-imagine-video' }) }}</p>
      <p v-if="imageMode" class="note">{{ t('tutorial.video.frame') }}</p>
    </header>
    <div class="divide-y divide-gray-200 dark:divide-gray-800">
      <section v-for="(step, index) in steps" :key="step.id" class="min-w-0 space-y-3 p-5">
        <div class="flex flex-wrap items-center gap-2">
          <span v-if="language === 'cURL'" class="flex h-6 w-6 items-center justify-center rounded-full bg-primary-50 text-xs font-semibold text-primary-700 dark:bg-primary-950 dark:text-primary-300">{{ index + 1 }}</span>
          <h3 class="mr-auto font-semibold">{{ step.title }}</h3>
          <button class="action" :aria-label="`${t('common.copy')} ${step.title}`" @click="emit('copy', step.code, step.id)">
            <Icon :name="copied === step.id ? 'check' : 'copy'" size="xs" />{{ t(copied === step.id ? 'tutorial.copied' : 'common.copy') }}
          </button>
          <button v-if="language === 'Python'" class="action" @click="download"><Icon name="download" size="xs" />video.py</button>
        </div>
        <p class="note">{{ step.hint }}</p>
        <pre class="max-w-full overflow-x-auto rounded-xl bg-gray-950 p-4 text-xs leading-6 text-gray-100"><code>{{ step.code }}</code></pre>
        <p v-if="step.result" class="note">{{ t('tutorial.video.response') }} <code class="break-all text-xs">{{ step.result }}</code></p>
      </section>
      <section class="space-y-2 p-5">
        <h3 class="font-semibold">{{ t('tutorial.video.troubleshooting') }}</h3>
        <p v-for="item in ['permission', 'parameter', 'routing', 'timeout']" :key="item" class="note">{{ t(`tutorial.video.${item}`) }}</p>
      </section>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { saveAs } from 'file-saver'
import Icon from '@/components/icons/Icon.vue'
import type { VideoProtocol } from '@/api/videoGeneration'
import { videoExamples } from '@/utils/videoTutorial'

const props = defineProps<{
  protocol: VideoProtocol
  endpoint: string
  apiKey: string
  model: string
  imageMode: boolean
  copied: string
}>()
const emit = defineEmits<{ copy: [content: string, id: string] }>()
const { t } = useI18n()
const languages = ['cURL', 'Python'] as const
const language = ref<typeof languages[number]>('cURL')
const seedance = computed(() => props.protocol === 'seedance')
const examples = computed(() => videoExamples({ ...props, prompt: t('tutorial.video.prompt') }))
const steps = computed(() => {
  if (language.value === 'Python') return [{
    id: 'python', title: t('tutorial.video.python'), hint: t('tutorial.video.pythonHint'), code: examples.value.python, result: '',
  }]
  const { curl } = examples.value
  return [
    { id: 'models', title: t('tutorial.video.models'), hint: t('tutorial.video.modelsHint'), code: curl.models },
    {
      id: 'create', title: t('tutorial.video.create'), code: curl.create,
      hint: t(seedance.value ? 'tutorial.video.seedanceCreate' : 'tutorial.video.grokCreate'),
      result: seedance.value ? '{"id":"task_..."}' : '{"request_id":"..."}',
    },
    {
      id: 'status', title: t('tutorial.video.status'), code: curl.status,
      hint: t('tutorial.video.statusHint', { field: seedance.value ? 'id' : 'request_id' }),
      result: seedance.value ? '{"status":"succeeded","content":{"video_url":"..."}}' : '{"status":"done","video":{"url":"..."}}',
    },
    {
      id: 'download', title: t('tutorial.video.download'), code: curl.download,
      hint: t(seedance.value ? 'tutorial.video.seedanceDownload' : 'tutorial.video.grokDownload'),
    },
  ]
})
function download() {
  saveAs(new Blob([examples.value.python], { type: 'text/plain;charset=utf-8' }), 'video.py')
}
</script>

<style scoped>
.note { @apply break-words text-sm leading-6 text-gray-600 dark:text-gray-300; overflow-wrap: anywhere; }
.action { @apply inline-flex items-center gap-1.5 rounded-md px-2 py-1.5 text-xs font-medium text-primary-700 hover:bg-primary-50 dark:text-primary-300 dark:hover:bg-primary-950; }
</style>
