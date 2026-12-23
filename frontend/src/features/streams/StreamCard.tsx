import { memo, useCallback, useEffect, useRef, useState } from 'react'
import JSMpegStreamPlayer, {
  type PlayerConnectionStatus,
} from './JSMpegStreamPlayer'
import {
  getSafeSourceLabel,
  type DashboardStream,
  type StreamCardStatus,
} from './types'

interface StreamCardProps {
  stream: DashboardStream
  onPlayerStatusChange: (
    streamId: string,
    status: PlayerConnectionStatus,
  ) => void
  onPlayerError: (streamId: string, message: string) => void
  onTogglePlayback: (streamId: string) => void
  onReconnect: (streamId: string) => void
  onRemove: (streamId: string) => void
}

const statusPresentation: Record<
  StreamCardStatus,
  { label: string; color: string; dot: string }
> = {
  connecting: {
    label: 'Connecting',
    color: 'border-amber-800/70 bg-amber-950/40 text-amber-200',
    dot: 'bg-amber-400 animate-pulse',
  },
  live: {
    label: 'Live',
    color: 'border-emerald-800/70 bg-emerald-950/40 text-emerald-200',
    dot: 'bg-emerald-400',
  },
  paused: {
    label: 'Paused',
    color: 'border-amber-800/70 bg-amber-950/40 text-amber-200',
    dot: 'bg-amber-400',
  },
  disconnected: {
    label: 'Disconnected',
    color: 'border-rose-900/70 bg-rose-950/40 text-rose-200',
    dot: 'bg-rose-400',
  },
  error: {
    label: 'Error',
    color: 'border-rose-900/70 bg-rose-950/40 text-rose-200',
    dot: 'bg-rose-400',
  },
  removing: {
    label: 'Removing',
    color: 'border-slate-700 bg-slate-800 text-slate-300',
    dot: 'bg-slate-400 animate-pulse',
  },
}

function StreamCard({
  stream,
  onPlayerStatusChange,
  onPlayerError,
  onTogglePlayback,
  onReconnect,
  onRemove,
}: StreamCardProps) {
  const cardRef = useRef<HTMLElement>(null)
  const [isFullscreen, setIsFullscreen] = useState(false)
  const [supportsFullscreen, setSupportsFullscreen] = useState(false)
  const [actionError, setActionError] = useState<string | null>(null)
  const presentation = statusPresentation[stream.status]
  const isPlayerActive =
    stream.status === 'connecting' || stream.status === 'live'
  const canToggle = stream.status !== 'removing'
  const playbackLabel =
    stream.status === 'live' || stream.status === 'connecting'
      ? 'Pause'
      : 'Play'

  const handlePlayerStatusChange = useCallback(
    (status: PlayerConnectionStatus) =>
      onPlayerStatusChange(stream.id, status),
    [onPlayerStatusChange, stream.id],
  )

  const handlePlayerError = useCallback(
    (message: string) => onPlayerError(stream.id, message),
    [onPlayerError, stream.id],
  )

  const handleTogglePlayback = useCallback(
    () => onTogglePlayback(stream.id),
    [onTogglePlayback, stream.id],
  )

  const handleReconnect = useCallback(
    () => onReconnect(stream.id),
    [onReconnect, stream.id],
  )

  const handleRemove = useCallback(
    () => onRemove(stream.id),
    [onRemove, stream.id],
  )

  useEffect(() => {
    const card = cardRef.current
    setSupportsFullscreen(
      Boolean(document.fullscreenEnabled && card?.requestFullscreen),
    )
    const updateFullscreen = () => {
      setIsFullscreen(document.fullscreenElement === card)
    }
    document.addEventListener('fullscreenchange', updateFullscreen)
    return () =>
      document.removeEventListener('fullscreenchange', updateFullscreen)
  }, [])

  async function toggleFullscreen() {
    const card = cardRef.current
    if (!card || !supportsFullscreen) return
    setActionError(null)
    try {
      if (document.fullscreenElement === card) {
        await document.exitFullscreen()
      } else {
        await card.requestFullscreen()
      }
    } catch {
      setActionError('Fullscreen could not be opened. Try again in your browser.')
    }
  }

  return (
    <article
      ref={cardRef}
      className={`overflow-hidden rounded-xl border border-slate-800 bg-slate-900 ${
        isFullscreen
          ? 'flex h-screen flex-col rounded-none border-0 bg-slate-950 p-4 sm:p-6'
          : ''
      }`}
    >
      <header className="flex items-start justify-between gap-3 border-b border-slate-800 px-4 py-4 sm:px-5">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="truncate text-sm font-semibold text-slate-100">
              {stream.name}
            </h3>
            <span
              aria-live="polite"
              className={`inline-flex items-center gap-1.5 rounded-full border px-2 py-1 text-[11px] font-medium ${presentation.color}`}
            >
              <span
                aria-hidden="true"
                className={`size-1.5 rounded-full ${presentation.dot}`}
              />
              {presentation.label}
            </span>
          </div>
          <p
            className="mt-1 truncate text-xs text-slate-500"
            title={getSafeSourceLabel(stream.sourceUrl)}
          >
            {getSafeSourceLabel(stream.sourceUrl)}
          </p>
        </div>
        <button
          type="button"
          onClick={() => void toggleFullscreen()}
          disabled={!supportsFullscreen || stream.status === 'removing'}
          aria-label={`${isFullscreen ? 'Exit' : 'Enter'} fullscreen for ${stream.name}`}
          title={
            supportsFullscreen
              ? `${isFullscreen ? 'Exit' : 'Enter'} fullscreen`
              : 'Fullscreen is not supported by this browser'
          }
          className="shrink-0 rounded-lg border border-slate-700 p-2 text-slate-300 transition hover:border-slate-500 hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-40"
        >
          <FullscreenIcon isFullscreen={isFullscreen} />
        </button>
      </header>

      <div
        className={`relative overflow-hidden bg-black ${
          isFullscreen ? 'flex min-h-0 flex-1 items-center' : 'aspect-video'
        }`}
      >
        {isPlayerActive && (
          <JSMpegStreamPlayer
            key={`${stream.id}:${stream.connectionAttempt}`}
            streamId={stream.id}
            ariaLabel={`${stream.name} live video`}
            onStatusChange={handlePlayerStatusChange}
            onError={handlePlayerError}
          />
        )}
        {stream.status === 'paused' && (
          <StateOverlay
            title="Stream paused"
            detail="Play to reconnect to the current live feed."
          />
        )}
        {(stream.status === 'error' || stream.status === 'disconnected') && (
          <StateOverlay
            title={
              stream.status === 'disconnected'
                ? 'Connection lost'
                : 'Stream unavailable'
            }
            detail={
              stream.errorMessage ??
              'Reconnect to try this stream again.'
            }
            isError
          />
        )}
        {stream.status === 'removing' && (
          <StateOverlay title="Removing stream…" detail="Closing its connection." />
        )}
      </div>

      <footer className="flex flex-wrap items-center justify-between gap-3 border-t border-slate-800 px-4 py-3 sm:px-5">
        <p className="min-w-0 flex-1 text-xs text-slate-500">
          {stream.status === 'paused'
            ? 'Playback is stopped; resuming starts at the live position.'
            : 'Each stream uses its own WebSocket connection.'}
        </p>
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={handleTogglePlayback}
            disabled={!canToggle}
            aria-label={`${playbackLabel} ${stream.name}`}
            title={`${playbackLabel} stream`}
            className="rounded-lg border border-slate-700 px-3 py-2 text-xs font-medium text-slate-200 transition hover:border-slate-500 hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-50"
          >
            {playbackLabel}
          </button>
          <button
            type="button"
            onClick={handleReconnect}
            disabled={!canToggle || stream.status === 'connecting'}
            aria-label={`Reconnect ${stream.name}`}
            title="Reconnect this stream"
            className="rounded-lg border border-slate-700 p-2 text-slate-300 transition hover:border-slate-500 hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-50"
          >
            <ReconnectIcon />
          </button>
          <button
            type="button"
            onClick={handleRemove}
            disabled={!canToggle}
            aria-label={`Remove ${stream.name}`}
            title="Remove stream"
            className="rounded-lg border border-rose-900/70 p-2 text-rose-300 transition hover:border-rose-700 hover:bg-rose-950/40 disabled:cursor-not-allowed disabled:opacity-50"
          >
            <RemoveIcon />
          </button>
        </div>
      </footer>
      {actionError && (
        <p
          role="alert"
          className="border-t border-rose-900/50 px-5 py-2 text-xs text-rose-200"
        >
          {actionError}
        </p>
      )}
    </article>
  )
}

function StateOverlay({
  title,
  detail,
  isError = false,
}: {
  title: string
  detail: string
  isError?: boolean
}) {
  return (
    <div
      aria-live="polite"
      className="absolute inset-0 grid place-items-center bg-slate-950 px-5 text-center"
    >
      <div className="max-w-md">
        <p
          className={`text-sm font-semibold ${
            isError ? 'text-rose-200' : 'text-slate-200'
          }`}
        >
          {title}
        </p>
        <p className="mt-1 break-words text-xs leading-5 text-slate-400">
          {detail}
        </p>
      </div>
    </div>
  )
}

function FullscreenIcon({ isFullscreen }: { isFullscreen: boolean }) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      className="size-4"
    >
      {isFullscreen ? (
        <path d="M7 3v4H3m14 0h-4V3M3 13h4v4m10-4h-4v4" />
      ) : (
        <path d="M3 7V3h4m6 0h4v4M7 17H3v-4m10 4h4v-4" />
      )}
    </svg>
  )
}

function ReconnectIcon() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      className="size-4"
    >
      <path d="M16.5 8A6.5 6.5 0 0 0 5 4.5L3.5 6M3.5 6V2.5M3.5 6H7m-3.5 6A6.5 6.5 0 0 0 15 15.5l1.5-1.5m0 0v3.5m0-3.5H13" />
    </svg>
  )
}

function RemoveIcon() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      className="size-4"
    >
      <path d="m5 5 10 10M15 5 5 15" />
    </svg>
  )
}

export default memo(StreamCard)
