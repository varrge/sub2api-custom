<template>
  <BaseDialog
    :show="show"
    :title="`${detail?.group.group_name || groupName} · ${t('groupEvaluations.title')}`"
    width="extra-wide"
    @close="handleClose"
  >
    <div class="space-y-4">
      <p
        v-if="error"
        class="rounded-2xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-800/50 dark:bg-red-900/20 dark:text-red-300"
        role="alert"
      >
        {{ error }}
      </p>

      <p
        v-if="loading && !detail"
        class="py-12 text-center text-sm text-gray-500"
        role="status"
      >
        {{ t('common.loading') }}
      </p>

      <template v-if="detail">
        <!-- Top Schedule, Model & Official Report Actions Bar -->
        <div
          class="flex flex-wrap items-center justify-between gap-2.5 rounded-2xl border border-gray-100 bg-gray-50/80 px-4 py-3 text-xs text-gray-600 dark:border-dark-700 dark:bg-dark-800/80 dark:text-dark-300"
        >
          <div class="flex flex-wrap items-center gap-2">
            <span class="inline-flex items-center gap-1.5 font-medium text-gray-700 dark:text-gray-200">
              <Icon name="clock" size="xs" />
              {{
                detail.group.automatic
                  ? intervalLabel(detail.group.interval_seconds)
                  : t('groupEvaluations.manualOnly')
              }}
            </span>
            <span
              v-if="detail.group.model"
              class="rounded-md bg-white px-2 py-0.5 font-mono text-[11px] text-gray-700 ring-1 ring-gray-200 dark:bg-dark-700 dark:text-gray-200 dark:ring-dark-600"
            >
              {{ detail.group.model }} · {{ detail.group.protocol || 'auto' }}
            </span>
            <span
              v-if="admin"
              class="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium"
              :class="
                detail.group.enabled
                  ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
                  : 'bg-gray-200/80 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
              "
            >
              <Icon :name="detail.group.enabled ? 'eye' : 'eyeOff'" size="xs" />
              {{ detail.group.enabled ? t('groupEvaluations.publicBadge') : t('groupEvaluations.internalBadge') }}
            </span>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <span
              v-if="detail.group.running"
              role="status"
              class="inline-flex items-center gap-1.5 rounded-full bg-blue-50 px-2.5 py-0.5 font-semibold text-blue-700 dark:bg-blue-900/30 dark:text-blue-300"
            >
              <span class="h-1.5 w-1.5 animate-pulse rounded-full bg-blue-500" />
              {{ t('groupEvaluations.running') }}
            </span>
            <span v-else-if="detail.group.automatic && detail.group.next_run_at" class="tabular-nums">
              {{ t('groupEvaluations.nextRun', { time: formatTime(detail.group.next_run_at) }) }}
            </span>
            <span v-else-if="detail.group.last_run_at" class="tabular-nums">
              {{ t('groupEvaluations.lastChecked', { time: formatTime(detail.group.last_run_at) }) }}
            </span>
          </div>
        </div>

        <p v-if="!records.length" class="py-12 text-center text-sm text-gray-500">
          {{ t('groupEvaluations.noResults') }}
        </p>

        <!-- Scheme B Split Layout: Left Timeline + Right Breakdown & Live Probes -->
        <div
          v-else
          class="grid items-start gap-4 lg:grid-cols-[17.5rem_minmax(0,1fr)]"
        >
          <!-- Left Column: Audit History Timeline with Score Delta -->
          <aside class="space-y-2.5">
            <div class="flex items-center justify-between px-1">
              <h4 class="text-xs font-bold text-gray-800 dark:text-gray-100">
                {{ t('groupEvaluations.timelineTitle') }}
              </h4>
              <span class="text-[11px] tabular-nums text-gray-500 dark:text-dark-400">
                {{ t('groupEvaluations.timelineCount', { count: records.length }) }}
              </span>
            </div>

            <div class="max-h-[540px] space-y-2 overflow-y-auto pr-1">
              <button
                v-for="(record, index) in records"
                :key="record.id"
                type="button"
                data-testid="audit-timeline-item"
                class="flex w-full flex-col gap-1.5 rounded-2xl border p-3 text-left transition focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500"
                :class="
                  selectedRecord?.id === record.id
                    ? 'border-primary-500 bg-primary-50/70 shadow-sm dark:border-primary-500 dark:bg-primary-900/20'
                    : 'border-gray-100 bg-white hover:border-gray-200 hover:bg-gray-50/70 dark:border-dark-700 dark:bg-dark-800/40 dark:hover:bg-dark-700/50'
                "
                :aria-pressed="selectedRecord?.id === record.id"
                @click="selectRecord(record.id)"
              >
                <div class="flex w-full items-center justify-between gap-2">
                  <div class="flex items-baseline gap-1.5">
                    <span
                      v-if="index === 0"
                      class="rounded bg-primary-100 px-1.5 py-0.5 text-[10px] font-semibold text-primary-700 dark:bg-primary-900/40 dark:text-primary-300"
                    >
                      {{ t('groupEvaluations.latestBadge') }}
                    </span>
                    <strong
                      class="font-mono text-sm font-black tabular-nums"
                      :class="recordScoreColorClass(record)"
                    >
                      {{
                        record.total_score != null
                          ? t('groupEvaluations.scoreRatio', { score: record.total_score, max: record.total_max || 100 })
                          : t(`groupEvaluations.status.${record.status}`)
                      }}
                    </strong>
                    <span
                      v-if="deltaFor(index) !== null"
                      class="font-mono text-[11px] font-semibold tabular-nums"
                      :class="deltaColorClass(deltaFor(index)!)"
                    >
                      {{ deltaFor(index)! >= 0 ? `▲${formatSignedDelta(deltaFor(index))}` : `▼${deltaFor(index)}` }}
                    </span>
                  </div>

                  <span
                    class="shrink-0 rounded-full px-2 py-0.5 text-[10px] font-semibold"
                    :class="statusBadgeClass(record.status)"
                  >
                    {{ t(`groupEvaluations.status.${record.status}`) }}
                  </span>
                </div>

                <div class="flex w-full items-center justify-between gap-2 text-[11px] text-gray-500 dark:text-dark-400">
                  <time class="truncate tabular-nums">{{ formatTime(record.created_at) }}</time>
                  <span class="shrink-0 rounded bg-gray-100 px-1.5 py-0.5 font-mono text-[10px] uppercase text-gray-600 dark:bg-dark-700 dark:text-gray-300">
                    {{ record.preset || (record.sections?.length ? 'custom' : 'all') }}
                  </span>
                </div>
              </button>
            </div>
          </aside>

          <!-- Right Column: Selected Audit Full Detail Panel -->
          <article
            v-if="selectedRecord"
            class="min-w-0 space-y-4 rounded-2xl border border-gray-100 bg-gray-50/40 p-4 dark:border-dark-700 dark:bg-dark-800/40 sm:p-5"
          >
            <!-- Record Header & Certificate Actions -->
            <div class="flex flex-wrap items-start justify-between gap-3 border-b border-gray-100 pb-3.5 dark:border-dark-700">
              <div class="min-w-0 space-y-1">
                <div class="flex flex-wrap items-center gap-2">
                  <span
                    class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-bold"
                    :class="statusBadgeClass(selectedRecord.status)"
                  >
                    {{ t(`groupEvaluations.status.${selectedRecord.status}`) }}
                  </span>
                  <span class="font-mono text-xs text-gray-600 dark:text-gray-300">
                    {{ selectedRecord.model }} · {{ selectedRecord.protocol || 'auto' }}
                  </span>
                  <span
                    v-if="selectedRecord.duration_ms > 0"
                    class="rounded-md bg-white px-2 py-0.5 font-mono text-[11px] tabular-nums text-gray-500 ring-1 ring-gray-200 dark:bg-dark-700 dark:text-gray-300 dark:ring-dark-600"
                  >
                    {{ formatEvaluationDuration(selectedRecord.duration_ms) }}
                  </span>
                </div>
                <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-gray-500 dark:text-dark-400">
                  <span class="tabular-nums">{{ formatTime(selectedRecord.created_at) }}</span>
                  <span v-if="selectedRecord.expires_at" class="tabular-nums">
                    · {{ t('groupEvaluations.expiresAt', { time: formatTime(selectedRecord.expires_at) }) }}
                  </span>
                </div>
              </div>

              <!-- Cert Verify & Official Report Links -->
              <div
                v-if="canShowReport"
                class="flex flex-wrap items-center gap-2"
              >
                <button
                  v-if="selectedRecord.report_id"
                  type="button"
                  data-testid="verify-cert-btn"
                  class="btn btn-secondary btn-sm !text-xs"
                  :disabled="verifying"
                  @click="verifySelected"
                >
                  <Icon name="shield" size="xs" />
                  {{ verifying ? t('groupEvaluations.verifyingCert') : t('groupEvaluations.verifyCert') }}
                </button>
                <a
                  v-if="selectedReportUrl"
                  data-testid="open-report-link"
                  :href="selectedReportUrl"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="btn btn-primary btn-sm !text-xs"
                >
                  <Icon name="externalLink" size="xs" />
                  {{ t('groupEvaluations.openReport') }}
                </a>
              </div>
            </div>

            <!-- Record Error Alert -->
            <p
              v-if="selectedRecord.error"
              class="rounded-xl border border-red-200 bg-red-50 px-3.5 py-2.5 text-xs text-red-700 dark:border-red-800/50 dark:bg-red-900/20 dark:text-red-300"
              role="status"
            >
              {{ selectedRecord.error }}
            </p>

            <!-- Hero Summary Strip: Main Score + Capability Sub-card + Token Inflation -->
            <div class="grid gap-3 md:grid-cols-3">
              <!-- Main Score -->
              <div class="flex items-center gap-3.5 rounded-2xl border border-gray-100 bg-white p-3.5 dark:border-dark-700 dark:bg-dark-800">
                <div class="relative inline-flex h-16 w-16 shrink-0 items-center justify-center">
                  <svg viewBox="0 0 60 60" class="h-full w-full -rotate-90" aria-hidden="true">
                    <circle cx="30" cy="30" r="24" fill="none" stroke-width="5" class="stroke-gray-200 dark:stroke-dark-700" />
                    <circle
                      cx="30"
                      cy="30"
                      r="24"
                      fill="none"
                      stroke-width="5"
                      stroke-linecap="round"
                      :stroke="heroRingColor"
                      :stroke-dasharray="HERO_CIRCUMFERENCE"
                      :stroke-dashoffset="heroDashOffset"
                      class="transition-all duration-300"
                    />
                  </svg>
                  <span class="absolute text-base font-black tabular-nums" :class="recordScoreColorClass(selectedRecord)">
                    {{ selectedRecord.total_score ?? '—' }}
                  </span>
                </div>
                <div class="min-w-0 space-y-0.5">
                  <div class="text-[11px] text-gray-500 dark:text-dark-400">
                    {{
                      selectedRecord.total_mode === 'ability'
                        ? t('groupEvaluations.modeAbility')
                        : t('groupEvaluations.modeChannel')
                    }}
                  </div>
                  <div class="flex items-baseline gap-1.5">
                    <strong class="text-sm font-bold text-gray-900 dark:text-white">
                      {{ t(`groupEvaluations.tier.${resolveScoreTier(selectedRecord.total_score, selectedRecord.total_max)}`) }}
                    </strong>
                    <span
                      v-if="selectedDelta !== null"
                      class="font-mono text-xs font-semibold tabular-nums"
                      :class="deltaColorClass(selectedDelta)"
                    >
                      ({{ formatSignedDelta(selectedDelta) }})
                    </span>
                  </div>
                  <p v-if="selectedRecord.verdict?.total?.reason" class="line-clamp-2 text-[11px] text-gray-500 dark:text-dark-400">
                    {{ selectedRecord.verdict.total.reason }}
                  </p>
                </div>
              </div>

              <!-- Capability Sub-card -->
              <div class="flex flex-col justify-between gap-2 rounded-2xl border border-gray-100 bg-white p-3.5 dark:border-dark-700 dark:bg-dark-800">
                <div class="flex items-center justify-between gap-2">
                  <span class="text-xs font-semibold text-gray-700 dark:text-gray-200">
                    {{ t('groupEvaluations.capabilityCard') }}
                  </span>
                  <strong class="font-mono text-sm font-black tabular-nums text-gray-900 dark:text-white">
                    {{
                      selectedCapabilityScore != null
                        ? t('groupEvaluations.scoreRatio', { score: selectedCapabilityScore, max: selectedCapabilityMax })
                        : '—'
                    }}
                  </strong>
                </div>
                <div class="grid grid-cols-2 gap-2 text-[11px]">
                  <div class="rounded-xl bg-gray-50 px-2.5 py-1.5 dark:bg-dark-900/50">
                    <span class="block text-gray-500 dark:text-dark-400">{{ t('groupEvaluations.iqScore') }}</span>
                    <strong class="font-mono text-xs text-gray-900 dark:text-white">
                      {{ selectedCapability?.iq_score ?? '—' }}
                    </strong>
                  </div>
                  <div class="rounded-xl bg-gray-50 px-2.5 py-1.5 dark:bg-dark-900/50">
                    <span class="block text-gray-500 dark:text-dark-400">{{ t('groupEvaluations.visionScore') }}</span>
                    <strong class="font-mono text-xs text-gray-900 dark:text-white">
                      {{ selectedCapability?.vision_score ?? '—' }}
                      <span
                        v-if="selectedCapability?.vision_read != null && selectedCapability?.vision_read_max != null"
                        class="font-normal text-gray-500 dark:text-dark-400"
                      >
                        ({{ selectedCapability.vision_read }}/{{ selectedCapability.vision_read_max }})
                      </span>
                    </strong>
                  </div>
                </div>
                <p
                  v-if="selectedCapability?.low_alert"
                  class="text-[11px] font-medium text-amber-600 dark:text-amber-400"
                >
                  {{ selectedCapability.note || t('groupEvaluations.capabilityLowAlert') }}
                </p>
              </div>

              <!-- Token Inflation & Certificate Meta -->
              <div class="flex flex-col justify-between gap-2 rounded-2xl border border-gray-100 bg-white p-3.5 dark:border-dark-700 dark:bg-dark-800">
                <div class="space-y-1">
                  <div class="flex items-center justify-between gap-2">
                    <span class="text-xs font-semibold text-gray-700 dark:text-gray-200">
                      {{ t('groupEvaluations.inflationLabel') }}
                    </span>
                    <span
                      v-if="selectedInflation?.status"
                      class="rounded-full px-2 py-0.5 text-[10px] font-semibold"
                      :class="
                        isHighInflationStatus(selectedInflation.status)
                          ? 'bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
                          : 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
                      "
                    >
                      {{
                        isHighInflationStatus(selectedInflation.status)
                          ? selectedInflation.status
                          : t('groupEvaluations.inflationNormal')
                      }}
                    </span>
                  </div>
                  <div class="font-mono text-xs tabular-nums text-gray-700 dark:text-gray-200">
                    {{
                      selectedInflation && (selectedInflation.input_inflation_pct != null || selectedInflation.output_inflation_pct != null)
                        ? t('groupEvaluations.inflationInputOutput', {
                            input: formatInflationPct(selectedInflation.input_inflation_pct),
                            output: formatInflationPct(selectedInflation.output_inflation_pct),
                          })
                        : '—'
                    }}
                  </div>
                </div>

                <div
                  v-if="canShowReport && selectedRecord.cert?.cert_no"
                  class="border-t border-gray-100 pt-2 text-[11px] text-gray-500 dark:border-dark-700 dark:text-dark-400"
                >
                  <div class="flex items-center gap-1 font-mono font-medium text-emerald-700 dark:text-emerald-300">
                    <Icon name="badge" size="xs" />
                    <span class="truncate">{{ selectedRecord.cert.cert_no }}</span>
                  </div>
                  <div v-if="issuerLabel" class="mt-0.5 truncate">
                    {{ t('groupEvaluations.certIssuer', { issuer: issuerLabel }) }}
                  </div>
                </div>
              </div>
            </div>

            <!-- Inline Certificate Verification Result -->
            <div
              v-if="verifyResult || verifyError"
              data-testid="verify-result-banner"
              class="rounded-2xl border px-4 py-3 text-xs"
              :class="verifyBannerClass"
              role="status"
            >
              <template v-if="verifyError">
                {{ verifyError }}
              </template>
              <template v-else-if="verifyResult">
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <strong class="font-semibold">
                    {{
                      verifyResult.tampered
                        ? t('groupEvaluations.verifyTampered')
                        : verifyResult.superseded
                          ? t('groupEvaluations.verifySuperseded', {
                              original: verifyResult.original_score ?? '—',
                              score: verifyResult.score ?? '—',
                            })
                          : verifyResult.verified
                            ? t('groupEvaluations.verifyPassed')
                            : verifyResult.error || t('groupEvaluations.verifyFailed')
                    }}
                  </strong>
                  <span v-if="verifyResult.cert_no" class="font-mono text-[11px] opacity-80">
                    {{ verifyResult.cert_no }}
                  </span>
                </div>
              </template>
            </div>

            <!-- Score Breakdown Bars (verdict.total.parts) -->
            <section v-if="totalParts.length" class="space-y-2.5 rounded-2xl border border-gray-100 bg-white p-4 dark:border-dark-700 dark:bg-dark-800">
              <h4 class="text-xs font-bold text-gray-900 dark:text-white">
                {{ t('groupEvaluations.partsTitle') }}
              </h4>
              <div class="space-y-2.5">
                <div v-for="part in totalParts" :key="part.key" class="space-y-1">
                  <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
                    <span class="font-medium text-gray-800 dark:text-gray-100">
                      {{ part.name }}
                      <span v-if="part.note" class="font-normal text-gray-500 dark:text-dark-400">
                        · {{ part.note }}
                      </span>
                    </span>
                    <span class="font-mono font-semibold tabular-nums text-gray-700 dark:text-gray-200">
                      {{ part.score }} / {{ part.max }}
                    </span>
                  </div>
                  <div class="h-2 w-full overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
                    <div
                      class="h-full rounded-full transition-all duration-300"
                      :class="partBarClass(part.status)"
                      :style="{ width: `${part.percent}%` }"
                    />
                  </div>
                </div>
              </div>
            </section>

            <!-- Live Probe Pipeline (probes[]) -->
            <section v-if="selectedRecord.probes?.length" class="space-y-2.5 rounded-2xl border border-gray-100 bg-white p-4 dark:border-dark-700 dark:bg-dark-800">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <h4 class="text-xs font-bold text-gray-900 dark:text-white">
                  {{ t('groupEvaluations.probesTitle') }}
                </h4>
                <span class="font-mono text-[11px] tabular-nums text-gray-500 dark:text-dark-400">
                  {{ t('groupEvaluations.probesCount', { done: completedProbeCount, total: selectedRecord.probes.length }) }}
                </span>
              </div>
              <div class="flex flex-wrap gap-2">
                <div
                  v-for="(probe, idx) in selectedRecord.probes"
                  :key="`${probe.id || idx}-${probe.status}`"
                  data-testid="probe-chip"
                  class="inline-flex items-center gap-2 rounded-xl border border-gray-100 bg-gray-50/70 px-3 py-1.5 text-xs dark:border-dark-700 dark:bg-dark-900/40"
                  :title="probe.error || undefined"
                >
                  <span class="font-medium text-gray-800 dark:text-gray-100">
                    {{ probeLabel(probe) }}
                  </span>
                  <span
                    class="rounded-full px-1.5 py-0.5 text-[10px] font-semibold"
                    :class="probeChipBadgeClass(probe.status)"
                  >
                    {{ probeStatusText(probe.status) }}
                  </span>
                  <span
                    v-if="probe.ms && probe.ms > 0"
                    class="font-mono text-[11px] tabular-nums text-gray-500 dark:text-dark-400"
                  >
                    {{ formatEvaluationDuration(probe.ms) }}
                  </span>
                </div>
              </div>
            </section>

            <!-- Categorized Section Conclusions Grid -->
            <section v-if="groupedSections.length" class="space-y-3 rounded-2xl border border-gray-100 bg-white p-4 dark:border-dark-700 dark:bg-dark-800">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <h4 class="text-xs font-bold text-gray-900 dark:text-white">
                  {{ t('groupEvaluations.sectionsTitle') }}
                </h4>
                <span class="text-[11px] text-gray-500 dark:text-dark-400">
                  {{ t('groupEvaluations.sectionsHint') }}
                </span>
              </div>

              <div v-for="bucket in groupedSections" :key="bucket.category" class="space-y-2">
                <div class="text-[11px] font-semibold text-gray-500 dark:text-dark-400">
                  {{ t(`groupEvaluations.category.${bucket.category}`) }}
                </div>
                <div class="grid gap-2 sm:grid-cols-2">
                  <div
                    v-for="item in bucket.items"
                    :key="item.id"
                    class="flex items-start justify-between gap-2 rounded-xl border border-gray-100 bg-gray-50/60 p-3 dark:border-dark-700 dark:bg-dark-900/30"
                  >
                    <div class="min-w-0 space-y-0.5">
                      <div class="text-xs font-semibold text-gray-900 dark:text-white">
                        {{ t(`groupEvaluations.section.${item.id}`) }}
                      </div>
                      <p v-if="item.brief" class="break-words text-[11px] text-gray-500 dark:text-dark-400">
                        {{ item.brief }}
                      </p>
                    </div>
                    <div class="shrink-0 space-y-1 text-right">
                      <span
                        class="inline-flex rounded-full px-2 py-0.5 text-[10px] font-semibold"
                        :class="sectionStateBadgeClass(item.state)"
                      >
                        {{ t(`groupEvaluations.probeState.${item.state}`) }}
                      </span>
                      <div
                        v-if="item.ms && item.ms > 0"
                        class="font-mono text-[10px] tabular-nums text-gray-400"
                      >
                        {{ formatEvaluationDuration(item.ms) }}
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </section>

            <!-- Optional Sandboxed Pelican SVG/HTML Preview -->
            <section
              v-if="pelicanPreview"
              class="space-y-2.5 rounded-2xl border border-gray-100 bg-white p-4 dark:border-dark-700 dark:bg-dark-800"
            >
              <div class="flex flex-wrap items-center justify-between gap-2">
                <h4 class="text-xs font-bold text-gray-900 dark:text-white">
                  {{ t('groupEvaluations.pelicanPreviewTitle') }}
                </h4>
                <button
                  type="button"
                  data-testid="expand-pelican-btn"
                  class="btn btn-secondary btn-sm !py-1 !text-xs"
                  @click="expandedPreview = true"
                >
                  <Icon name="externalLink" size="xs" />
                  {{ t('groupEvaluations.expandPreview') }}
                </button>
              </div>
              <iframe
                :key="selectedRecord.id"
                :srcdoc="pelicanPreview"
                sandbox=""
                referrerpolicy="no-referrer"
                :title="t('groupEvaluations.pelicanPreviewTitle')"
                class="h-[340px] w-full rounded-xl border border-gray-200 bg-white dark:border-dark-700"
              />
              <p class="text-[11px] text-gray-500 dark:text-dark-400">
                {{ t('groupEvaluations.staticPreview') }}
              </p>
            </section>
          </article>
        </div>

        <p class="rounded-2xl bg-blue-50/80 px-4 py-3 text-xs leading-relaxed text-blue-800 dark:bg-blue-900/20 dark:text-blue-200">
          {{ t('groupEvaluations.diagnosticNotice') }}
        </p>
      </template>
    </div>

    <template #footer>
      <div class="flex w-full flex-wrap items-center justify-between gap-3">
        <span class="text-xs text-gray-500">{{ t('groupEvaluations.readOnly') }}</span>
        <button type="button" class="btn btn-secondary" :disabled="loading" @click="load()">
          <Icon name="refresh" size="sm" />
          {{ t('common.refresh') }}
        </button>
      </div>
    </template>
  </BaseDialog>

  <!-- Fullscreen Pelican Preview Modal -->
  <BaseDialog
    :show="show && expandedPreview && Boolean(pelicanPreview)"
    :title="`${detail?.group.group_name || groupName} · ${t('groupEvaluations.pelicanPreviewTitle')}`"
    width="full"
    :z-index="60"
    close-on-click-outside
    @close="expandedPreview = false"
  >
    <div v-if="pelicanPreview" class="space-y-3">
      <div class="flex justify-end">
        <button
          type="button"
          class="btn btn-ghost btn-sm !py-1 !text-xs"
          @click="expandedPreview = false"
        >
          {{ t('groupEvaluations.closeExpand') }}
        </button>
      </div>
      <iframe
        data-testid="expanded-pelican-iframe"
        :srcdoc="pelicanPreview"
        sandbox=""
        referrerpolicy="no-referrer"
        :title="t('groupEvaluations.pelicanPreviewTitle')"
        class="h-[72vh] w-full rounded-2xl border border-gray-200 bg-white dark:border-dark-700"
      />
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import {
  getEvaluationDetail,
  verifyEvaluationRecord,
  type AdminEvaluationDetail,
  type EvaluationAuditRecord,
  type EvaluationDetail,
  type EvaluationGroup,
  type EvaluationProbe,
  type EvaluationSectionCategory,
  type VerifyReportResult,
} from '@/api/groupEvaluations'
import { formatBeijingDateTime } from '@/utils/beijingDateTime'
import {
  extractPelicanMarkup,
  extractSectionCards,
  extractTotalParts,
  formatEvaluationDuration,
  formatInflationPct,
  formatSignedDelta,
  isHighInflationStatus,
  recentEvaluationRecords,
  resolveScoreTier,
  safeExternalReportUrl,
  scoreDeltaAt,
  scorePercent,
  scoreRingStrokeColor,
  type ExtractedSectionCard,
} from './evaluationHistory'
import { buildSafePreview } from './safePreview'

const HERO_CIRCUMFERENCE = +(2 * Math.PI * 24).toFixed(2)
const CATEGORY_ORDER: EvaluationSectionCategory[] = ['authenticity', 'features', 'billing', 'capability']

const props = withDefaults(
  defineProps<{ show: boolean; groupId: number | null; groupName?: string; admin?: boolean }>(),
  { groupName: '', admin: false },
)
const emit = defineEmits<{ close: []; updated: [group: EvaluationGroup] }>()
const { t, locale } = useI18n()

const detail = ref<EvaluationDetail | AdminEvaluationDetail | null>(null)
const loading = ref(false)
const error = ref('')
const selectedRecordId = ref<number | null>(null)
const expandedPreview = ref(false)
const verifying = ref(false)
const verifyResult = ref<VerifyReportResult | null>(null)
const verifyError = ref('')

let controller: AbortController | null = null
let verifyController: AbortController | null = null
let poll: ReturnType<typeof setTimeout> | undefined

const records = computed(() => recentEvaluationRecords(detail.value?.records || []))
const selectedIndex = computed(() => {
  if (!records.value.length) return -1
  const idx = records.value.findIndex(item => item.id === selectedRecordId.value)
  return idx >= 0 ? idx : 0
})
const selectedRecord = computed<EvaluationAuditRecord | null>(() =>
  selectedIndex.value >= 0 ? records.value[selectedIndex.value] : null,
)
const selectedDelta = computed(() =>
  selectedIndex.value >= 0 ? scoreDeltaAt(records.value, selectedIndex.value) : null,
)

const canShowReport = computed(() =>
  Boolean(selectedRecord.value && (props.admin || detail.value?.group.show_report_link)),
)
const selectedReportUrl = computed(() =>
  canShowReport.value ? safeExternalReportUrl(selectedRecord.value?.report_url) : '',
)
const issuerLabel = computed(() => {
  const issuer = selectedRecord.value?.cert?.issuer?.trim()
  return issuer?.toLowerCase() === 'chanshui.dev' ? t('groupEvaluations.auditProvider') : issuer
})

const selectedCapability = computed(() => selectedRecord.value?.verdict?.capability || null)
const selectedCapabilityScore = computed(
  () => selectedRecord.value?.capability_score ?? selectedCapability.value?.score ?? null,
)
const selectedCapabilityMax = computed(
  () => selectedRecord.value?.capability_max ?? selectedCapability.value?.max ?? 100,
)
const selectedInflation = computed(() => selectedRecord.value?.verdict?.token_inflation || null)
const totalParts = computed(() => extractTotalParts(selectedRecord.value?.verdict))

const completedProbeCount = computed(() =>
  (selectedRecord.value?.probes || []).filter(p => {
    const s = (p.status || '').toLowerCase()
    return s === 'done' || s === 'passed' || s === 'ok' || s === 'skipped'
  }).length,
)

const groupedSections = computed(() => {
  if (!selectedRecord.value) return []
  const items = extractSectionCards(selectedRecord.value)
  return CATEGORY_ORDER.map(category => ({
    category,
    items: items.filter(item => item.category === category),
  })).filter(bucket => bucket.items.length > 0)
})

const pelicanPreview = computed(() => {
  const raw = extractPelicanMarkup(selectedRecord.value?.verdict)
  return raw ? buildSafePreview(raw) : ''
})

const heroRingColor = computed(() => {
  const rec = selectedRecord.value
  if (!rec) return '#9ca3af'
  const st = rec.status === 'running' || rec.status === 'queued' ? 'running' : rec.status === 'error' ? 'error' : 'healthy'
  return scoreRingStrokeColor(st, rec.total_score, rec.total_max)
})

const heroDashOffset = computed(() => {
  const pct = scorePercent(selectedRecord.value?.total_score, selectedRecord.value?.total_max)
  if (pct === null) return HERO_CIRCUMFERENCE
  return +(HERO_CIRCUMFERENCE * (1 - pct / 100)).toFixed(2)
})

const verifyBannerClass = computed(() => {
  if (verifyError.value || verifyResult.value?.tampered) {
    return 'border-red-200 bg-red-50 text-red-700 dark:border-red-800/50 dark:bg-red-900/20 dark:text-red-300'
  }
  if (verifyResult.value?.superseded) {
    return 'border-amber-200 bg-amber-50 text-amber-800 dark:border-amber-800/50 dark:bg-amber-900/20 dark:text-amber-300'
  }
  if (verifyResult.value?.verified) {
    return 'border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-800/50 dark:bg-emerald-900/20 dark:text-emerald-300'
  }
  return 'border-gray-200 bg-gray-50 text-gray-700 dark:border-dark-700 dark:bg-dark-800 dark:text-gray-300'
})

function deltaFor(index: number) {
  return scoreDeltaAt(records.value, index)
}

function deltaColorClass(delta: number) {
  if (delta > 0) return 'text-emerald-600 dark:text-emerald-400'
  if (delta < 0) return 'text-red-600 dark:text-red-400'
  return 'text-gray-400'
}

function recordScoreColorClass(record: EvaluationAuditRecord) {
  if (record.status === 'running' || record.status === 'queued') return 'text-blue-600 dark:text-blue-400'
  switch (resolveScoreTier(record.total_score, record.total_max)) {
    case 'high':
      return 'text-emerald-600 dark:text-emerald-400'
    case 'medium':
      return 'text-amber-600 dark:text-amber-400'
    case 'low':
      return 'text-red-600 dark:text-red-400'
    default:
      return record.status === 'error' ? 'text-red-600 dark:text-red-400' : 'text-gray-700 dark:text-gray-200'
  }
}

function statusBadgeClass(status: EvaluationAuditRecord['status']) {
  switch (status) {
    case 'done':
      return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
    case 'partial':
      return 'bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
    case 'running':
    case 'queued':
      return 'bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-300'
    case 'cancelled':
      return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
    default:
      return 'bg-red-50 text-red-700 dark:bg-red-900/30 dark:text-red-300'
  }
}

function partBarClass(status: 'pass' | 'warn' | 'fail' | 'neutral') {
  if (status === 'pass') return 'bg-emerald-500'
  if (status === 'warn') return 'bg-amber-500'
  if (status === 'fail') return 'bg-red-500'
  return 'bg-primary-500'
}

function probeLabel(probe: EvaluationProbe) {
  if (probe.name) return probe.name
  if (probe.id) {
    const key = `groupEvaluations.section.${probe.id}`
    const translated = t(key)
    return translated !== key ? translated : probe.id
  }
  return 'probe'
}

function probeChipBadgeClass(status?: string) {
  const s = (status || '').toLowerCase()
  if (s === 'done' || s === 'passed' || s === 'ok') {
    return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
  }
  if (s === 'running' || s === 'queued') {
    return 'bg-blue-50 text-blue-700 animate-pulse dark:bg-blue-900/30 dark:text-blue-300'
  }
  if (s === 'skipped') {
    return 'bg-gray-200/70 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
  }
  if (s === 'error' || s === 'failed') {
    return 'bg-red-50 text-red-700 dark:bg-red-900/30 dark:text-red-300'
  }
  return 'bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
}

function probeStatusText(status?: string) {
  const s = (status || '').toLowerCase()
  if (s === 'done' || s === 'passed' || s === 'ok') return t('groupEvaluations.probeState.pass')
  if (s === 'running' || s === 'queued') return t('groupEvaluations.probeState.running')
  if (s === 'skipped') return t('groupEvaluations.probeState.skip')
  if (s === 'error' || s === 'failed') return t('groupEvaluations.probeState.fail')
  return status || t('groupEvaluations.probeState.info')
}

function sectionStateBadgeClass(state: ExtractedSectionCard['state']) {
  switch (state) {
    case 'pass':
      return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
    case 'warn':
      return 'bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
    case 'fail':
      return 'bg-red-50 text-red-700 dark:bg-red-900/30 dark:text-red-300'
    case 'running':
      return 'bg-blue-50 text-blue-700 animate-pulse dark:bg-blue-900/30 dark:text-blue-300'
    default:
      return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
  }
}

function intervalLabel(seconds: number) {
  if (seconds >= 3600 && seconds % 3600 === 0) {
    return t('groupEvaluations.intervalHours', { hours: seconds / 3600 })
  }
  if (seconds >= 60 && seconds % 60 === 0) {
    return t('groupEvaluations.intervalMinutes', { minutes: seconds / 60 })
  }
  return t('groupEvaluations.intervalSummary', { seconds })
}

function formatTime(value: string) {
  return formatBeijingDateTime(
    value,
    { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false },
    locale.value,
  )
}

function selectRecord(id: number) {
  selectedRecordId.value = id
  expandedPreview.value = false
  verifyResult.value = null
  verifyError.value = ''
}

function handleClose() {
  expandedPreview.value = false
  emit('close')
}

function stop() {
  controller?.abort()
  controller = null
  verifyController?.abort()
  verifyController = null
  clearTimeout(poll)
  loading.value = false
  verifying.value = false
}

async function verifySelected() {
  if (!props.groupId || !selectedRecord.value || verifying.value) return
  verifyController?.abort()
  const current = new AbortController()
  verifyController = current
  verifying.value = true
  verifyResult.value = null
  verifyError.value = ''
  try {
    const res = await verifyEvaluationRecord(props.groupId, selectedRecord.value.id, props.admin, current.signal)
    if (!current.signal.aborted) verifyResult.value = res
  } catch {
    if (!current.signal.aborted) verifyError.value = t('groupEvaluations.verifyFailed')
  } finally {
    if (verifyController === current) verifying.value = false
  }
}

async function load() {
  if (!props.show || props.groupId === null) return
  clearTimeout(poll)
  controller?.abort()
  const current = new AbortController()
  controller = current
  loading.value = true
  error.value = ''
  try {
    const result = await getEvaluationDetail(props.groupId, props.admin, current.signal)
    if (current.signal.aborted) return
    detail.value = result
    if (
      selectedRecordId.value === null ||
      !result.records.some(item => item.id === selectedRecordId.value)
    ) {
      selectedRecordId.value = result.records[0]?.id ?? null
    }
    emit('updated', result.group)
    const activeRun =
      result.group.running ||
      result.records.some(item => item.status === 'queued' || item.status === 'running')
    if (activeRun) poll = setTimeout(() => void load(), 3000)
  } catch {
    if (!current.signal.aborted) {
      detail.value = null
      expandedPreview.value = false
      error.value = t('groupEvaluations.loadFailed')
    }
  } finally {
    if (controller === current) loading.value = false
  }
}

watch(
  () => [props.show, props.groupId, props.admin],
  () => {
    stop()
    detail.value = null
    selectedRecordId.value = null
    expandedPreview.value = false
    verifyResult.value = null
    verifyError.value = ''
    if (props.show) void load()
  },
  { immediate: true },
)
onBeforeUnmount(stop)
</script>
