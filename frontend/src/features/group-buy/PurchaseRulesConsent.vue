<template>
  <div class="mt-3 text-sm leading-6 text-gray-700 dark:text-gray-300">
    <div v-if="loading" class="flex items-center gap-2 text-gray-500 dark:text-gray-400">
      <span>{{ t('common.loading') }}</span>
      <button type="button" class="gb-rules-link" @click="emit('reload')">
        {{ t('groupBuy.retry') }}
      </button>
    </div>
    <div v-else-if="error" class="flex flex-wrap items-center gap-2" role="alert">
      <span class="text-red-600 dark:text-red-400">{{ error }}</span>
      <button type="button" class="gb-rules-link" @click="emit('reload')">
        {{ t('groupBuy.retry') }}
      </button>
    </div>
    <template v-else-if="documents.length">
      <div class="flex flex-wrap items-baseline gap-x-1">
        <label class="inline-flex items-center gap-1.5">
          <input
            type="checkbox"
            :checked="modelValue"
            :disabled="disabled || !!readingId"
            :aria-describedby="modelValue ? undefined : hintId"
            @change="onToggle"
          />
          <span>{{ t('groupBuy.rulesConsent') }}</span>
        </label>
        <template v-for="(doc, index) in documents" :key="doc.id">
          <span v-if="index" aria-hidden="true">、</span>
          <button
            type="button"
            class="gb-rules-link inline font-medium"
            @click="openDocument(doc)"
          >
            <span class="[overflow-wrap:anywhere]">《{{ doc.title }}》</span>
            <span
              v-if="!doc.read_at"
              class="mb-1 ml-0.5 inline-block h-1.5 w-1.5 rounded-full bg-red-500 align-super"
              aria-hidden="true"
            />
            <span v-if="!doc.read_at" class="sr-only">（{{ t('groupBuy.ruleUnread') }}）</span>
          </button>
        </template>
      </div>
      <p v-if="!modelValue" :id="hintId" class="mt-1 text-xs text-gray-500 dark:text-gray-400">
        {{ t(unread.length ? 'groupBuy.rulesReadHint' : 'groupBuy.rulesReadyHint') }}
      </p>
    </template>
    <p v-else class="gb-notice gb-notice-warn p-3" role="alert">{{ t('groupBuy.rulesNoPublished') }}</p>
    <RulesReadDialog
      :document="activeDocument"
      :error="error"
      :confirm-label="guided && unread.length === 1 ? t('groupBuy.readAndAgree') : undefined"
      :confirming="!!activeDocument && readingId === activeDocument.id"
      @close="closeDialog"
      @confirm="confirmRead"
    />
  </div>
</template>

<script lang="ts">
let consentCounter = 0
</script>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import RulesReadDialog from './RulesReadDialog.vue'
import type { PublishedMonthCardRule } from '@/types/monthCardRules'

const props = withDefaults(
  defineProps<{
    documents: PublishedMonthCardRule[]
    publication?: number
    loading: boolean
    error: string
    modelValue: boolean
    disabled?: boolean
    readingId?: string
  }>(),
  { disabled: false, readingId: '' }
)
const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  read: [document: PublishedMonthCardRule]
  reload: []
}>()
const { t } = useI18n()

const hintId = `rules-consent-hint-${++consentCounter}`
const activeId = ref('')
const guided = ref(false)
const pending = ref<{ doc: PublishedMonthCardRule; publication?: number; agree: boolean } | null>(null)
const unread = computed(() => props.documents.filter(doc => !doc.read_at))
const activeDocument = computed(() => props.documents.find(doc => doc.id === activeId.value) ?? null)

function onToggle(event: Event) {
  const checkbox = event.target as HTMLInputElement
  if (checkbox.checked && unread.value.length) {
    checkbox.checked = false
    guided.value = true
    openDocument(unread.value[0])
    return
  }
  emit('update:modelValue', checkbox.checked)
}

function openDocument(doc: PublishedMonthCardRule) {
  activeId.value = doc.id
}

function closeDialog() {
  activeId.value = ''
  pending.value = null
  guided.value = false
}

function confirmRead(doc: PublishedMonthCardRule) {
  if (doc.read_at) return closeDialog()
  if (props.readingId || props.disabled) return
  pending.value = { doc, publication: props.publication, agree: guided.value && unread.value.length === 1 }
  emit('read', doc)
}

// A fresh publication or checkout invalidates even a pending final confirmation.
watch([() => props.publication, () => props.loading], closeDialog)
watch(() => props.documents, documents => {
  if (!activeDocument.value) return closeDialog()
  if (!pending.value) return
  const { doc, agree } = pending.value
  if (doc.id !== activeId.value) return
  if (pending.value.publication !== props.publication || doc.version !== activeDocument.value.version) return closeDialog()
  if (!activeDocument.value.read_at) return
  pending.value = null
  if (guided.value && unread.value.length) {
    openDocument(unread.value[0])
    return
  }
  if (agree && !props.error && !props.loading && documents.length) emit('update:modelValue', true)
  closeDialog()
})
watch(() => props.readingId, id => { if (!id) pending.value = null }, { flush: 'post' })
</script>

<style scoped>
.gb-rules-link {
  color: #8a5c24;
  text-decoration: underline;
  text-underline-offset: 3px;
}
.dark .gb-rules-link { color: #e5b99a; }
.gb-rules-link:focus-visible { outline: 2px solid #c9976f; outline-offset: 2px; }
</style>
