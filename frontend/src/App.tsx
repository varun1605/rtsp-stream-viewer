import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import {
  ApiError,
  checkHealth,
  registerStream,
  removeStream,
} from './lib/api'
import StreamCard from './features/streams/StreamCard'
import {
  getSuggestedCameraName,
  type DashboardStream,
} from './features/streams/types'
import type { PlayerConnectionStatus } from './features/streams/JSMpegStreamPlayer'

type BackendStatus = 'checking' | 'online' | 'offline'

interface DemoPreset {
  name: string
  url: string
}

const localDemoPresets: DemoPreset[] = [
  { name: 'Camera 1', url: 'rtsp://127.0.0.1:8554/camera1' },
  { name: 'Camera 2', url: 'rtsp://127.0.0.1:8554/camera2' },
  { name: 'Camera 3', url: 'rtsp://127.0.0.1:8554/camera3' },
]

function validateRtspUrl(value: string): string | null {
  try {
    const url = new URL(value)
    if (
      (url.protocol !== 'rtsp:' && url.protocol !== 'rtsps:') ||
      !url.hostname ||
      url.hash
    ) {
      return 'Enter a complete RTSP or RTSPS URL.'
    }
    return null
  } catch {
    return 'Enter a complete RTSP or RTSPS URL.'
  }
}

function getDemoPresets(): DemoPreset[] {
  const configuredUrls: string[] =
    import.meta.env.VITE_DEMO_STREAM_URLS?.split(',')
      .map((url) => url.trim())
      .filter(Boolean) ?? []

  if (configuredUrls.length > 0) {
    return configuredUrls
      .filter((url) => validateRtspUrl(url) === null)
      .map((url, index) => ({
        name: getSuggestedCameraName(url, index + 1),
        url,
      }))
  }
  return import.meta.env.DEV ? localDemoPresets : []
}

const demoPresets = getDemoPresets()

function getUserErrorMessage(error: unknown): string {
  if (!(error instanceof ApiError)) {
    return 'The stream request could not be completed. Please try again.'
  }
  switch (error.code) {
    case 'invalid_rtsp_url':
      return 'Enter a valid RTSP or RTSPS URL.'
    case 'source_not_allowed':
      return 'This RTSP source is not allowed by the backend policy.'
    case 'resource_limit':
      return 'The backend stream limit has been reached. Remove a stream before adding another.'
    case 'duplicate_stream':
      return 'This RTSP source is already registered on the backend.'
    case 'stream_start_failed':
    case 'stream_start_timeout':
      return 'The source could not be started. Check that the camera is reachable, then reconnect.'
    case 'backend_unavailable':
    case 'request_timeout':
      return 'The backend is unavailable. Check that the Go server is running, then try again.'
    default:
      return 'The backend could not complete this request. Please try again.'
  }
}

function App() {
  const [sourceUrl, setSourceUrl] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [streams, setStreams] = useState<DashboardStream[]>([])
  const [backendStatus, setBackendStatus] =
    useState<BackendStatus>('checking')
  const [isAdding, setIsAdding] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)
  const addingRef = useRef(false)

  const refreshBackendStatus = useCallback(async (signal?: AbortSignal) => {
    try {
      await checkHealth(signal)
      if (!signal?.aborted) setBackendStatus('online')
      return true
    } catch {
      if (!signal?.aborted) setBackendStatus('offline')
      return false
    }
  }, [])

  useEffect(() => {
    const controller = new AbortController()
    void checkHealth(controller.signal, 70_000).then(
      () => {
        if (!controller.signal.aborted) setBackendStatus('online')
      },
      () => {
        if (!controller.signal.aborted) setBackendStatus('offline')
      },
    )
    return () => controller.abort()
  }, [])

  async function addStream(urlValue: string, nameValue = '') {
    if (addingRef.current) return
    const normalizedUrl = urlValue.trim()
    const validationError = validateRtspUrl(normalizedUrl)
    if (validationError) {
      setFormError(validationError)
      return
    }
    if (streams.some((stream) => stream.sourceUrl === normalizedUrl)) {
      setFormError('This RTSP source is already on the dashboard.')
      return
    }

    addingRef.current = true
    setIsAdding(true)
    setFormError(null)
    try {
      const registered = await registerStream(normalizedUrl)
      setStreams((current) => [
        ...current,
        {
          id: registered.id,
          name:
            nameValue.trim() ||
            getSuggestedCameraName(normalizedUrl, current.length + 1),
          sourceUrl: normalizedUrl,
          status: 'connecting',
          errorMessage: null,
          connectionAttempt: 0,
        },
      ])
      setBackendStatus('online')
      setSourceUrl('')
      setDisplayName('')
    } catch (error) {
      setFormError(getUserErrorMessage(error))
      void refreshBackendStatus()
    } finally {
      addingRef.current = false
      setIsAdding(false)
    }
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void addStream(sourceUrl, displayName)
  }

  const handlePlayerStatusChange = useCallback(
    (streamId: string, status: PlayerConnectionStatus) => {
      setStreams((current) =>
        current.map((stream) =>
          stream.id === streamId
            ? {
                ...stream,
                status,
                errorMessage: status === 'live' ? null : stream.errorMessage,
              }
            : stream,
        ),
      )
    },
    [],
  )

  const handlePlayerError = useCallback(
    (streamId: string, message: string) => {
      setStreams((current) =>
        current.map((stream) =>
          stream.id === streamId
            ? { ...stream, errorMessage: message }
            : stream,
        ),
      )
      void refreshBackendStatus()
    },
    [refreshBackendStatus],
  )

  const handleTogglePlayback = useCallback((streamId: string) => {
    setStreams((current) =>
      current.map((stream) => {
        if (stream.id !== streamId || stream.status === 'removing') {
          return stream
        }
        if (stream.status === 'live' || stream.status === 'connecting') {
          return { ...stream, status: 'paused', errorMessage: null }
        }
        return {
          ...stream,
          status: 'connecting',
          errorMessage: null,
          connectionAttempt: stream.connectionAttempt + 1,
        }
      }),
    )
  }, [])

  const handleReconnect = useCallback((streamId: string) => {
    setStreams((current) =>
      current.map((stream) =>
        stream.id === streamId && stream.status !== 'removing'
          ? {
              ...stream,
              status: 'connecting',
              errorMessage: null,
              connectionAttempt: stream.connectionAttempt + 1,
            }
          : stream,
      ),
    )
  }, [])

  const handleRemove = useCallback(
    async (streamId: string) => {
      setStreams((current) =>
        current.map((stream) =>
          stream.id === streamId
            ? { ...stream, status: 'removing', errorMessage: null }
            : stream,
        ),
      )
      try {
        await removeStream(streamId)
        setStreams((current) =>
          current.filter((stream) => stream.id !== streamId),
        )
        setBackendStatus('online')
      } catch (error) {
        setStreams((current) =>
          current.map((stream) =>
            stream.id === streamId
              ? {
                  ...stream,
                  status: 'error',
                  errorMessage: `${getUserErrorMessage(error)} The registration remains; try removing it again.`,
                }
              : stream,
          ),
        )
        void refreshBackendStatus()
      }
    },
    [refreshBackendStatus],
  )

  const totalCount = streams.length
  const liveCount = streams.filter((stream) => stream.status === 'live').length
  const pausedCount = streams.filter(
    (stream) => stream.status === 'paused',
  ).length
  const errorCount = streams.filter(
    (stream) =>
      stream.status === 'error' || stream.status === 'disconnected',
  ).length

  const backendLabel = {
    checking: 'Checking backend',
    online: 'Backend online',
    offline: 'Backend offline',
  }[backendStatus]

  return (
    <main className="min-h-screen bg-slate-950 text-slate-100">
      <header className="border-b border-slate-800 bg-slate-950">
        <div className="mx-auto flex max-w-7xl items-center justify-between gap-4 px-5 py-4 sm:px-8">
          <div className="flex min-w-0 items-center gap-3">
            <div
              aria-hidden="true"
              className="grid size-10 shrink-0 place-items-center rounded-lg border border-blue-900/70 bg-blue-950/50 text-blue-300"
            >
              <CameraIcon />
            </div>
            <div className="min-w-0">
              <p className="text-sm font-semibold tracking-wide text-white">
                StreamView
              </p>
              <p className="truncate text-xs text-slate-400">
                RTSP Stream Viewer
              </p>
            </div>
          </div>
          <div
            aria-live="polite"
            className="flex shrink-0 items-center gap-2 text-xs text-slate-300"
          >
            <span
              aria-hidden="true"
              className={`size-2 rounded-full ${
                backendStatus === 'online'
                  ? 'bg-emerald-400'
                  : backendStatus === 'offline'
                    ? 'bg-rose-400'
                    : 'animate-pulse bg-amber-400'
              }`}
            />
            <span>{backendLabel}</span>
          </div>
        </div>
      </header>

      <div className="mx-auto max-w-7xl px-5 py-7 sm:px-8 sm:py-9">
        <div className="dashboard-intro mb-6 flex flex-col justify-between gap-2 sm:flex-row sm:items-end">
          <div>
            <p className="text-xs font-medium uppercase tracking-[0.16em] text-blue-300">
              Camera monitoring
            </p>
            <h1 className="mt-1 text-2xl font-semibold tracking-tight text-white sm:text-3xl">
              RTSP Stream Viewer
            </h1>
          </div>
          <p className="max-w-xl text-sm leading-6 text-slate-400">
            Monitor multiple live feeds. Each camera keeps its own playback and
            connection state.
          </p>
        </div>

        <section
          aria-label="Stream statistics"
          className="stream-statistics mb-6 grid grid-cols-2 gap-3 sm:grid-cols-4"
        >
          <StatCard label="Total streams" value={totalCount} />
          <StatCard label="Live" value={liveCount} tone="green" />
          <StatCard label="Paused" value={pausedCount} tone="amber" />
          <StatCard label="Errors" value={errorCount} tone="red" />
        </section>

        <section
          aria-labelledby="add-stream-heading"
          className="mb-7 rounded-xl border border-slate-800 bg-slate-900 p-4 sm:p-5"
        >
          <div className="mb-4">
            <h2
              id="add-stream-heading"
              className="text-sm font-semibold text-slate-100"
            >
              Add a stream
            </h2>
            <p className="mt-1 text-xs text-slate-400">
              Provide an RTSP or RTSPS URL and an optional camera name.
            </p>
          </div>
          <form onSubmit={handleSubmit}>
            <div className="stream-form grid gap-3 md:grid-cols-[minmax(10rem,0.65fr)_minmax(16rem,1.35fr)_auto]">
              <label className="sr-only" htmlFor="camera-name">
                Camera display name (optional)
              </label>
              <input
                id="camera-name"
                value={displayName}
                onChange={(event) => setDisplayName(event.target.value)}
                placeholder="Camera name (optional)"
                maxLength={60}
                className="min-w-0 rounded-lg border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white outline-none placeholder:text-slate-600 focus:border-blue-400 focus:ring-2 focus:ring-blue-400/20"
              />
              <label className="sr-only" htmlFor="rtsp-url">
                RTSP stream URL
              </label>
              <input
                id="rtsp-url"
                value={sourceUrl}
                onChange={(event) => setSourceUrl(event.target.value)}
                placeholder="rtsp://camera-host:8554/camera1"
                autoComplete="url"
                autoCapitalize="none"
                spellCheck={false}
                className="min-w-0 rounded-lg border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white outline-none placeholder:text-slate-600 focus:border-blue-400 focus:ring-2 focus:ring-blue-400/20"
              />
              <button
                type="submit"
                disabled={isAdding || !sourceUrl.trim()}
                className="rounded-lg bg-blue-500 px-5 py-2.5 text-sm font-semibold text-white transition hover:bg-blue-400 disabled:cursor-not-allowed disabled:opacity-50"
              >
                {isAdding ? 'Adding…' : 'Add stream'}
              </button>
            </div>
          </form>

          {demoPresets.length > 0 && (
            <div className="mt-4 flex flex-wrap items-center gap-2">
              <span className="mr-1 text-xs text-slate-500">
                {import.meta.env.DEV ? 'Local presets:' : 'Demo presets:'}
              </span>
              {demoPresets.map((preset) => (
                <button
                  key={preset.url}
                  type="button"
                  disabled={isAdding}
                  onClick={() => void addStream(preset.url, preset.name)}
                  className="rounded-md border border-slate-700 px-2.5 py-1.5 text-xs text-slate-300 transition hover:border-blue-700 hover:bg-blue-950/40 hover:text-blue-200 disabled:cursor-not-allowed disabled:opacity-50"
                >
                  {preset.name}
                </button>
              ))}
            </div>
          )}

          {formError && (
            <p
              role="alert"
              className="mt-3 rounded-lg border border-rose-900/70 bg-rose-950/40 px-3.5 py-2.5 text-xs leading-5 text-rose-200"
            >
              {formError}
            </p>
          )}
        </section>

        <section aria-label="Camera streams">
          <div className="mb-3 flex items-center justify-between gap-3">
            <h2 className="text-sm font-semibold text-slate-200">
              Streams
              <span className="ml-2 font-normal text-slate-500">
                {totalCount}
              </span>
            </h2>
          </div>
          {streams.length === 0 ? (
            <div className="rounded-xl border border-dashed border-slate-700 bg-slate-900/40 px-6 py-12 text-center">
              <div
                aria-hidden="true"
                className="mx-auto mb-3 grid size-11 place-items-center rounded-lg border border-slate-800 bg-slate-900 text-slate-500"
              >
                <CameraIcon />
              </div>
              <h3 className="text-sm font-medium text-slate-200">
                No streams added
              </h3>
              <p className="mx-auto mt-1 max-w-md text-xs leading-5 text-slate-500">
                Add an RTSP URL above to start monitoring a camera. Each stream
                will appear here with independent controls.
              </p>
            </div>
          ) : (
            <div
              className={`stream-grid ${
                streams.length > 1 ? 'stream-grid--multiple' : ''
              }`}
            >
              {streams.map((stream) => (
                <StreamCard
                  key={stream.id}
                  stream={stream}
                  onPlayerStatusChange={handlePlayerStatusChange}
                  onPlayerError={handlePlayerError}
                  onTogglePlayback={handleTogglePlayback}
                  onReconnect={handleReconnect}
                  onRemove={handleRemove}
                />
              ))}
            </div>
          )}
        </section>
      </div>
    </main>
  )
}

function StatCard({
  label,
  value,
  tone = 'neutral',
}: {
  label: string
  value: number
  tone?: 'neutral' | 'green' | 'amber' | 'red'
}) {
  const valueColor = {
    neutral: 'text-white',
    green: 'text-emerald-300',
    amber: 'text-amber-300',
    red: 'text-rose-300',
  }[tone]

  return (
    <div className="rounded-lg border border-slate-800 bg-slate-900/70 px-4 py-3">
      <p className="text-xs text-slate-500">{label}</p>
      <p className={`mt-1 text-xl font-semibold tabular-nums ${valueColor}`}>
        {value}
      </p>
    </div>
  )
}

function CameraIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      className="size-5"
    >
      <rect x="3" y="6" width="13" height="12" rx="2" />
      <path d="m16 10 5-3v10l-5-3" />
    </svg>
  )
}

export default App
