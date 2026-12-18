import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import messages from '@/i18n/locales/en/channelMonitorV2'
import {
  EVALUATION_SECTIONS,
  type AdminEvaluationList,
  type EvaluationAuditRecord,
  type EvaluationConfig,
  type EvaluationDetail,
} from '@/api/groupEvaluations'
import GroupEvaluationDialog from '../GroupEvaluationDialog.vue'
import GroupEvaluationEntries from '../GroupEvaluationEntries.vue'
import GroupEvaluationSettingsPanel from '../GroupEvaluationSettingsPanel.vue'
import {
  emptyEvaluationSummary,
  extractSectionCards,
  extractTotalParts,
  recentEvaluationRecords,
  scoreDeltaAt,
} from '../evaluationHistory'
import { buildSafePreview, PREVIEW_CSP } from '../safePreview'

const api = vi.hoisted(() => ({
  listEvaluationGroups: vi.fn(),
  getEvaluationDetail: vi.fn(),
  listEvaluationConfigs: vi.fn(),
  saveEvaluationConfig: vi.fn(),
  runEvaluation: vi.fn(),
  verifyEvaluationRecord: vi.fn(),
  getModelAllowlistCandidates: vi.fn(),
  success: vi.fn(),
}))

vi.mock('@/api/groupEvaluations', async () => {
  const actual = await vi.importActual<typeof import('@/api/groupEvaluations')>('@/api/groupEvaluations')
  return {
    ...actual,
    listEvaluationGroups: api.listEvaluationGroups,
    getEvaluationDetail: api.getEvaluationDetail,
    listEvaluationConfigs: api.listEvaluationConfigs,
    saveEvaluationConfig: api.saveEvaluationConfig,
    runEvaluation: api.runEvaluation,
    verifyEvaluationRecord: api.verifyEvaluationRecord,
  }
})
vi.mock('@/api/admin/groups', () => ({
  default: { getModelAllowlistCandidates: api.getModelAllowlistCandidates },
  getModelAllowlistCandidates: api.getModelAllowlistCandidates,
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: api.success }) }))

function makeConfig(overrides: Partial<EvaluationConfig> = {}): EvaluationConfig {
  return {
    group_id: 7,
    group_name: 'Claude Flagship Group',
    group_platform: 'anthropic',
    revision: 2,
    enabled: true,
    automatic: true,
    interval_seconds: 3600,
    daily_limit: 24,
    used_requests: 3,
    base_url: '',
    has_api_key: true,
    api_key_masked: 'sk-a***9f2a',
    model: 'claude-sonnet-5',
    protocol: 'auto',
    timeout_seconds: 360,
    preset: 'standard',
    sections: [],
    claude_deep: true,
    force_cache: false,
    conversation: true,
    pelican: false,
    iq_vision_only: false,
    show_report_link: true,
    running: false,
    last_run_at: '2026-12-18T03:15:00Z',
    next_run_at: '2026-12-18T04:15:00Z',
    summary: {
      ...emptyEvaluationSummary(),
      total_runs: 2,
      completed_runs: 2,
      latest_status: 'done',
      latest_at: '2026-12-18T03:15:00Z',
      latest_mode: 'channel',
      latest_score: 96,
      latest_max: 100,
      previous_score: 91,
      latest_capability_score: 86,
      latest_capability_max: 100,
      latest_inflation_status: 'normal',
      latest_input_inflation_pct: 3.2,
      latest_output_inflation_pct: 4.1,
      latest_has_cert: true,
      latest_cert_no: 'CS-20261218-B6C1D0E2',
      latest_preset: 'standard',
      latest_report_url: 'https://chanshui.dev/history?id=b6c1d0e29f4a4780a1b2c3d4e5f60718',
    },
    ...overrides,
  }
}

function makeRecord(id: number, overrides: Partial<EvaluationAuditRecord> = {}): EvaluationAuditRecord {
  return {
    id,
    group_id: 7,
    audit_id: `audit-${id}`,
    report_id: `0123456789abcdef0123456789abcd${String(id).padStart(2, '0')}`,
    report_url: `https://chanshui.dev/history?id=0123456789abcdef0123456789abcd${String(id).padStart(2, '0')}`,
    status: 'done',
    model: 'claude-sonnet-5',
    protocol: 'auto',
    preset: 'standard',
    sections: ['fingerprint', 'injection', 'token_inflation'],
    skipped: [],
    total_mode: 'channel',
    total_score: 90 + (id % 10),
    total_max: 100,
    capability_score: 85,
    capability_max: 100,
    verdict: {
      total: {
        mode: 'channel',
        score: 90 + (id % 10),
        max: 100,
        parts: [
          { id: 'fingerprint', name: 'Model fingerprint', score: 25, max: 25, status: 'pass', note: '99.8%' },
          { id: 'cache', name: 'Prefix cache', score: 14, max: 15, status: 'pass', note: '94% hit' },
        ],
      },
      capability: {
        score: 85,
        max: 100,
        iq_score: 88,
        vision_score: 82,
        vision_read: 41,
        vision_read_max: 50,
      },
      fingerprint: { top_model: 'claude-sonnet-5', top_prob: 0.998 },
      token_inflation: { status: 'normal', input_inflation_pct: 3.2, output_inflation_pct: 4.1 },
    },
    probes: [
      { id: 'fingerprint', name: 'Model fingerprint', status: 'done', ms: 3120 },
      { id: 'token_inflation', name: 'Token inflation', status: 'done', ms: 14800 },
    ],
    cert: {
      cert_no: `CS-20261218-000000${String(id).padStart(2, '0')}`,
      sig: '0123456789abcdef',
      verify_url: `https://chanshui.dev/history?id=0123456789abcdef0123456789abcd${String(id).padStart(2, '0')}&verify=0123456789abcdef`,
      issuer: 'chanshui.dev',
    },
    error: '',
    duration_ms: 19200,
    expires_at: '2027-01-17T03:15:00Z',
    created_at: new Date(Date.UTC(2026, 11, 18, 0, id, 0)).toISOString(),
    updated_at: new Date(Date.UTC(2026, 11, 18, 0, id, 20)).toISOString(),
    ...overrides,
  }
}

function makeDetail(overrides: Partial<EvaluationDetail> = {}): EvaluationDetail {
  return {
    group: makeConfig(),
    records: Array.from({ length: 12 }, (_, idx) => makeRecord(idx + 1)),
    ...overrides,
  }
}

function makeAdminList(overrides: Partial<AdminEvaluationList> = {}): AdminEvaluationList {
  return {
    items: [
      makeConfig(),
      makeConfig({
        group_id: 9,
        group_name: 'DeepSeek Pool',
        group_platform: 'deepseek',
        enabled: false,
        automatic: false,
        has_api_key: false,
        api_key_masked: '',
        model: 'deepseek-reasoner',
        summary: emptyEvaluationSummary(),
      }),
    ],
    default_base_url: 'https://relay.example/v1',
    chanshui_base_url: 'https://chanshui.dev',
    rate_limit: { cooldown_seconds: 0, next_allowed_at: null },
    ...overrides,
  }
}

function globals() {
  return {
    plugins: [
      createI18n({
        legacy: false,
        locale: 'en',
        messages: { en: { ...messages, common: { refresh: 'Refresh', loading: 'Loading' } } },
      }),
    ],
    stubs: {
      BaseDialog: {
        props: ['show', 'title'],
        template: '<div v-if="show"><h3>{{ title }}</h3><slot/><slot name="footer"/></div>',
      },
      TotpStepUpDialog: {
        props: ['controller'],
        template: '<button v-if="controller.visible.value" data-testid="verify" @click="controller.onVerified()">Verify</button>',
      },
    },
  }
}

const wrappers: Array<{ unmount: () => void }> = []
afterEach(() => {
  wrappers.splice(0).forEach(wrapper => wrapper.unmount())
  vi.useRealTimers()
})

beforeEach(() => {
  vi.clearAllMocks()
  api.listEvaluationGroups.mockResolvedValue({ items: [makeConfig()] })
  api.getEvaluationDetail.mockResolvedValue(makeDetail())
  api.listEvaluationConfigs.mockResolvedValue(makeAdminList())
  api.saveEvaluationConfig.mockImplementation(async (id, input) => ({
    ...makeConfig({ group_id: id }),
    ...input,
    group_id: id,
    revision: input.revision + 1,
    has_api_key: Boolean(input.api_key) || !input.clear_api_key,
    api_key_masked: input.clear_api_key ? '' : 'sk-n***beef',
  }))
  api.runEvaluation.mockResolvedValue({ accepted: true })
  api.verifyEvaluationRecord.mockResolvedValue({
    verified: true,
    tampered: false,
    superseded: false,
    issuer: 'chanshui.dev',
    cert_no: 'CS-20261218-00000012',
    report_id: '0123456789abcdef0123456789abcd12',
    model: 'claude-sonnet-5',
    score: 92,
    original_score: null,
    mode: 'channel',
    scoring_version: 'v13',
    original_scoring_version: '',
    rescored_at: '',
    issued_at: '2026-12-18T00:12:00Z',
    expires_at: 1798804800,
    sig: '0123456789abcdef',
    verify_url: 'https://chanshui.dev/history?id=0123456789abcdef0123456789abcd12',
    status: 'done',
    error: '',
  })
  api.getModelAllowlistCandidates.mockResolvedValue(['claude-sonnet-5', 'gpt-6.3-astra'])
})

describe('evaluation history helpers & safe preview', () => {
  it('sorts newest first, bounds to 10 records, and computes score delta', () => {
    const sorted = recentEvaluationRecords([
      makeRecord(1, { total_score: 80 }),
      makeRecord(3, { total_score: 96 }),
      makeRecord(2, { total_score: 90 }),
    ])
    expect(sorted.map(r => r.id)).toEqual([3, 2, 1])
    expect(scoreDeltaAt(sorted, 0)).toBe(6)
    expect(scoreDeltaAt(sorted, 1)).toBe(10)
    expect(scoreDeltaAt(sorted, 2)).toBeNull()
  })

  it('sanitizes untrusted pelican SVG/HTML inside CSP sandbox', () => {
    const preview = buildSafePreview('<svg><script>alert(1)</script><a href="https://evil.test">x</a><text>Safe</text></svg>')
    expect(preview).toContain(PREVIEW_CSP)
    expect(preview).not.toContain('<script')
    expect(preview).not.toContain('evil.test')
    expect(preview).toContain('Safe')
  })

  it('extracts chanshui integrity.Part breakdown (contribution/coefficient) and new tokenizer/identity_signals cards', () => {
    const parts = extractTotalParts({
      total: {
        mode: 'channel',
        score: 88,
        max: 100,
        parts: [
          {
            key: 'fingerprint',
            label: '模型指纹归因',
            applicable: true,
            known: true,
            points: 100,
            max_points: 100,
            weight: 36,
            coefficient: 60,
            contribution: 60,
          },
          {
            key: 'gpt_official',
            label: 'GPT 官方协议',
            applicable: true,
            known: true,
            points: 7,
            max_points: 10,
            weight: 10,
            coefficient: 40,
            contribution: 28,
          },
          {
            key: 'thinking',
            label: '思维链回传',
            applicable: false,
            known: false,
            coefficient: 0,
            contribution: 0,
          },
        ],
      },
    })
    expect(parts).toHaveLength(2)
    expect(parts[0]).toMatchObject({ key: 'fingerprint', name: '模型指纹归因', score: 60, max: 60, percent: 100, status: 'pass' })
    expect(parts[1]).toMatchObject({ key: 'gpt_official', name: 'GPT 官方协议', score: 28, max: 40, percent: 70, status: 'warn' })

    const cards = extractSectionCards(
      makeRecord(99, {
        verdict: {
          tokenizer: { status: 'pass', summary: 'o200k_base matched' },
          identity_signals: { status: 'ok', summary: 'Official OpenAI headers' },
        },
        probes: [
          { id: 'tokenizer', status: 'done', ms: 420 },
          { id: 'identity_signals', status: 'done', ms: 610 },
        ],
      }),
    )
    expect(cards.map(c => c.id)).toContain('tokenizer')
    expect(cards.map(c => c.id)).toContain('identity_signals')
  })
})

describe('Scheme A status entries -> Scheme B detail dialog', () => {
  it('renders circular score, capability, inflation, and cert on status card and opens Scheme B detail dialog', async () => {
    const wrapper = mount(GroupEvaluationEntries, { global: globals() })
    wrappers.push(wrapper)
    await flushPromises()

    const cards = wrapper.findAll('[data-testid="evaluation-entry-card"]')
    expect(cards).toHaveLength(1)
    expect(cards[0].text()).toContain('Claude Flagship Group')
    expect(cards[0].text()).toContain('96')
    expect(cards[0].text()).toContain('+5')
    expect(cards[0].text()).toContain('Cap 86')
    expect(cards[0].text()).toContain('CS-20261218-B6C1D0E2')

    await cards[0].trigger('click')
    await flushPromises()

    expect(api.getEvaluationDetail).toHaveBeenCalledWith(7, false, expect.any(AbortSignal))
    // Bounded to latest 10 timeline entries
    const timeline = wrapper.findAll('[data-testid="audit-timeline-item"]')
    expect(timeline).toHaveLength(10)
    // Breakdown bars & probe chips rendered
    expect(wrapper.text()).toContain('Score breakdown')
    expect(wrapper.findAll('[data-testid="probe-chip"]').length).toBeGreaterThan(0)

    // Verify official HMAC certificate inline
    await wrapper.get('[data-testid="verify-cert-btn"]').trigger('click')
    await flushPromises()
    expect(api.verifyEvaluationRecord).toHaveBeenCalledWith(7, 12, false, expect.any(AbortSignal))
    expect(wrapper.get('[data-testid="verify-result-banner"]').text()).toContain('Official HMAC signature verified')
    expect(wrapper.get('[data-testid="open-report-link"]').attributes('href')).toContain('https://chanshui.dev/history?id=')
  })

  it('hides official report link and verify button when show_report_link is false for users', async () => {
    api.getEvaluationDetail.mockResolvedValue(
      makeDetail({
        group: makeConfig({ show_report_link: false }),
        records: [makeRecord(1, { report_id: '', report_url: '', cert: null })],
      }),
    )
    const wrapper = mount(GroupEvaluationDialog, {
      props: { show: true, groupId: 7, groupName: 'Private Cert Group', admin: false },
      global: globals(),
    })
    wrappers.push(wrapper)
    await flushPromises()

    expect(wrapper.find('[data-testid="verify-cert-btn"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="open-report-link"]').exists()).toBe(false)
  })

  it('renders sandboxed iframe when pelican section contains SVG artwork', async () => {
    api.getEvaluationDetail.mockResolvedValue(
      makeDetail({
        records: [
          makeRecord(5, {
            verdict: {
              total: { mode: 'channel', score: 94, max: 100 },
              pelican: { svg: '<svg><circle cx="10" cy="10" r="8"/></svg>' },
            },
          }),
        ],
      }),
    )
    const wrapper = mount(GroupEvaluationDialog, {
      props: { show: true, groupId: 7, admin: false },
      global: globals(),
    })
    wrappers.push(wrapper)
    await flushPromises()

    const iframe = wrapper.find('iframe')
    expect(iframe.exists()).toBe(true)
    expect(iframe.attributes('sandbox')).toBe('')
    await wrapper.get('[data-testid="expand-pelican-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="expanded-pelican-iframe"]').exists()).toBe(true)
  })
})

describe('Scheme A admin settings panel (all platforms + 60s rate limit guard)', () => {
  it('supports all platforms, enforces thinking-only non-claude guard, saves encrypted key, and syncs 429 cooldown', async () => {
    const wrapper = mount(GroupEvaluationSettingsPanel, { global: globals() })
    wrappers.push(wrapper)
    await flushPromises()

    expect(EVALUATION_SECTIONS).toHaveLength(16)
    expect(wrapper.get('[data-testid="rate-limit-banner"]').text()).toContain('Ready')

    // Select non-OpenAI DeepSeek group — fully configurable!
    const items = wrapper.findAll('[data-testid="group-list-item"]')
    expect(items).toHaveLength(2)
    await items[1].trigger('click')
    await flushPromises()
    expect(api.getModelAllowlistCandidates).toHaveBeenCalledWith(9, 'deepseek')

    // Switch to custom sections and select ONLY thinking -> warning & save disabled
    await wrapper.get('[data-testid="toggle-custom-sections-btn"]').trigger('click')
    for (const id of ['fingerprint', 'injection', 'cache', 'tools']) {
      await wrapper.get(`[data-testid="section-pill-${id}"]`).trigger('click')
    }
    await wrapper.get('[data-testid="section-pill-thinking"]').trigger('click')
    expect(wrapper.find('[data-testid="thinking-only-warning"]').exists()).toBe(true)
    expect((wrapper.get('[data-testid="save-config-btn"]').element as HTMLButtonElement).disabled).toBe(true)

    // Switch back to preset mode, enter a new key, and save
    await wrapper.get('[data-testid="toggle-custom-sections-btn"]').trigger('click')
    await wrapper.get('[data-testid="preset-card-fast"]').trigger('click')
    await wrapper.get('[data-testid="input-api-key"]').setValue('test-secret-value-12345')
    await wrapper.get('[data-testid="save-config-btn"]').trigger('click')
    await flushPromises()

    expect(api.saveEvaluationConfig).toHaveBeenCalledWith(
      9,
      expect.objectContaining({
        api_key: 'test-secret-value-12345',
        preset: 'fast',
        sections: [],
        model: 'deepseek-reasoner',
      }),
    )

    // Simulate HTTP 429 Retry-After on manual run -> updates global cooldown banner
    api.runEvaluation.mockRejectedValueOnce({
      status: 429,
      message: 'Rate limited',
      metadata: { retry_after_seconds: '42' },
    })
    await wrapper.get('[data-testid="run-fast-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="rate-limit-banner"]').text()).toContain('42s')
    expect((wrapper.get('[data-testid="run-fast-btn"]').element as HTMLButtonElement).disabled).toBe(true)
  })
})
