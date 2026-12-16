import { describe, expect, it } from 'vitest'
import { videoExamples } from '../videoTutorial'

const example = {
  protocol: 'seedance' as const, endpoint: 'https://api.example.com', apiKey: 'YOUR_API_KEY',
  model: 'seedance-2.5-480p', prompt: '海浪', imageMode: false,
}

describe('customer video examples', () => {
  it('uses the native Seedance contract and the fixed model resolution', () => {
    const { curl, python } = videoExamples(example)
    expect(curl.models).toContain('"$BASE_URL/v1/models"')
    expect(curl.create).toContain('"$BASE_URL/api/v3/contents/generations/tasks"')
    expect(JSON.parse(curl.create.split("--data '")[1].slice(0, -1))).toEqual({
      model: example.model, content: [{ type: 'text', text: '海浪' }], duration: 5, ratio: '16:9', resolution: '480p',
    })
    expect(curl.status).toContain('/api/v3/contents/generations/tasks/$TASK_ID"')
    expect(curl.download).toContain('/api/v3/contents/generations/tasks/$TASK_ID/content"')
    expect(python).toContain('media != path + "/content"')
    expect(python).toContain('url, headers = media, {}')
    expect(python).not.toContain('/v1/videos')
    expect(videoExamples({ ...example, imageMode: true }).curl.create).toContain('"role": "first_frame"')
  })
  it('uses the Grok generation and authenticated download paths, with a mandatory 1.5 image', () => {
    const { curl, python } = videoExamples({ ...example, protocol: 'grok', model: 'grok-imagine-video-1.5' })
    expect(curl.create).toContain('"$BASE_URL/v1/videos/generations"')
    expect(JSON.parse(curl.create.split("--data '")[1].slice(0, -1))).toEqual({
      model: 'grok-imagine-video-1.5', prompt: '海浪', duration: 5, aspect_ratio: '16:9', resolution: '720p',
      image: { type: 'image_url', url: 'https://example.com/frame.jpg' },
    })
    expect(curl.status).toContain('/v1/videos/$TASK_ID"')
    expect(curl.download).toContain('/v1/videos/$TASK_ID/content"')
    expect(python).toContain('created.get("request_id")')
    expect(python).not.toContain('video_url')
    expect(python).toContain('task_id = sys.argv[1]')
  })
  it('escapes shell literals and leaves the model unset without matching permissions', () => {
    const { curl, python } = videoExamples({ ...example, apiKey: "a'b", model: '' })
    expect(curl.models).toContain("API_KEY='a'\\''b'")
    expect(curl.create).toContain('YOUR_MODEL_ID')
    expect(python).toContain('if payload["model"].startswith("YOUR_")')
  })
})
