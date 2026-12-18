import { afterEach, describe, expect, it, vi } from 'vitest'
import { apiClient } from '../client'
import {
  getEvaluationDetail,
  listEvaluationConfigs,
  listEvaluationGroups,
  runEvaluation,
  saveEvaluationConfig,
  verifyEvaluationRecord,
  type EvaluationConfigInput,
} from '../groupEvaluations'

afterEach(() => vi.restoreAllMocks())

describe('group evaluation API contract', () => {
  it('uses shared authenticated client with GET-only user APIs and verify routes', async () => {
    const get = vi.spyOn(apiClient, 'get').mockResolvedValue({ data: { items: [] } })
    const signal = new AbortController().signal
    await listEvaluationGroups(signal)
    await getEvaluationDetail(9, false, signal)
    await getEvaluationDetail(9, true, signal)
    await listEvaluationConfigs(signal)
    await verifyEvaluationRecord(9, 42, false, signal)
    await verifyEvaluationRecord(9, 42, true, signal)
    expect(get.mock.calls).toEqual([
      ['/group-evaluations', { signal }],
      ['/group-evaluations/9', { signal }],
      ['/admin/group-evaluations/9', { signal }],
      ['/admin/group-evaluations', { signal }],
      ['/group-evaluations/9/records/42/verify', { signal }],
      ['/admin/group-evaluations/9/records/42/verify', { signal }],
    ])
  })

  it('separates configuration persistence from asynchronous execution', async () => {
    const put = vi.spyOn(apiClient, 'put').mockResolvedValue({ data: {} })
    const post = vi.spyOn(apiClient, 'post').mockResolvedValue({ data: { accepted: true } })
    const input: EvaluationConfigInput = {
      revision: 4,
      enabled: true,
      automatic: false,
      interval_seconds: 3600,
      daily_limit: 24,
      base_url: 'https://gateway.example/v1',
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
    }
    await saveEvaluationConfig(9, input)
    expect(put).toHaveBeenCalledWith('/admin/group-evaluations/9', input)
    expect(post).not.toHaveBeenCalled()
    expect(await runEvaluation(9)).toEqual({ accepted: true })
    expect(post).toHaveBeenCalledWith('/admin/group-evaluations/9/run')
    expect(await runEvaluation(9, { preset: 'fast' })).toEqual({ accepted: true })
    expect(post).toHaveBeenCalledWith('/admin/group-evaluations/9/run', { preset: 'fast' })
  })
})
