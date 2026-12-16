import { videoModelResolution, videoRequestBody, videoRequiresReference, videoTaskPaths, type VideoProtocol } from '@/api/videoGeneration'

interface VideoExampleOptions {
  protocol: VideoProtocol
  endpoint: string
  apiKey: string
  model: string
  prompt: string
  imageMode: boolean
}

const shellQuote = (text: string) => `'${text.replace(/'/g, "'\\''")}'`

export function videoExamples({ protocol, endpoint, apiKey, model, prompt, imageMode }: VideoExampleOptions) {
  const { create, tasks } = videoTaskPaths(protocol)
  const image = imageMode || videoRequiresReference(model)
  const body = videoRequestBody(protocol, {
    model: model || 'YOUR_MODEL_ID', prompt, duration: 5, aspectRatio: '16:9', resolution: videoModelResolution(model) || '720p',
  }, image ? 'https://example.com/frame.jpg' : undefined)
  const payload = JSON.stringify(body, null, 2)
  const auth = '-H "Authorization: Bearer $API_KEY"'
  const curl = {
    models: `BASE_URL=${shellQuote(endpoint || 'YOUR_BASE_URL')}
API_KEY=${shellQuote(apiKey)}
curl -sS "$BASE_URL/v1/models" \\
  ${auth}`,
    create: `curl -sS -X POST "$BASE_URL${create}" \\
  ${auth} \\
  -H 'Content-Type: application/json' \\
  --data ${shellQuote(payload)}`,
    status: `TASK_ID='YOUR_TASK_ID'
curl -sS "$BASE_URL${tasks}/$TASK_ID" \\
  ${auth}`,
    download: `curl -fSs "$BASE_URL${tasks}/$TASK_ID/content" \\
  ${auth} -o video.mp4`,
  }
  const python = `import sys
import time
from urllib.parse import quote
import requests

base = ${JSON.stringify(endpoint || 'YOUR_BASE_URL')}
key = ${JSON.stringify(apiKey)}
headers = {"Authorization": "Bearer " + key}
payload = ${payload}


def check(response):
    if not 200 <= response.status_code < 300:
        sys.exit(f"HTTP {response.status_code}: {response.text[:500]}")
    return response


def task_json(response):
    body = check(response).json()
    return body.get("data") if isinstance(body.get("data"), dict) else body


if not key or key.startswith("YOUR_") or not base.startswith(("https://", "http://")):
    sys.exit("Set your API key and base URL first.")
if len(sys.argv) > 1:
    task_id = sys.argv[1]
else:
    if payload["model"].startswith("YOUR_")${image ? ' or "https://example.com/" in str(payload)' : ''}:
        sys.exit("Replace the example values before submitting.")
    created = task_json(requests.post(base + "${create}", headers=headers,
                                      json=payload, timeout=90, allow_redirects=False))
    task_id = ${protocol === 'seedance' ? 'created.get("id")' : `(created.get("request_id") or created.get("id") or created.get("task_id")
               or (created.get("video") or {}).get("request_id"))`}
    if not task_id:
        sys.exit(f"Missing task ID: {created}")
print("Task ID:", task_id, flush=True)
path = "${tasks}/" + quote(task_id, safe="")
for _ in range(120):
    time.sleep(5)
    task = task_json(requests.get(base + path, headers=headers, timeout=60, allow_redirects=False))
    status = task.get("status", "").lower()
    print(status, flush=True)
    if status in ("succeeded", "done", "completed", "success"):
        break
    if status not in ("pending", "queued", "running", "processing", "in_progress"):
        sys.exit(f"Task stopped: {task}")
else:
    sys.exit(f"Resume with: python video.py {task_id}")

url = base + path + "/content"${protocol === 'seedance' ? `
media = (task.get("content") or {}).get("video_url", "")
if media != path + "/content":
    if not media.startswith("https://"):
        sys.exit("Check content.video_url before downloading.")
    url, headers = media, {}` : ''}
with requests.get(url, headers=headers, stream=True, timeout=120, allow_redirects=False) as video:
    check(video)
    media_type = video.headers.get("Content-Type", "").split(";")[0].lower()
    if not media_type.startswith("video/") and media_type not in (
        "application/octet-stream", "binary/octet-stream", "application/mp4", ""
    ):
        sys.exit(f"Unexpected download type: {media_type}")
    with open("video.mp4", "wb") as output:
        for chunk in video.iter_content(1024 * 1024):
            output.write(chunk)
print("Saved video.mp4")`
  return { curl, python }
}
