import { memo, useCallback } from 'react'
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

  return (
    <article className="overflow-hidden rounded-lg border border-slate-800 bg-slate-900">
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
      </header>

      <div className="relative aspect-video overflow-hidden bg-black">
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

      <footer className="flex justify-end gap-2 border-t border-slate-800 px-4 py-3">
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={handleTogglePlayback}
            disabled={!canToggle}
            aria-label={`${playbackLabel} ${stream.name}`}
            title={`${playbackLabel} stream`}
            className="rounded-md border border-slate-700 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-50"
          >
            {playbackLabel}
          </button>
          <button
            type="button"
            onClick={handleReconnect}
            disabled={!canToggle || stream.status === 'connecting'}
            aria-label={`Reconnect ${stream.name}`}
            title="Reconnect this stream"
            className="rounded-md border border-slate-700 px-3 py-2 text-xs text-slate-300 hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-50"
          >
            Reconnect
          </button>
          <button
            type="button"
            onClick={handleRemove}
            disabled={!canToggle}
            aria-label={`Remove ${stream.name}`}
            title="Remove stream"
            className="rounded-md border border-slate-700 px-3 py-2 text-xs text-slate-300 hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-50"
          >
            Remove
          </button>
        </div>
      </footer>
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

export default memo(StreamCard)
