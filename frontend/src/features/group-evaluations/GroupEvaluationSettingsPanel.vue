<template>
  <section class="mx-auto w-full max-w-6xl space-y-5 px-1 py-2 sm:px-2">
    <header
      class="card flex flex-wrap items-start justify-between gap-4 !rounded-3xl !border-0 p-5 shadow-sm ring-1 ring-gray-900/5 dark:!bg-dark-800 dark:ring-dark-700 sm:p-6"
    >
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-2.5">
          <span
            class="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-primary-50 text-primary-600 dark:bg-primary-900/30 dark:text-primary-400"
          >
            <Icon name="beaker" size="sm" />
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
            {{ t('groupEvaluations.admin.summarySupported', { count: supportedCount }) }}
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
      <!-- Left Master List -->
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
              :class="groupFilter === 'supported' ? 'tab-active' : ''"
              :aria-selected="groupFilter === 'supported'"
              @click="groupFilter = 'supported'"
            >
              {{ t('groupEvaluations.admin.filterSupported', { count: supportedCount }) }}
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

        <div class="max-h-[640px] divide-y divide-gray-100 overflow-y-auto dark:divide-dark-700/70">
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
                <span
                  class="h-2 w-2 shrink-0 rounded-full"
                  :class="groupDotClass(item)"
                />
                <strong class="truncate text-sm font-semibold text-gray-900 dark:text-white">
                  {{ item.group_name }}
                </strong>
                <span
                  v-if="dirty(item)"
                  class="shrink-0 text-xs font-bold text-amber-500"
                  title="*"
                >*</span>
              </div>
              <span class="shrink-0 font-mono text-[11px] text-gray-400">
                #{{ item.group_id }}
              </span>
            </div>

            <div class="flex flex-wrap items-center gap-1.5 text-[11px]">
              <span class="rounded-md bg-gray-100 px-1.5 py-0.5 font-medium uppercase text-gray-600 dark:bg-dark-700 dark:text-gray-300">
                {{ item.group_platform }}
              </span>
              <template v-if="isSupported(item)">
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
                  class="inline-flex items-center gap-1 rounded-md bg-blue-50 px-1.5 py-0.5 font-medium text-blue-700 dark:bg-blue-900/30 dark:text-blue-300"
                >
                  {{ t('groupEvaluations.running') }}
                </span>
                <span
                  v-else-if="item.automatic"
                  class="inline-flex items-center gap-1 rounded-md bg-blue-50/80 px-1.5 py-0.5 font-medium text-blue-700 dark:bg-blue-900/20 dark:text-blue-300"
                >
                  {{ shortIntervalLabel(item.interval_seconds) }}
                </span>
              </template>
              <span
                v-else
                class="rounded-md bg-amber-50 px-1.5 py-0.5 font-medium text-amber-700 dark:bg-amber-900/20 dark:text-amber-300"
              >
                {{ t('groupEvaluations.admin.unsupportedShort') }}
              </span>
            </div>

            <div
              v-if="isSupported(item)"
              class="flex items-center justify-between gap-2 text-[11px] text-gray-500 dark:text-dark-400"
            >
              <span class="truncate">{{ summaryHeadline(item) }}</span>
              <span class="shrink-0 tabular-nums">
                {{ t('groupEvaluations.admin.quotaUsage', { used: item.used_requests ?? 0, limit: item.daily_limit }) }}
              </span>
            </div>
          </button>
        </div>
      </aside>

      <!-- Right Detail Configuration & Quick Single-Test Panel -->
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
                v-if="isSupported(activeConfig)"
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
              <span v-if="isSupported(activeConfig)" class="tabular-nums">
                · {{ t('groupEvaluations.admin.quotaUsage', { used: activeConfig.used_requests ?? 0, limit: activeConfig.daily_limit }) }}
              </span>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              data-testid="view-results-btn"
              class="btn btn-secondary btn-sm"
              @click="selected = activeConfig"
            >
              <Icon name="chart" size="sm" />
              {{ t('groupEvaluations.viewResults') }}
            </button>
          </div>
        </header>

        <div class="divide-y divide-gray-100 dark:divide-dark-700">
          <!-- Unsupported Notice -->
          <div
            v-if="!isSupported(activeConfig)"
            class="bg-amber-50/80 px-5 py-4 text-sm text-amber-800 dark:bg-amber-900/20 dark:text-amber-200 sm:px-6"
          >
            {{ t('groupEvaluations.admin.unsupported') }}
          </div>

          <!-- Section 1: Visibility & Schedule (Decoupled Toggles) -->
          <section class="space-y-4 px-5 py-5 sm:px-6">
            <h4 class="text-xs font-semibold uppercase tracking-wider text-gray-400 dark:text-dark-400">
              {{ t('groupEvaluations.admin.visibilitySection') }}
            </h4>

            <div class="space-y-3">
              <div
                class="flex items-center justify-between gap-4 rounded-2xl border border-gray-100 bg-gray-50/50 px-4 py-3.5 dark:border-dark-700 dark:bg-dark-900/30"
              >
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
                  :disabled="saving || (!isSupported(activeConfig) && !activeConfig.enabled)"
                  :aria-label="t('groupEvaluations.admin.enabled')"
                />
              </div>

              <div
                class="rounded-2xl border border-gray-100 bg-gray-50/50 px-4 py-3.5 dark:border-dark-700 dark:bg-dark-900/30"
              >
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
                    :disabled="saving || (!isSupported(activeConfig) && !activeConfig.automatic)"
                    :aria-label="t('groupEvaluations.admin.automatic')"
                  />
                </div>

                <div class="mt-3.5 border-t border-gray-200/70 pt-3.5 dark:border-dark-700">
                  <div class="grid gap-3 sm:grid-cols-[12rem_minmax(0,1fr)] sm:items-end">
                    <label class="block">
                      <span class="input-label">{{ t('groupEvaluations.admin.interval') }}</span>
                      <input
                        v-model.number="activeConfig.interval_seconds"
                        data-testid="input-interval"
                        class="input tabular-nums"
                        type="number"
                        min="10"
                        max="86400"
                        step="1"
                        :disabled="saving || !isSupported(activeConfig)"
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
                        :disabled="saving || !isSupported(activeConfig)"
                        @click="applyIntervalPreset(activeConfig, preset.seconds)"
                      >
                        {{ preset.label }}
                      </button>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </section>

          <!-- Section 2: Check Types & Model Parameters -->
          <section class="space-y-4 px-5 py-5 sm:px-6">
            <h4 class="text-xs font-semibold uppercase tracking-wider text-gray-400 dark:text-dark-400">
              {{ t('groupEvaluations.admin.paramsSection') }}
            </h4>

            <div class="grid gap-3 sm:grid-cols-2">
              <div
                class="flex items-center justify-between gap-3 rounded-2xl border px-4 py-3.5 transition"
                :class="
                  activeConfig.candy_enabled
                    ? 'border-primary-200 bg-primary-50/40 dark:border-primary-800/60 dark:bg-primary-900/15'
                    : 'border-gray-100 bg-gray-50/40 dark:border-dark-700 dark:bg-dark-900/20'
                "
              >
                <div class="flex min-w-0 items-start gap-2.5">
                  <span class="mt-0.5 inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-amber-50 text-amber-600 dark:bg-amber-900/30 dark:text-amber-300">
                    <Icon name="beaker" size="sm" />
                  </span>
                  <div class="min-w-0">
                    <strong class="block text-sm font-semibold text-gray-900 dark:text-white">
                      {{ t('groupEvaluations.candy') }}
                    </strong>
                    <small class="mt-0.5 block text-xs text-gray-500 dark:text-dark-400">
                      {{ t('groupEvaluations.admin.candyDesc') }}
                    </small>
                  </div>
                </div>
                <Toggle
                  v-model="activeConfig.candy_enabled"
                  data-testid="toggle-candy"
                  :disabled="saving || !isSupported(activeConfig)"
                  :aria-label="t('groupEvaluations.candy')"
                />
              </div>

              <div
                class="flex items-center justify-between gap-3 rounded-2xl border px-4 py-3.5 transition"
                :class="
                  activeConfig.pelican_enabled
                    ? 'border-primary-200 bg-primary-50/40 dark:border-primary-800/60 dark:bg-primary-900/15'
                    : 'border-gray-100 bg-gray-50/40 dark:border-dark-700 dark:bg-dark-900/20'
                "
              >
                <div class="flex min-w-0 items-start gap-2.5">
                  <span class="mt-0.5 inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-purple-50 text-purple-600 dark:bg-purple-900/30 dark:text-purple-300">
                    <Icon name="sparkles" size="sm" />
                  </span>
                  <div class="min-w-0">
                    <strong class="block text-sm font-semibold text-gray-900 dark:text-white">
                      {{ t('groupEvaluations.pelican') }}
                    </strong>
                    <small class="mt-0.5 block text-xs text-gray-500 dark:text-dark-400">
                      {{ t('groupEvaluations.admin.pelicanDesc') }}
                    </small>
                  </div>
                </div>
                <Toggle
                  v-model="activeConfig.pelican_enabled"
                  data-testid="toggle-pelican"
                  :disabled="saving || !isSupported(activeConfig)"
                  :aria-label="t('groupEvaluations.pelican')"
                />
              </div>
            </div>

            <div class="grid gap-4 sm:grid-cols-2">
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
                    :disabled="saving || !isSupported(activeConfig)"
                  />
                </label>
                <div
                  v-if="currentCandidateModels.length && isSupported(activeConfig)"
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
                <span class="input-label">{{ t('groupEvaluations.admin.effort') }}</span>
                <Select
                  v-model="activeConfig.effort"
                  :options="effortOptions"
                  :disabled="saving || !isSupported(activeConfig)"
                  :aria-label="t('groupEvaluations.admin.effort')"
                />
              </div>

              <label class="block">
                <span class="input-label">{{ t('groupEvaluations.admin.runs') }}</span>
                <input
                  v-model.number="activeConfig.runs"
                  data-testid="input-runs"
                  class="input tabular-nums"
                  type="number"
                  min="1"
                  max="10"
                  step="1"
                  :disabled="saving || !isSupported(activeConfig) || !activeConfig.candy_enabled"
                />
              </label>

              <label class="block sm:col-span-2">
                <span class="input-label">{{ t('groupEvaluations.admin.dailyLimit') }}</span>
                <div class="grid gap-3 sm:grid-cols-[12rem_minmax(0,1fr)] sm:items-center">
                  <input
                    v-model.number="activeConfig.daily_limit"
                    data-testid="input-daily-limit"
                    class="input tabular-nums"
                    type="number"
                    min="1"
                    max="1000"
                    step="1"
                    :disabled="saving || !isSupported(activeConfig)"
                  />
                  <span class="text-xs text-gray-500 dark:text-dark-400">
                    {{ t('groupEvaluations.admin.cycleCost', { cost: cycleRequestCost(activeConfig) }) }}
                    ·
                    {{ t('groupEvaluations.admin.quotaUsage', { used: activeConfig.used_requests ?? 0, limit: activeConfig.daily_limit }) }}
                  </span>
                </div>
                <p class="mt-1.5 text-xs text-gray-500 dark:text-dark-400">
                  {{ t('groupEvaluations.admin.budgetHint') }}
                </p>
              </label>
            </div>
          </section>

          <!-- Section 3: Quick Single-Test & Save Footer -->
          <footer
            class="flex flex-col gap-4 bg-gray-50/60 px-5 py-4 dark:bg-dark-900/30 sm:px-6"
          >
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
                  data-testid="run-candy-btn"
                  class="btn btn-secondary btn-sm"
                  :disabled="!canQuickRun(activeConfig)"
                  :title="t('groupEvaluations.admin.savedConfigHint')"
                  @click="run(activeConfig, { kind: 'candy', runs: 1 })"
                >
                  <Icon name="beaker" size="sm" />
                  {{ t('groupEvaluations.admin.runCandyOnce') }}
                </button>
                <button
                  type="button"
                  data-testid="run-pelican-btn"
                  class="btn btn-secondary btn-sm"
                  :disabled="!canQuickRun(activeConfig)"
                  :title="t('groupEvaluations.admin.savedConfigHint')"
                  @click="run(activeConfig, { kind: 'pelican' })"
                >
                  <Icon name="sparkles" size="sm" />
                  {{ t('groupEvaluations.admin.runPelicanOnce') }}
                </button>
                <button
                  type="button"
                  data-testid="run-cycle-btn"
                  class="btn btn-secondary btn-sm"
                  :disabled="!canCycleRun(activeConfig)"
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
                  :disabled="saving || !dirty(activeConfig) || (!isSupported(activeConfig) && activeConfig.enabled)"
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
      :initial-kind="selectedKind"
      admin
      @close="selected = null; selectedKind = undefined"
      @updated="refreshRuntime"
    />
    <TotpStepUpDialog :controller="stepUp" />
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  listEvaluationConfigs,
  runEvaluation,
  saveEvaluationConfig,
  type EvaluationConfig,
  type EvaluationConfigInput,
  type EvaluationKind,
  type RunEvaluationInput,
} from '@/api/groupEvaluations'
import { getModelAllowlistCandidates } from '@/api/admin/groups'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatBeijingDateTime } from '@/utils/beijingDateTime'
import { useAppStore } from '@/stores/app'
import { isStepUpBlocked, isStepUpCancelled, stepUpBlockReason, useStepUp } from '@/composables/useStepUp'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import Select from '@/components/common/Select.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import GroupEvaluationDialog from './GroupEvaluationDialog.vue'
import { candyAccuracyPercent, evaluationDot, resolveGroupEvaluationState } from './evaluationHistory'

const { t, locale } = useI18n()
const appStore = useAppStore()
const configs = ref<EvaluationConfig[]>([])
const editingId = ref<number | null>(null)
const searchQuery = ref('')
const groupFilter = ref<'all' | 'supported' | 'active'>('all')
const selected = ref<EvaluationConfig | null>(null)
const selectedKind = ref<EvaluationKind>()
const snapshots = new Map<number, string>()
const candidateCache = reactive<Record<number, string[]>>({})
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const stepUp = useStepUp()
let controller: AbortController | null = null
let runtimeController: AbortController | null = null
let poll: ReturnType<typeof setTimeout> | undefined
let alive = true

const isSupported = (config: EvaluationConfig) => config.group_platform === 'openai'
const supportedCount = computed(() => configs.value.filter(isSupported).length)
const publicCount = computed(() => configs.value.filter(c => isSupported(c) && c.enabled).length)
const autoCount = computed(() => configs.value.filter(c => isSupported(c) && c.automatic).length)
const activeCount = computed(() =>
  configs.value.filter(c => isSupported(c) && (c.enabled || c.automatic || Boolean(c.model.trim()))).length,
)

const filteredConfigs = computed(() => {
  const q = searchQuery.value.toLowerCase()
  return configs.value.filter(config => {
    if (groupFilter.value === 'supported' && !isSupported(config)) return false
    if (groupFilter.value === 'active' && !(isSupported(config) && (config.enabled || config.automatic || Boolean(config.model.trim())))) {
      return false
    }
    if (!q) return true
    return config.group_name.toLowerCase().includes(q) || `#${config.group_id}`.includes(q) || String(config.group_id) === q
  })
})

const activeConfig = computed(() => configs.value.find(config => config.group_id === editingId.value) ?? null)
const currentCandidateModels = computed(() =>
  activeConfig.value ? (candidateCache[activeConfig.value.group_id] ?? []).slice(0, 12) : [],
)

const effortOptions = computed(() => [
  { value: 'low', label: t('groupEvaluations.admin.effortLow') },
  { value: 'medium', label: t('groupEvaluations.admin.effortMedium') },
  { value: 'high', label: t('groupEvaluations.admin.effortHigh') },
])

const intervalPresets = computed(() => [
  { seconds: 60, label: t('groupEvaluations.admin.preset1m') },
  { seconds: 300, label: t('groupEvaluations.admin.preset5m') },
  { seconds: 600, label: t('groupEvaluations.admin.preset10m') },
  { seconds: 1800, label: t('groupEvaluations.admin.preset30m') },
  { seconds: 3600, label: t('groupEvaluations.admin.preset1h') },
  { seconds: 21600, label: t('groupEvaluations.admin.preset6h') },
])

function formatTime(value: string) {
  return formatBeijingDateTime(
    value,
    { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false },
    locale.value,
  )
}

function shortIntervalLabel(seconds: number) {
  if (seconds >= 3600 && seconds % 3600 === 0) return t('groupEvaluations.intervalHours', { hours: seconds / 3600 })
  if (seconds >= 60 && seconds % 60 === 0) return t('groupEvaluations.intervalMinutes', { minutes: seconds / 60 })
  return t('groupEvaluations.intervalSecondsShort', { seconds })
}

function cycleRequestCost(config: EvaluationConfig) {
  return (config.candy_enabled ? Math.max(0, Number(config.runs) || 0) : 0) + (config.pelican_enabled ? 1 : 0)
}

function groupDotClass(config: EvaluationConfig) {
  if (!isSupported(config)) return 'bg-gray-300 dark:bg-dark-500'
  return evaluationDot(resolveGroupEvaluationState(config, true), config.enabled || config.automatic ? 'bg-primary-400' : 'bg-gray-300 dark:bg-dark-500')
}

function summaryHeadline(config: EvaluationConfig) {
  if (config.summary?.candy_errors) {
    return t('groupEvaluations.cardCandyFailures', {
      passed: config.summary.candy_passed, total: config.summary.candy_total, failed: config.summary.candy_errors,
    })
  }
  if (config.summary?.pelican_last_status === 'error') return t('groupEvaluations.cardPelicanError')
  const rate = candyAccuracyPercent(config.summary)
  if (rate !== null && config.summary) {
    return t('groupEvaluations.cardCandyMetric', {
      rate,
      passed: config.summary.candy_passed,
      total: config.summary.candy_evaluated,
    })
  }
  if (config.summary && config.summary.pelican_generated > 0) {
    return t('groupEvaluations.cardPelicanReady')
  }
  if (config.summary && (config.summary.candy_errors > 0 || config.summary.pelican_errors > 0)) {
    return t('groupEvaluations.health.error')
  }
  return t('groupEvaluations.health.idle')
}

function applyIntervalPreset(config: EvaluationConfig, seconds: number) {
  config.interval_seconds = seconds
}

function selectGroup(groupId: number) {
  editingId.value = groupId
  error.value = ''
}

function configInput(config: EvaluationConfig): EvaluationConfigInput {
  return {
    revision: config.revision,
    enabled: config.enabled,
    candy_enabled: config.candy_enabled,
    pelican_enabled: config.pelican_enabled,
    automatic: config.automatic,
    interval_seconds: config.interval_seconds,
    model: config.model,
    effort: config.effort,
    runs: config.runs,
    daily_limit: config.daily_limit,
  }
}

function snapshot(config: EvaluationConfig) {
  return JSON.stringify(configInput(config))
}

function dirty(config: EvaluationConfig) {
  return snapshots.get(config.group_id) !== snapshot(config)
}

function canQuickRun(config: EvaluationConfig) {
  return (
    !saving.value &&
    isSupported(config) &&
    !config.running &&
    !dirty(config) &&
    Boolean(config.model.trim())
  )
}

function canCycleRun(config: EvaluationConfig) {
  return canQuickRun(config) && (config.candy_enabled || config.pelican_enabled)
}

function quickRunHint(config: EvaluationConfig) {
  if (!isSupported(config)) return t('groupEvaluations.admin.unsupported')
  if (dirty(config)) return t('groupEvaluations.admin.unsavedRunHint')
  if (!config.model.trim()) return t('groupEvaluations.admin.missingModelRunHint')
  return t('groupEvaluations.admin.quickTestDesc')
}

function report(err: unknown) {
  if (isStepUpCancelled(err)) return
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
  if (!target || !isSupported(target)) return
  try {
    const models = await getModelAllowlistCandidates(groupId, 'openai')
    if (alive && Array.isArray(models) && models.length) {
      candidateCache[groupId] = models
    }
  } catch {
    // Optional convenience list: manual input remains fully functional when unavailable.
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
    configs.value = result.items
    if (!configs.value.some(config => config.group_id === editingId.value)) {
      const preferred = configs.value.find(isSupported) ?? configs.value[0]
      editingId.value = preferred?.group_id ?? null
    }
    snapshots.clear()
    configs.value.forEach(config => snapshots.set(config.group_id, snapshot(config)))
    clearTimeout(poll)
    if (configs.value.some(config => config.running)) poll = setTimeout(() => void refreshRuntime(), 3000)
  } catch (err) {
    if (!current.signal.aborted) report(err)
  } finally {
    if (controller === current) loading.value = false
  }
}

async function save(config: EvaluationConfig) {
  const model = config.model.trim()
  if ((config.enabled || config.automatic) && !isSupported(config)) {
    error.value = t('groupEvaluations.admin.unsupported')
    return
  }
  const requiresPlan = config.enabled || config.automatic
  const hasPlan = Boolean(model) && (config.candy_enabled || config.pelican_enabled)
  const cost = cycleRequestCost(config)
  if (
    !Number.isInteger(config.interval_seconds) ||
    config.interval_seconds < 10 ||
    config.interval_seconds > 86400 ||
    !Number.isInteger(config.runs) ||
    config.runs < 1 ||
    config.runs > 10 ||
    !Number.isInteger(config.daily_limit) ||
    config.daily_limit < 1 ||
    config.daily_limit > 1000 ||
    (requiresPlan && !hasPlan) ||
    ((requiresPlan || hasPlan) && cost > config.daily_limit)
  ) {
    error.value = t('groupEvaluations.admin.invalid')
    return
  }
  saving.value = true
  error.value = ''
  const input = configInput(config)
  try {
    const updated = await stepUp.run(() => saveEvaluationConfig(config.group_id, input))
    if (!alive) return
    Object.assign(config, updated)
    snapshots.set(config.group_id, snapshot(config))
    appStore.showSuccess(t('groupEvaluations.admin.saved'))
  } catch (err) {
    report(err)
  } finally {
    saving.value = false
  }
}

async function run(config: EvaluationConfig, options?: RunEvaluationInput) {
  if (dirty(config) || config.running || !isSupported(config) || !config.model.trim()) return
  if (!options?.kind && !config.candy_enabled && !config.pelican_enabled) return
  saving.value = true
  error.value = ''
  try {
    await stepUp.run(() => runEvaluation(config.group_id, options))
    if (!alive) return
    config.running = true
    selectedKind.value = options?.kind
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
  stepUp.onCancel()
})
</script>
