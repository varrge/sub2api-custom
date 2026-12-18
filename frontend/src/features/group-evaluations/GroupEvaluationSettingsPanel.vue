<template>
  <section class="mx-auto w-full max-w-6xl space-y-5 px-1 py-2 sm:px-2">
    <!-- Top Header Card -->
    <header
      class="card flex flex-wrap items-start justify-between gap-4 !rounded-3xl !border-0 p-5 shadow-sm ring-1 ring-gray-900/5 dark:!bg-dark-800 dark:ring-dark-700 sm:p-6"
    >
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-2.5">
          <span
            class="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-primary-50 text-primary-600 dark:bg-primary-900/30 dark:text-primary-400"
          >
            <Icon name="shield" size="sm" />
          </span>
          <h2 class="text-lg font-bold text-gray-900 dark:text-white">
            {{ t('groupEvaluations.admin.title') }}
          </h2>
        </div>
        <p class="mt-1.5 text-xs leading-relaxed text-gray-500 dark:text-dark-400">
          {{ t('groupEvaluations.admin.description') }}
        </p>
        <div v-if="configs.length" class="mt-3 flex flex-wrap items-center gap-2 text-xs">
          <span class="inline-flex items-center gap-1.5 rounded-full bg-gray-100 px-2.5 py-1 font-medium text-gray-700 dark:bg-dark-700 dark:text-gray-200">
            {{ t('groupEvaluations.admin.summaryTotal', { count: configs.length }) }}
          </span>
          <span class="inline-flex items-center gap-1.5 rounded-full bg-purple-50 px-2.5 py-1 font-medium text-purple-700 dark:bg-purple-900/25 dark:text-purple-300">
            <Icon name="key" size="xs" />
            {{ t('groupEvaluations.admin.summaryConfigured', { count: configuredCount }) }}
          </span>
          <span class="inline-flex items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-1 font-medium text-emerald-700 dark:bg-emerald-900/25 dark:text-emerald-300">
            <Icon name="eye" size="xs" />
            {{ t('groupEvaluations.admin.summaryPublic', { count: publicCount }) }}
          </span>
          <span class="inline-flex items-center gap-1.5 rounded-full bg-blue-50 px-2.5 py-1 font-medium text-blue-700 dark:bg-blue-900/25 dark:text-blue-300">
            <Icon name="clock" size="xs" />
            {{ t('groupEvaluations.admin.summaryAuto', { count: autoCount }) }}
          </span>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="configs.some(dirty)"
          type="button"
          class="btn btn-ghost btn-sm"
          :disabled="loading || saving"
          @click="load()"
        >
          {{ t('groupEvaluations.admin.discardReload') }}
        </button>
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          :disabled="loading || saving || configs.some(dirty)"
          @click="load()"
        >
          <Icon name="refresh" size="sm" />
          {{ t('common.refresh') }}
        </button>
      </div>
    </header>

    <!-- Global 60s/IP Rate Limit Guard Banner -->
    <div
      data-testid="rate-limit-banner"
      class="flex flex-wrap items-center justify-between gap-3 rounded-2xl border px-4 py-3 text-xs transition"
      :class="
        cooldownSeconds > 0
          ? 'border-amber-200 bg-amber-50/80 text-amber-800 dark:border-amber-800/60 dark:bg-amber-900/20 dark:text-amber-200'
          : 'border-gray-100 bg-white text-gray-600 shadow-sm ring-1 ring-gray-900/5 dark:border-dark-700 dark:bg-dark-800 dark:text-dark-300 dark:ring-dark-700'
      "
    >
      <div class="flex min-w-0 flex-wrap items-center gap-2">
        <span
          class="h-2 w-2 shrink-0 rounded-full"
          :class="cooldownSeconds > 0 ? 'bg-amber-500 animate-pulse' : 'bg-emerald-500'"
        />
        <strong class="font-semibold text-gray-900 dark:text-white">
          {{ t('groupEvaluations.admin.rateLimitTitle') }}
        </strong>
        <span class="text-gray-500 dark:text-dark-400">
          {{ t('groupEvaluations.admin.rateLimitDesc') }}
        </span>
      </div>
      <span
        class="shrink-0 rounded-full px-2.5 py-1 font-mono text-[11px] font-semibold tabular-nums"
        :class="
          cooldownSeconds > 0
            ? 'bg-amber-100 text-amber-800 dark:bg-amber-900/40 dark:text-amber-200'
            : 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
        "
      >
        {{
          cooldownSeconds > 0
            ? t('groupEvaluations.admin.rateLimitCooldown', { seconds: cooldownSeconds })
            : t('groupEvaluations.admin.rateLimitReady')
        }}
      </span>
    </div>

    <p
      v-if="error"
      class="rounded-2xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-800/50 dark:bg-red-900/20 dark:text-red-300"
      role="alert"
    >
      {{ error }}
    </p>

    <div
      v-if="loading && !configs.length"
      class="card flex min-h-[220px] items-center justify-center !rounded-3xl !border-0 text-sm text-gray-400 shadow-sm ring-1 ring-gray-900/5 dark:!bg-dark-800 dark:ring-dark-700"
    >
      <span class="animate-pulse">{{ t('common.loading') }}</span>
    </div>

    <div
      v-else-if="!configs.length"
      class="card !rounded-3xl !border-0 p-8 text-center text-sm text-gray-500 shadow-sm ring-1 ring-gray-900/5 dark:!bg-dark-800 dark:ring-dark-700"
    >
      {{ t('groupEvaluations.admin.noGroups') }}
    </div>

    <div
      v-else
      class="grid items-start gap-5 lg:grid-cols-[20rem_minmax(0,1fr)] xl:grid-cols-[22rem_minmax(0,1fr)]"
    >
      <!-- Left Master List (All Platforms Supported) -->
      <aside
        class="card flex flex-col overflow-hidden !rounded-3xl !border-0 shadow-sm ring-1 ring-gray-900/5 dark:!bg-dark-800 dark:ring-dark-700"
      >
        <div class="space-y-3 border-b border-gray-100 p-4 dark:border-dark-700">
          <div class="relative">
            <Icon
              name="search"
              size="sm"
              class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400"
            />
            <input
              v-model.trim="searchQuery"
              type="search"
              class="input !pl-9 !text-xs"
              :placeholder="t('groupEvaluations.admin.searchPlaceholder')"
              :aria-label="t('groupEvaluations.admin.searchPlaceholder')"
            />
          </div>
          <div class="tabs flex w-full" role="tablist">
            <button
              type="button"
              role="tab"
              class="tab flex-1 !px-2 !py-1 text-xs"
              :class="groupFilter === 'all' ? 'tab-active' : ''"
              :aria-selected="groupFilter === 'all'"
              @click="groupFilter = 'all'"
            >
              {{ t('groupEvaluations.admin.filterAll', { count: configs.length }) }}
            </button>
            <button
              type="button"
              role="tab"
              class="tab flex-1 !px-2 !py-1 text-xs"
              :class="groupFilter === 'configured' ? 'tab-active' : ''"
              :aria-selected="groupFilter === 'configured'"
              @click="groupFilter = 'configured'"
            >
              {{ t('groupEvaluations.admin.filterConfigured', { count: configuredCount }) }}
            </button>
            <button
              type="button"
              role="tab"
              class="tab flex-1 !px-2 !py-1 text-xs"
              :class="groupFilter === 'active' ? 'tab-active' : ''"
              :aria-selected="groupFilter === 'active'"
              @click="groupFilter = 'active'"
            >
              {{ t('groupEvaluations.admin.filterActive', { count: activeCount }) }}
            </button>
          </div>
        </div>

        <div class="max-h-[680px] divide-y divide-gray-100 overflow-y-auto dark:divide-dark-700/70">
          <p
            v-if="!filteredConfigs.length"
            class="px-4 py-10 text-center text-xs text-gray-400"
          >
            {{ t('groupEvaluations.admin.noMatchingGroups') }}
          </p>
          <button
            v-for="item in filteredConfigs"
            :key="item.group_id"
            type="button"
            data-testid="group-list-item"
            class="flex w-full flex-col gap-2 px-4 py-3.5 text-left transition focus:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary-500"
            :class="
              editingId === item.group_id
                ? 'bg-primary-50/70 dark:bg-primary-900/20'
                : 'hover:bg-gray-50/80 dark:hover:bg-dark-700/40'
            "
            @click="selectGroup(item.group_id)"
          >
            <div class="flex items-center justify-between gap-2">
              <div class="flex min-w-0 items-center gap-1.5">
                <span class="h-2 w-2 shrink-0 rounded-full" :class="groupDotClass(item)" />
                <strong class="truncate text-sm font-semibold text-gray-900 dark:text-white">
                  {{ item.group_name }}
                </strong>
                <span v-if="dirty(item)" class="shrink-0 text-xs font-bold text-amber-500" title="*">*</span>
              </div>
              <span
                v-if="item.summary?.latest_score != null"
                class="shrink-0 font-mono text-xs font-black tabular-nums"
                :class="listScoreClass(item)"
              >
                {{ t('groupEvaluations.scoreUnit', { score: item.summary.latest_score }) }}
              </span>
              <span v-else class="shrink-0 font-mono text-[11px] text-gray-400">
                #{{ item.group_id }}
              </span>
            </div>

            <div class="flex flex-wrap items-center gap-1.5 text-[11px]">
              <span class="rounded-md bg-gray-100 px-1.5 py-0.5 font-medium uppercase text-gray-600 dark:bg-dark-700 dark:text-gray-300">
                {{ item.group_platform }}
              </span>
              <span
                class="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 font-medium"
                :class="
                  item.enabled
                    ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/25 dark:text-emerald-300'
                    : 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-400'
                "
              >
                <Icon :name="item.enabled ? 'eye' : 'eyeOff'" size="xs" />
                {{ item.enabled ? t('groupEvaluations.publicBadge') : t('groupEvaluations.internalBadge') }}
              </span>
              <span
                v-if="item.running"
                class="inline-flex items-center rounded-md bg-blue-50 px-1.5 py-0.5 font-medium text-blue-700 dark:bg-blue-900/30 dark:text-blue-300"
              >
                {{ t('groupEvaluations.running') }}
              </span>
              <span
                v-else-if="item.automatic"
                class="inline-flex items-center rounded-md bg-blue-50/80 px-1.5 py-0.5 font-medium text-blue-700 dark:bg-blue-900/20 dark:text-blue-300"
              >
                {{ shortIntervalLabel(item.interval_seconds) }}
              </span>
            </div>

            <div class="flex items-center justify-between gap-2 text-[11px] text-gray-500 dark:text-dark-400">
              <span class="truncate font-mono">
                {{ item.model || t('groupEvaluations.neverRun') }}
              </span>
              <span class="shrink-0 tabular-nums">
                {{ t('groupEvaluations.admin.quotaUsage', { used: item.used_requests ?? 0, limit: item.daily_limit }) }}
              </span>
            </div>
          </button>
        </div>
      </aside>

      <!-- Right 3-Step Guided Configuration Panel -->
      <article
        v-if="activeConfig"
        :key="activeConfig.group_id"
        class="card overflow-hidden !rounded-3xl !border-0 shadow-sm ring-1 ring-gray-900/5 dark:!bg-dark-800 dark:ring-dark-700"
      >
        <header
          class="flex flex-wrap items-start justify-between gap-4 border-b border-gray-100 px-5 py-4 dark:border-dark-700 sm:px-6"
        >
          <div class="min-w-0 space-y-1">
            <div class="flex flex-wrap items-center gap-2">
              <h3 class="truncate text-base font-bold text-gray-900 dark:text-white">
                {{ activeConfig.group_name }}
              </h3>
              <span class="rounded-md bg-gray-100 px-2 py-0.5 font-mono text-xs text-gray-600 dark:bg-dark-700 dark:text-gray-300">
                #{{ activeConfig.group_id }} · {{ activeConfig.group_platform }}
              </span>
              <span
                class="inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-xs font-medium"
                :class="
                  activeConfig.enabled
                    ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
                    : 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
                "
              >
                <Icon :name="activeConfig.enabled ? 'eye' : 'eyeOff'" size="xs" />
                {{ activeConfig.enabled ? t('groupEvaluations.publicBadge') : t('groupEvaluations.internalBadge') }}
              </span>
            </div>
            <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-gray-500 dark:text-dark-400">
              <span>
                {{
                  activeConfig.running
                    ? t('groupEvaluations.running')
                    : activeConfig.last_run_at
                      ? t('groupEvaluations.lastChecked', { time: formatTime(activeConfig.last_run_at) })
                      : t('groupEvaluations.neverRun')
                }}
              </span>
              <span v-if="activeConfig.automatic && activeConfig.next_run_at && !activeConfig.running">
                · {{ t('groupEvaluations.nextRun', { time: formatTime(activeConfig.next_run_at) }) }}
              </span>
              <span class="tabular-nums">
                · {{ t('groupEvaluations.admin.quotaUsage', { used: activeConfig.used_requests ?? 0, limit: activeConfig.daily_limit }) }}
              </span>
            </div>
          </div>

          <button
            type="button"
            data-testid="view-results-btn"
            class="btn btn-secondary btn-sm"
            @click="selected = activeConfig"
          >
            <Icon name="chart" size="sm" />
            {{ t('groupEvaluations.viewResults') }}
          </button>
        </header>

        <div class="divide-y divide-gray-100 dark:divide-dark-700">
          <!-- Step 1: Target Gateway, Encrypted API Key & Model -->
          <section class="space-y-4 px-5 py-5 sm:px-6">
            <h4 class="text-xs font-bold tracking-wide text-gray-700 dark:text-gray-200">
              {{ t('groupEvaluations.admin.step1Title') }}
            </h4>

            <div class="grid gap-4 sm:grid-cols-2">
              <label class="block sm:col-span-2">
                <span class="input-label">{{ t('groupEvaluations.admin.baseUrl') }}</span>
                <input
                  v-model.trim="activeConfig.base_url"
                  data-testid="input-base-url"
                  class="input font-mono text-sm"
                  type="url"
                  maxlength="500"
                  :placeholder="
                    defaultBaseUrl
                      ? t('groupEvaluations.admin.baseUrlPlaceholder', { url: defaultBaseUrl })
                      : t('groupEvaluations.admin.baseUrlPlaceholderEmpty')
                  "
                  :disabled="saving"
                />
                <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
                  {{ t('groupEvaluations.admin.baseUrlHint') }}
                </p>
              </label>

              <div class="sm:col-span-2 space-y-2">
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <span class="input-label !mb-0">{{ t('groupEvaluations.admin.apiKey') }}</span>
                  <span
                    class="inline-flex items-center gap-1 rounded-full px-2 py-0.5 font-mono text-[11px] font-medium"
                    :class="
                      activeConfig.has_api_key
                        ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/25 dark:text-emerald-300'
                        : 'bg-amber-50 text-amber-700 dark:bg-amber-900/25 dark:text-amber-300'
                    "
                  >
                    <Icon name="lock" size="xs" />
                    {{
                      activeConfig.has_api_key
                        ? t('groupEvaluations.admin.apiKeySavedBadge', { masked: activeConfig.api_key_masked || '***' })
                        : t('groupEvaluations.admin.apiKeyUnsetBadge')
                    }}
                  </span>
                </div>
                <input
                  v-model="activeKeyDraft.apiKey"
                  data-testid="input-api-key"
                  class="input font-mono text-sm"
                  type="password"
                  autocomplete="new-password"
                  :placeholder="
                    activeConfig.has_api_key
                      ? t('groupEvaluations.admin.apiKeyPlaceholderSet')
                      : t('groupEvaluations.admin.apiKeyPlaceholderEmpty')
                  "
                  :disabled="saving || activeKeyDraft.clear"
                />
                <label
                  v-if="activeConfig.has_api_key"
                  class="inline-flex items-center gap-2 text-xs text-gray-600 dark:text-dark-300"
                >
                  <input
                    v-model="activeKeyDraft.clear"
                    type="checkbox"
                    class="rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                    :disabled="saving"
                    @change="onClearKeyToggle"
                  />
                  {{ t('groupEvaluations.admin.clearApiKey') }}
                </label>
              </div>

              <div class="sm:col-span-2">
                <label class="block">
                  <span class="input-label">{{ t('groupEvaluations.admin.model') }}</span>
                  <input
                    v-model.trim="activeConfig.model"
                    data-testid="input-model"
                    class="input font-mono text-sm"
                    type="text"
                    maxlength="200"
                    :placeholder="t('groupEvaluations.admin.modelPlaceholder')"
                    :disabled="saving"
                  />
                </label>
                <div
                  v-if="currentCandidateModels.length"
                  class="mt-2 flex flex-wrap items-center gap-1.5"
                >
                  <span class="text-xs text-gray-500 dark:text-dark-400">
                    {{ t('groupEvaluations.admin.candidateModels') }}
                  </span>
                  <button
                    v-for="candidate in currentCandidateModels"
                    :key="candidate"
                    type="button"
                    class="rounded-lg border px-2 py-0.5 font-mono text-xs transition"
                    :class="
                      activeConfig.model === candidate
                        ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-500 dark:bg-primary-900/30 dark:text-primary-300'
                        : 'border-gray-200 bg-gray-50 text-gray-700 hover:border-primary-300 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-200'
                    "
                    :disabled="saving"
                    @click="activeConfig.model = candidate"
                  >
                    {{ candidate }}
                  </button>
                </div>
              </div>

              <div>
                <span class="input-label">{{ t('groupEvaluations.admin.protocol') }}</span>
                <Select
                  v-model="activeConfig.protocol"
                  :options="protocolOptions"
                  :disabled="saving"
                  :aria-label="t('groupEvaluations.admin.protocol')"
                />
              </div>

              <label class="block">
                <span class="input-label">{{ t('groupEvaluations.admin.timeout') }}</span>
                <input
                  v-model.number="activeConfig.timeout_seconds"
                  data-testid="input-timeout"
                  class="input tabular-nums"
                  type="number"
                  min="10"
                  max="600"
                  step="1"
                  :disabled="saving"
                />
              </label>
            </div>
          </section>

          <!-- Step 2: Audit Presets (fast/standard/deep) or Custom 14 Sections & Switches -->
          <section class="space-y-4 px-5 py-5 sm:px-6">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <h4 class="text-xs font-bold tracking-wide text-gray-700 dark:text-gray-200">
                {{ t('groupEvaluations.admin.step2Title') }}
              </h4>
              <button
                type="button"
                data-testid="toggle-custom-sections-btn"
                class="text-xs font-semibold text-primary-600 hover:underline dark:text-primary-400"
                :disabled="saving"
                @click="toggleCustomMode(activeConfig)"
              >
                {{
                  isCustomMode(activeConfig)
                    ? t('groupEvaluations.admin.usePresetMode')
                    : t('groupEvaluations.admin.useCustomSections')
                }}
              </button>
            </div>

            <!-- 3 Preset Cards -->
            <div v-if="!isCustomMode(activeConfig)" class="grid gap-3 sm:grid-cols-3">
              <button
                v-for="preset in presetCards"
                :key="preset.id"
                type="button"
                :data-testid="`preset-card-${preset.id}`"
                class="flex flex-col gap-1.5 rounded-2xl border p-3.5 text-left transition"
                :class="
                  activeConfig.preset === preset.id
                    ? 'border-primary-500 bg-primary-50/60 ring-1 ring-primary-500/40 dark:border-primary-500 dark:bg-primary-900/20'
                    : 'border-gray-100 bg-gray-50/40 hover:border-gray-300 dark:border-dark-700 dark:bg-dark-900/20'
                "
                :disabled="saving"
                @click="selectPreset(activeConfig, preset.id)"
              >
                <div class="flex items-center justify-between gap-2">
                  <strong class="text-sm font-bold text-gray-900 dark:text-white">{{ preset.label }}</strong>
                  <span class="font-mono text-[11px] uppercase text-primary-600 dark:text-primary-400">{{ preset.id }}</span>
                </div>
                <p class="text-xs leading-relaxed text-gray-500 dark:text-dark-400">
                  {{ preset.desc }}
                </p>
              </button>
            </div>

            <!-- Custom 14 Sections Picker -->
            <div
              v-else
              class="space-y-3 rounded-2xl border border-gray-100 bg-gray-50/60 p-4 dark:border-dark-700 dark:bg-dark-900/30"
            >
              <div class="flex flex-wrap items-center justify-between gap-2">
                <p class="text-xs text-gray-500 dark:text-dark-400">
                  {{ t('groupEvaluations.admin.customSectionsHint') }}
                </p>
                <button
                  type="button"
                  data-testid="section-pill-all"
                  class="rounded-lg border px-2.5 py-1 text-xs font-semibold transition"
                  :class="
                    activeConfig.sections.includes('all')
                      ? 'border-primary-500 bg-primary-600 text-white'
                      : 'border-gray-200 bg-white text-gray-700 hover:border-primary-300 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200'
                  "
                  :disabled="saving"
                  @click="toggleAllSections(activeConfig)"
                >
                  {{ t('groupEvaluations.admin.selectAllSections') }}
                </button>
              </div>

              <div class="flex flex-wrap gap-2">
                <button
                  v-for="sec in EVALUATION_SECTIONS"
                  :key="sec.id"
                  type="button"
                  :data-testid="`section-pill-${sec.id}`"
                  class="inline-flex items-center gap-1.5 rounded-xl border px-2.5 py-1.5 text-xs transition"
                  :class="
                    activeConfig.sections.includes(sec.id)
                      ? 'border-primary-500 bg-primary-600 font-semibold text-white'
                      : 'border-gray-200 bg-white text-gray-700 hover:border-primary-300 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200'
                  "
                  :disabled="saving"
                  @click="toggleSection(activeConfig, sec.id)"
                >
                  <span>{{ t(`groupEvaluations.section.${sec.id}`) }}</span>
                  <span
                    class="rounded px-1 py-0.5 text-[10px]"
                    :class="
                      activeConfig.sections.includes(sec.id)
                        ? 'bg-white/20 text-white'
                        : 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-dark-300'
                    "
                  >
                    {{ t(`groupEvaluations.sectionTag.${sec.badge}`) }}
                  </span>
                </button>
              </div>

              <p
                v-if="thinkingOnlyInvalid(activeConfig)"
                data-testid="thinking-only-warning"
                class="rounded-xl bg-red-50 px-3 py-2 text-xs font-medium text-red-700 dark:bg-red-900/25 dark:text-red-300"
                role="alert"
              >
                {{ t('groupEvaluations.admin.thinkingOnlyInvalid') }}
              </p>
            </div>

            <!-- Feature Switches -->
            <div class="space-y-2">
              <div class="text-xs font-medium text-gray-600 dark:text-dark-300">
                {{ t('groupEvaluations.admin.switchesLabel') }}
              </div>
              <div class="grid gap-2 sm:grid-cols-2">
                <label class="flex items-center gap-2 rounded-xl border border-gray-100 bg-gray-50/50 px-3 py-2 text-xs dark:border-dark-700 dark:bg-dark-900/20">
                  <input v-model="activeConfig.conversation" type="checkbox" class="rounded border-gray-300 text-primary-600" :disabled="saving" />
                  <span>{{ t('groupEvaluations.admin.switchConversation') }}</span>
                </label>
                <label class="flex items-center gap-2 rounded-xl border border-gray-100 bg-gray-50/50 px-3 py-2 text-xs dark:border-dark-700 dark:bg-dark-900/20">
                  <input v-model="activeConfig.pelican" type="checkbox" class="rounded border-gray-300 text-primary-600" :disabled="saving" />
                  <span>{{ t('groupEvaluations.admin.switchPelican') }}</span>
                </label>
                <label
                  class="flex items-center gap-2 rounded-xl border border-gray-100 bg-gray-50/50 px-3 py-2 text-xs dark:border-dark-700 dark:bg-dark-900/20"
                  :class="isClaudeModel(activeConfig.model) ? '' : 'opacity-50'"
                >
                  <input
                    v-model="activeConfig.claude_deep"
                    type="checkbox"
                    class="rounded border-gray-300 text-primary-600"
                    :disabled="saving || !isClaudeModel(activeConfig.model)"
                  />
                  <span>{{ t('groupEvaluations.admin.switchClaudeDeep') }}</span>
                </label>
                <label
                  class="flex items-center gap-2 rounded-xl border border-gray-100 bg-gray-50/50 px-3 py-2 text-xs dark:border-dark-700 dark:bg-dark-900/20"
                  :class="isClaudeModel(activeConfig.model) ? '' : 'opacity-50'"
                >
                  <input
                    v-model="activeConfig.force_cache"
                    type="checkbox"
                    class="rounded border-gray-300 text-primary-600"
                    :disabled="saving || !isClaudeModel(activeConfig.model)"
                  />
                  <span>{{ t('groupEvaluations.admin.switchForceCache') }}</span>
                </label>
                <label class="flex items-center gap-2 rounded-xl border border-gray-100 bg-gray-50/50 px-3 py-2 text-xs dark:border-dark-700 dark:bg-dark-900/20 sm:col-span-2">
                  <input v-model="activeConfig.iq_vision_only" type="checkbox" class="rounded border-gray-300 text-primary-600" :disabled="saving" />
                  <span>{{ t('groupEvaluations.admin.switchIqVisionOnly') }}</span>
                </label>
              </div>
            </div>
          </section>

          <!-- Step 3: Visibility, Official Report Link & Scheduling -->
          <section class="space-y-4 px-5 py-5 sm:px-6">
            <h4 class="text-xs font-bold tracking-wide text-gray-700 dark:text-gray-200">
              {{ t('groupEvaluations.admin.step3Title') }}
            </h4>

            <div class="space-y-3">
              <div class="flex items-center justify-between gap-4 rounded-2xl border border-gray-100 bg-gray-50/50 px-4 py-3.5 dark:border-dark-700 dark:bg-dark-900/30">
                <div class="min-w-0">
                  <strong class="block text-sm font-semibold text-gray-900 dark:text-white">
                    {{ t('groupEvaluations.admin.enabled') }}
                  </strong>
                  <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
                    {{ t('groupEvaluations.admin.enabledHint') }}
                  </p>
                </div>
                <Toggle
                  v-model="activeConfig.enabled"
                  data-testid="toggle-enabled"
                  :disabled="saving"
                  :aria-label="t('groupEvaluations.admin.enabled')"
                />
              </div>

              <div class="flex items-center justify-between gap-4 rounded-2xl border border-gray-100 bg-gray-50/50 px-4 py-3.5 dark:border-dark-700 dark:bg-dark-900/30">
                <div class="min-w-0">
                  <strong class="block text-sm font-semibold text-gray-900 dark:text-white">
                    {{ t('groupEvaluations.admin.showReportLink') }}
                  </strong>
                  <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
                    {{ t('groupEvaluations.admin.showReportLinkHint') }}
                  </p>
                </div>
                <Toggle
                  v-model="activeConfig.show_report_link"
                  data-testid="toggle-show-report-link"
                  :disabled="saving"
                  :aria-label="t('groupEvaluations.admin.showReportLink')"
                />
              </div>

              <div class="rounded-2xl border border-gray-100 bg-gray-50/50 px-4 py-3.5 dark:border-dark-700 dark:bg-dark-900/30">
                <div class="flex items-center justify-between gap-4">
                  <div class="min-w-0">
                    <strong class="block text-sm font-semibold text-gray-900 dark:text-white">
                      {{ t('groupEvaluations.admin.automatic') }}
                    </strong>
                    <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
                      {{ t('groupEvaluations.admin.automaticHint') }}
                    </p>
                  </div>
                  <Toggle
                    v-model="activeConfig.automatic"
                    data-testid="toggle-automatic"
                    :disabled="saving"
                    :aria-label="t('groupEvaluations.admin.automatic')"
                  />
                </div>

                <div class="mt-3.5 grid gap-3 border-t border-gray-200/70 pt-3.5 dark:border-dark-700 sm:grid-cols-[12rem_minmax(0,1fr)] sm:items-end">
                  <label class="block">
                    <span class="input-label">{{ t('groupEvaluations.admin.interval') }}</span>
                    <input
                      v-model.number="activeConfig.interval_seconds"
                      data-testid="input-interval"
                      class="input tabular-nums"
                      type="number"
                      min="60"
                      max="86400"
                      step="1"
                      :disabled="saving"
                    />
                  </label>
                  <div class="flex flex-wrap items-center gap-1.5 pb-0.5">
                    <span class="mr-1 text-xs text-gray-500 dark:text-dark-400">
                      {{ t('groupEvaluations.admin.intervalPresets') }}
                    </span>
                    <button
                      v-for="preset in intervalPresets"
                      :key="preset.seconds"
                      type="button"
                      class="rounded-lg border px-2.5 py-1 text-xs font-medium transition"
                      :class="
                        activeConfig.interval_seconds === preset.seconds
                          ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-500 dark:bg-primary-900/30 dark:text-primary-300'
                          : 'border-gray-200 bg-white text-gray-600 hover:border-primary-300 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300'
                      "
                      :disabled="saving"
                      @click="activeConfig.interval_seconds = preset.seconds"
                    >
                      {{ preset.label }}
                    </button>
                  </div>
                </div>
              </div>

              <label class="block">
                <span class="input-label">{{ t('groupEvaluations.admin.dailyLimit') }}</span>
                <div class="grid gap-3 sm:grid-cols-[12rem_minmax(0,1fr)] sm:items-center">
                  <input
                    v-model.number="activeConfig.daily_limit"
                    data-testid="input-daily-limit"
                    class="input tabular-nums"
                    type="number"
                    min="1"
                    max="200"
                    step="1"
                    :disabled="saving"
                  />
                  <span class="text-xs text-gray-500 dark:text-dark-400">
                    {{ t('groupEvaluations.admin.quotaUsage', { used: activeConfig.used_requests ?? 0, limit: activeConfig.daily_limit }) }}
                  </span>
                </div>
                <p class="mt-1.5 text-xs text-gray-500 dark:text-dark-400">
                  {{ t('groupEvaluations.admin.budgetHint') }}
                </p>
              </label>
            </div>
          </section>

          <!-- Footer: Quick Run & Save Actions -->
          <footer class="flex flex-col gap-4 bg-gray-50/60 px-5 py-4 dark:bg-dark-900/30 sm:px-6">
            <div class="flex flex-wrap items-center justify-between gap-4">
              <div class="min-w-0">
                <h4 class="text-sm font-semibold text-gray-900 dark:text-white">
                  {{ t('groupEvaluations.admin.quickTestTitle') }}
                </h4>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
                  {{ quickRunHint(activeConfig) }}
                </p>
              </div>
              <div class="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  data-testid="run-fast-btn"
                  class="btn btn-secondary btn-sm"
                  :disabled="!canRun(activeConfig)"
                  :title="t('groupEvaluations.admin.savedConfigHint')"
                  @click="run(activeConfig, { preset: 'fast' })"
                >
                  <Icon name="bolt" size="sm" />
                  {{ t('groupEvaluations.admin.runFastOnce') }}
                </button>
                <button
                  type="button"
                  data-testid="run-saved-btn"
                  class="btn btn-secondary btn-sm"
                  :disabled="!canRun(activeConfig)"
                  :title="t('groupEvaluations.admin.savedConfigHint')"
                  @click="run(activeConfig)"
                >
                  <Icon name="play" size="sm" />
                  {{ t('groupEvaluations.admin.runNow') }}
                </button>
                <button
                  type="button"
                  data-testid="save-config-btn"
                  class="btn btn-primary btn-sm"
                  :disabled="saving || !dirty(activeConfig) || thinkingOnlyInvalid(activeConfig)"
                  @click="save(activeConfig)"
                >
                  <Icon name="check" size="sm" />
                  {{ t('groupEvaluations.admin.save') }}
                </button>
              </div>
            </div>
          </footer>
        </div>
      </article>
    </div>

    <GroupEvaluationDialog
      :show="selected !== null"
      :group-id="selected?.group_id ?? null"
      :group-name="selected?.group_name"
      admin
      @close="selected = null"
      @updated="refreshRuntime"
    />
    <TotpStepUpDialog :controller="stepUp" />
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  EVALUATION_SECTIONS,
  listEvaluationConfigs,
  runEvaluation,
  saveEvaluationConfig,
  type EvaluationConfig,
  type EvaluationConfigInput,
  type EvaluationPreset,
  type EvaluationRateLimit,
  type EvaluationSectionId,
  type RunEvaluationInput,
} from '@/api/groupEvaluations'
import { getModelAllowlistCandidates } from '@/api/admin/groups'
import type { GroupPlatform } from '@/types'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatBeijingDateTime } from '@/utils/beijingDateTime'
import { useAppStore } from '@/stores/app'
import { isStepUpBlocked, isStepUpCancelled, stepUpBlockReason, useStepUp } from '@/composables/useStepUp'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import Select from '@/components/common/Select.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import GroupEvaluationDialog from './GroupEvaluationDialog.vue'
import {
  evaluationDot,
  extractRetryAfterSeconds,
  isClaudeModel,
  resolveGroupEvaluationState,
  resolveScoreTier,
} from './evaluationHistory'

const { t, locale } = useI18n()
const appStore = useAppStore()
const configs = ref<EvaluationConfig[]>([])
const defaultBaseUrl = ref('')
const editingId = ref<number | null>(null)
const searchQuery = ref('')
const groupFilter = ref<'all' | 'configured' | 'active'>('all')
const selected = ref<EvaluationConfig | null>(null)
const snapshots = new Map<number, string>()
const candidateCache = reactive<Record<number, string[]>>({})
const keyDrafts = reactive<Record<number, { apiKey: string; clear: boolean }>>({})
const customModeMap = reactive<Record<number, boolean>>({})
const cooldownSeconds = ref(0)
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const stepUp = useStepUp()

let controller: AbortController | null = null
let runtimeController: AbortController | null = null
let poll: ReturnType<typeof setTimeout> | undefined
let cooldownTimer: ReturnType<typeof setInterval> | undefined
let alive = true

function ensureKeyDraft(groupId: number) {
  if (!keyDrafts[groupId]) {
    keyDrafts[groupId] = { apiKey: '', clear: false }
  }
  return keyDrafts[groupId]
}

function onClearKeyToggle() {
  if (activeKeyDraft.value.clear) {
    activeKeyDraft.value.apiKey = ''
  }
}

const activeConfig = computed(() => configs.value.find(config => config.group_id === editingId.value) ?? null)
const activeKeyDraft = computed(() =>
  activeConfig.value ? ensureKeyDraft(activeConfig.value.group_id) : { apiKey: '', clear: false },
)

const configuredCount = computed(() => configs.value.filter(c => c.has_api_key).length)
const publicCount = computed(() => configs.value.filter(c => c.enabled).length)
const autoCount = computed(() => configs.value.filter(c => c.automatic).length)
const activeCount = computed(() =>
  configs.value.filter(c => c.enabled || c.automatic || (c.has_api_key && Boolean(c.model.trim()))).length,
)

const filteredConfigs = computed(() => {
  const q = searchQuery.value.toLowerCase()
  return configs.value.filter(config => {
    if (groupFilter.value === 'configured' && !config.has_api_key) return false
    if (
      groupFilter.value === 'active' &&
      !(config.enabled || config.automatic || (config.has_api_key && Boolean(config.model.trim())))
    ) {
      return false
    }
    if (!q) return true
    return (
      config.group_name.toLowerCase().includes(q) ||
      config.group_platform.toLowerCase().includes(q) ||
      config.model.toLowerCase().includes(q) ||
      `#${config.group_id}`.includes(q) ||
      String(config.group_id) === q
    )
  })
})

const currentCandidateModels = computed(() =>
  activeConfig.value ? (candidateCache[activeConfig.value.group_id] ?? []).slice(0, 12) : [],
)

const protocolOptions = computed(() => [
  { value: 'auto', label: t('groupEvaluations.protocol.auto') },
  { value: 'openai', label: t('groupEvaluations.protocol.openai') },
  { value: 'anthropic', label: t('groupEvaluations.protocol.anthropic') },
  { value: 'chat', label: t('groupEvaluations.protocol.chat') },
])

const presetCards = computed<Array<{ id: Exclude<EvaluationPreset, ''>; label: string; desc: string }>>(() => [
  { id: 'fast', label: t('groupEvaluations.preset.fast'), desc: t('groupEvaluations.admin.presetFastDesc') },
  { id: 'standard', label: t('groupEvaluations.preset.standard'), desc: t('groupEvaluations.admin.presetStandardDesc') },
  { id: 'deep', label: t('groupEvaluations.preset.deep'), desc: t('groupEvaluations.admin.presetDeepDesc') },
])

const intervalPresets = computed(() => [
  { seconds: 600, label: t('groupEvaluations.admin.preset10m') },
  { seconds: 1800, label: t('groupEvaluations.admin.preset30m') },
  { seconds: 3600, label: t('groupEvaluations.admin.preset1h') },
  { seconds: 7200, label: t('groupEvaluations.admin.preset2h') },
  { seconds: 21600, label: t('groupEvaluations.admin.preset6h') },
  { seconds: 86400, label: t('groupEvaluations.admin.preset24h') },
])

function syncRateLimit(rateLimit?: EvaluationRateLimit | null) {
  let secs = Math.max(0, Math.ceil(rateLimit?.cooldown_seconds ?? 0))
  if (!secs && rateLimit?.next_allowed_at) {
    const remaining = Math.ceil((Date.parse(rateLimit.next_allowed_at) - Date.now()) / 1000)
    if (Number.isFinite(remaining) && remaining > 0) secs = remaining
  }
  setCooldown(secs)
}

function setCooldown(seconds: number) {
  cooldownSeconds.value = Math.max(0, Math.ceil(seconds))
  if (cooldownTimer) {
    clearInterval(cooldownTimer)
    cooldownTimer = undefined
  }
  if (cooldownSeconds.value > 0) {
    cooldownTimer = setInterval(() => {
      if (cooldownSeconds.value <= 1) {
        cooldownSeconds.value = 0
        if (cooldownTimer) {
          clearInterval(cooldownTimer)
          cooldownTimer = undefined
        }
      } else {
        cooldownSeconds.value -= 1
      }
    }, 1000)
  }
}

function isCustomMode(config: EvaluationConfig) {
  return Boolean(customModeMap[config.group_id]) || config.sections.length > 0
}

function toggleCustomMode(config: EvaluationConfig) {
  if (isCustomMode(config)) {
    customModeMap[config.group_id] = false
    config.sections = []
    if (!config.preset) config.preset = 'fast'
  } else {
    customModeMap[config.group_id] = true
    if (!config.sections.length) {
      config.sections = ['fingerprint', 'injection', 'cache', 'tools']
    }
  }
}

function selectPreset(config: EvaluationConfig, preset: Exclude<EvaluationPreset, ''>) {
  customModeMap[config.group_id] = false
  config.preset = preset
  config.sections = []
}

function toggleAllSections(config: EvaluationConfig) {
  if (config.sections.includes('all')) {
    config.sections = ['fingerprint', 'injection']
  } else {
    config.sections = ['all']
  }
}

function toggleSection(config: EvaluationConfig, sectionId: EvaluationSectionId) {
  const withoutAll = config.sections.filter(item => item !== 'all')
  if (withoutAll.includes(sectionId)) {
    config.sections = withoutAll.filter(item => item !== sectionId)
  } else {
    config.sections = [...withoutAll, sectionId]
  }
}

function thinkingOnlyInvalid(config: EvaluationConfig) {
  return (
    config.sections.length > 0 &&
    config.sections.every(sec => sec === 'thinking') &&
    !isClaudeModel(config.model)
  )
}

function effectiveBaseUrl(config: EvaluationConfig) {
  return config.base_url.trim() || defaultBaseUrl.value.trim()
}

function isValidHttpUrl(raw: string) {
  if (!raw) return false
  try {
    const u = new URL(raw)
    return (u.protocol === 'https:' || u.protocol === 'http:') && Boolean(u.hostname)
  } catch {
    return false
  }
}

function configInput(config: EvaluationConfig): EvaluationConfigInput {
  const draft = ensureKeyDraft(config.group_id)
  const useCustom = isCustomMode(config) && config.sections.length > 0
  return {
    revision: config.revision,
    enabled: config.enabled,
    automatic: config.automatic,
    interval_seconds: config.interval_seconds,
    daily_limit: config.daily_limit,
    base_url: config.base_url.trim(),
    api_key: draft.apiKey.trim() || undefined,
    clear_api_key: draft.clear || undefined,
    model: config.model.trim(),
    protocol: config.protocol || 'auto',
    timeout_seconds: config.timeout_seconds,
    preset: useCustom ? '' : config.preset || 'fast',
    sections: useCustom ? [...config.sections] : [],
    claude_deep: isClaudeModel(config.model) ? config.claude_deep : false,
    force_cache: isClaudeModel(config.model) ? config.force_cache : false,
    conversation: config.conversation,
    pelican: config.pelican,
    iq_vision_only: config.iq_vision_only,
    show_report_link: config.show_report_link,
  }
}

function snapshot(config: EvaluationConfig) {
  return JSON.stringify(configInput(config))
}

function dirty(config: EvaluationConfig) {
  const draft = ensureKeyDraft(config.group_id)
  if (draft.apiKey.trim() || draft.clear) return true
  return snapshots.get(config.group_id) !== snapshot(config)
}

function canRun(config: EvaluationConfig) {
  return (
    !saving.value &&
    !dirty(config) &&
    !config.running &&
    cooldownSeconds.value === 0 &&
    config.has_api_key &&
    Boolean(config.model.trim()) &&
    isValidHttpUrl(effectiveBaseUrl(config)) &&
    !thinkingOnlyInvalid(config)
  )
}

function quickRunHint(config: EvaluationConfig) {
  if (dirty(config)) return t('groupEvaluations.admin.unsavedRunHint')
  if (!config.has_api_key || !config.model.trim() || !isValidHttpUrl(effectiveBaseUrl(config))) {
    return t('groupEvaluations.admin.missingPlanRunHint')
  }
  if (cooldownSeconds.value > 0) {
    return t('groupEvaluations.admin.cooldownRunHint', { seconds: cooldownSeconds.value })
  }
  return t('groupEvaluations.admin.quickTestDesc')
}

function groupDotClass(config: EvaluationConfig) {
  return evaluationDot(resolveGroupEvaluationState(config), 'bg-gray-300 dark:bg-dark-600')
}

function listScoreClass(config: EvaluationConfig) {
  switch (resolveScoreTier(config.summary?.latest_score, config.summary?.latest_max)) {
    case 'high':
      return 'text-emerald-600 dark:text-emerald-400'
    case 'medium':
      return 'text-amber-600 dark:text-amber-400'
    case 'low':
      return 'text-red-600 dark:text-red-400'
    default:
      return 'text-gray-500'
  }
}

function shortIntervalLabel(seconds: number) {
  if (seconds >= 3600 && seconds % 3600 === 0) return t('groupEvaluations.intervalHours', { hours: seconds / 3600 })
  if (seconds >= 60 && seconds % 60 === 0) return t('groupEvaluations.intervalMinutes', { minutes: seconds / 60 })
  return t('groupEvaluations.intervalSecondsShort', { seconds })
}

function formatTime(value: string) {
  return formatBeijingDateTime(
    value,
    { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false },
    locale.value,
  )
}

function selectGroup(groupId: number) {
  editingId.value = groupId
  error.value = ''
}

function report(err: unknown) {
  if (isStepUpCancelled(err)) return
  const retryAfter = extractRetryAfterSeconds(err)
  if (retryAfter !== null) setCooldown(retryAfter)
  if (isStepUpBlocked(err)) {
    error.value =
      stepUpBlockReason(err) === 'STEP_UP_ADMIN_API_KEY_FORBIDDEN'
        ? t('stepUp.adminApiKeyForbidden')
        : t('stepUp.notEnabled')
  } else {
    error.value = extractApiErrorMessage(err, t('groupEvaluations.admin.failed'))
  }
}

async function fetchCandidates(groupId: number) {
  if (candidateCache[groupId]) return
  const target = configs.value.find(item => item.group_id === groupId)
  if (!target) return
  try {
    const models = await getModelAllowlistCandidates(groupId, target.group_platform as GroupPlatform)
    if (alive && Array.isArray(models) && models.length) {
      candidateCache[groupId] = models
    }
  } catch {
    // Optional convenience list; manual input always works.
  }
}

watch(editingId, id => {
  if (id !== null) void fetchCandidates(id)
})

async function load() {
  controller?.abort()
  const current = new AbortController()
  controller = current
  loading.value = true
  error.value = ''
  try {
    const result = await listEvaluationConfigs(current.signal)
    if (current.signal.aborted) return
    configs.value = result.items.map(item => ({
      ...item,
      sections: Array.isArray(item.sections) ? [...item.sections] : [],
    }))
    defaultBaseUrl.value = result.default_base_url || ''
    syncRateLimit(result.rate_limit)
    if (!configs.value.some(config => config.group_id === editingId.value)) {
      const preferred = configs.value.find(c => c.enabled || c.has_api_key) ?? configs.value[0]
      editingId.value = preferred?.group_id ?? null
    }
    snapshots.clear()
    configs.value.forEach(config => {
      keyDrafts[config.group_id] = { apiKey: '', clear: false }
      customModeMap[config.group_id] = config.sections.length > 0
      snapshots.set(config.group_id, snapshot(config))
    })
    clearTimeout(poll)
    if (configs.value.some(config => config.running)) poll = setTimeout(() => void refreshRuntime(), 3000)
  } catch (err) {
    if (!current.signal.aborted) report(err)
  } finally {
    if (controller === current) loading.value = false
  }
}

async function save(config: EvaluationConfig) {
  const input = configInput(config)
  const effectiveKey = Boolean(input.api_key) || (config.has_api_key && !input.clear_api_key)
  const requiresPlan = input.enabled || input.automatic
  if (
    !Number.isInteger(input.interval_seconds) ||
    input.interval_seconds < 60 ||
    input.interval_seconds > 86400 ||
    !Number.isInteger(input.timeout_seconds) ||
    input.timeout_seconds < 10 ||
    input.timeout_seconds > 600 ||
    !Number.isInteger(input.daily_limit) ||
    input.daily_limit < 1 ||
    input.daily_limit > 200 ||
    (input.base_url && !isValidHttpUrl(input.base_url)) ||
    thinkingOnlyInvalid(config) ||
    (requiresPlan && (!input.model || !effectiveKey || !isValidHttpUrl(effectiveBaseUrl(config))))
  ) {
    error.value = t('groupEvaluations.admin.invalid')
    return
  }

  saving.value = true
  error.value = ''
  try {
    const updated = await stepUp.run(() => saveEvaluationConfig(config.group_id, input))
    if (!alive) return
    Object.assign(config, {
      ...updated,
      sections: Array.isArray(updated.sections) ? [...updated.sections] : [],
    })
    keyDrafts[config.group_id] = { apiKey: '', clear: false }
    customModeMap[config.group_id] = config.sections.length > 0
    snapshots.set(config.group_id, snapshot(config))
    appStore.showSuccess(t('groupEvaluations.admin.saved'))
  } catch (err) {
    report(err)
  } finally {
    saving.value = false
  }
}

async function run(config: EvaluationConfig, options?: RunEvaluationInput) {
  if (!canRun(config)) return
  saving.value = true
  error.value = ''
  try {
    await stepUp.run(() => runEvaluation(config.group_id, options))
    if (!alive) return
    config.running = true
    setCooldown(60)
    appStore.showSuccess(t('groupEvaluations.admin.runAccepted'))
    selected.value = config
    void refreshRuntime()
  } catch (err) {
    report(err)
  } finally {
    saving.value = false
  }
}

async function refreshRuntime() {
  if (!alive || runtimeController) return
  clearTimeout(poll)
  const current = new AbortController()
  runtimeController = current
  try {
    const result = await listEvaluationConfigs(current.signal)
    if (current.signal.aborted) return
    defaultBaseUrl.value = result.default_base_url || defaultBaseUrl.value
    syncRateLimit(result.rate_limit)
    for (const config of configs.value) {
      const latest = result.items.find(item => item.group_id === config.group_id)
      if (latest) {
        Object.assign(config, {
          running: latest.running,
          last_run_at: latest.last_run_at,
          next_run_at: latest.next_run_at,
          used_requests: latest.used_requests,
          summary: latest.summary,
        })
      }
    }
    if (result.items.some(config => config.running)) poll = setTimeout(() => void refreshRuntime(), 3000)
  } catch (err) {
    if (!current.signal.aborted) report(err)
  } finally {
    if (runtimeController === current) runtimeController = null
  }
}

onMounted(() => void load())
onBeforeUnmount(() => {
  alive = false
  controller?.abort()
  runtimeController?.abort()
  clearTimeout(poll)
  if (cooldownTimer) clearInterval(cooldownTimer)
  stepUp.onCancel()
})
</script>
