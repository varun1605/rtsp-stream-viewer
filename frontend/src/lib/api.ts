export type StreamStatus =
  | 'idle'
  | 'starting'
  | 'live'
  | 'stopping'
  | 'failed'
  | 'deleted'

export interface StreamInfo {
  id: string
  status: StreamStatus
}

export interface HealthInfo {
  status: 'ok'
}

export interface StreamRemoval {
  id: string
  status: 'deleted'
}

const streamStatuses = new Set<string>([
  'idle',
  'starting',
  'live',
  'stopping',
  'failed',
  'deleted',
])

export class ApiError extends Error {
  readonly code: string
  readonly status?: number

  constructor(
    message: string,
    code: string,
    status?: number,
  ) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.status = status
  }
}

const apiBaseUrl = import.meta.env.VITE_API_BASE_URL?.trim() ?? ''
const webSocketBaseUrl = import.meta.env.VITE_WS_BASE_URL?.trim() ?? ''
const requestTimeoutMs = 10_000

type Decoder<T> = (value: unknown) => T

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

function isStreamStatus(value: unknown): value is StreamStatus {
  return typeof value === 'string' && streamStatuses.has(value)
}

function parseHealth(value: unknown): HealthInfo {
  if (isRecord(value) && value.status === 'ok') return { status: 'ok' }
  throw new ApiError('The backend returned an unexpected health response.', 'invalid_response')
}

function parseStreamInfo(value: unknown): StreamInfo {
  if (
    isRecord(value) &&
    typeof value.id === 'string' &&
    isStreamStatus(value.status)
  ) {
    return { id: value.id, status: value.status }
  }
  throw new ApiError('The backend returned an unexpected stream response.', 'invalid_response')
}

function parseStreamList(value: unknown): StreamInfo[] {
  if (!isRecord(value) || !Array.isArray(value.streams)) {
    throw new ApiError('The backend returned an unexpected stream list.', 'invalid_response')
  }
  return value.streams.map(parseStreamInfo)
}

function parseStreamRemoval(value: unknown): StreamRemoval {
  if (
    isRecord(value) &&
    typeof value.id === 'string' &&
    value.status === 'deleted'
  ) {
    return { id: value.id, status: 'deleted' }
  }
  throw new ApiError('The backend returned an unexpected removal response.', 'invalid_response')
}

function getApiUrl(path: string): string {
  return `${apiBaseUrl.replace(/\/+$/, '')}${path}`
}

async function requestData<T>(
  path: string,
  decode: Decoder<T>,
  init: RequestInit = {},
  timeoutMs = requestTimeoutMs,
): Promise<T> {
  const controller = new AbortController()
  const timeoutId = window.setTimeout(
    () => controller.abort(),
    timeoutMs,
  )
  const abortRequest = () => controller.abort()
  init.signal?.addEventListener('abort', abortRequest, { once: true })

  try {
    const response = await fetch(getApiUrl(path), {
      ...init,
      signal: controller.signal,
    })
    let payload: unknown
    try {
      payload = await response.json()
    } catch {
      if (response.status >= 500) {
        throw new ApiError(
          'Could not reach the backend. Check that the Go server is running.',
          'backend_unavailable',
          response.status,
        )
      }
      throw new ApiError(
        'The backend returned an unreadable response.',
        'invalid_response',
        response.status,
      )
    }

    if (!response.ok) {
      const error = isRecord(payload) && isRecord(payload.error)
        ? payload.error
        : undefined
      const message =
        error && typeof error.message === 'string'
          ? error.message
          : 'The backend could not complete the request.'
      const code = error && typeof error.code === 'string' ? error.code : 'request_failed'
      throw new ApiError(message, code, response.status)
    }

    if (!isRecord(payload) || !('data' in payload)) {
      throw new ApiError('The backend returned an unexpected response.', 'invalid_response', response.status)
    }
    return decode(payload.data)
  } catch (error) {
    if (error instanceof ApiError) throw error
    if (init.signal?.aborted) throw error
    if (controller.signal.aborted) {
      throw new ApiError(
        'The backend did not respond in time. Check that the Go server is running.',
        'request_timeout',
      )
    }
    throw new ApiError(
      'Could not reach the backend. Check that the Go server is running.',
      'backend_unavailable',
    )
  } finally {
    window.clearTimeout(timeoutId)
    init.signal?.removeEventListener('abort', abortRequest)
  }
}

export function checkHealth(
  signal?: AbortSignal,
  timeoutMs = requestTimeoutMs,
): Promise<HealthInfo> {
  return requestData('/health', parseHealth, { signal }, timeoutMs)
}

export function registerStream(url: string): Promise<StreamInfo> {
  return requestData('/api/streams', parseStreamInfo, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ url }),
  })
}

export function listStreams(): Promise<StreamInfo[]> {
  return requestData('/api/streams', parseStreamList)
}

export function removeStream(id: string): Promise<StreamRemoval> {
  return requestData(
    `/api/streams/${encodeURIComponent(id)}`,
    parseStreamRemoval,
    { method: 'DELETE' },
  )
}

export function getStreamWebSocketUrl(id: string): string {
  const baseUrl = webSocketBaseUrl || apiBaseUrl || window.location.origin
  const url = new URL(baseUrl, window.location.origin)
  if (url.protocol === 'http:') url.protocol = 'ws:'
  else if (url.protocol === 'https:') url.protocol = 'wss:'
  else if (url.protocol !== 'ws:' && url.protocol !== 'wss:') {
    throw new ApiError('The WebSocket URL must use ws or wss.', 'invalid_websocket_url')
  }
  url.pathname = `/ws/streams/${encodeURIComponent(id)}`
  url.search = ''
  url.hash = ''
  return url.toString()
}
