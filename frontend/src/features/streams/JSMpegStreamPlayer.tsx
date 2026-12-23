import { useEffect, useRef, useState } from 'react'
import JSMpeg from '@cycjimmy/jsmpeg-player'
import type { PlayerOptions, Source } from '@cycjimmy/jsmpeg-player'
import { getStreamWebSocketUrl } from '../../lib/api'

export type PlayerConnectionStatus =
  | 'connecting'
  | 'live'
  | 'disconnected'
  | 'error'

interface JSMpegStreamPlayerProps {
  streamId: string
  ariaLabel?: string
  onStatusChange: (status: PlayerConnectionStatus) => void
  onError: (message: string) => void
}

const startupTimeoutMs = 15_000

function createWebSocketSource(onFailure: () => void) {
  return class BrowserWebSocketSource implements Source {
    streaming = true
    established = false
    progress = 0
    completed = false

    private socket: WebSocket | null = null
    private destination: { write(data: ArrayBuffer): void } | null = null
    private destroyed = false
    private readonly url: string
    private readonly options: PlayerOptions

    constructor(url: string, options: PlayerOptions) {
      this.url = url
      this.options = options
    }

    connect(destination: { write(data: ArrayBuffer): void }) {
      this.destination = destination
    }

    start() {
      const socket = new WebSocket(this.url)
      this.socket = socket
      socket.binaryType = 'arraybuffer'
      socket.onmessage = (event: MessageEvent) => {
        const data: unknown = event.data
        if (!(data instanceof ArrayBuffer)) {
          onFailure()
          return
        }
        this.progress = 1
        if (!this.established) {
          this.established = true
          this.options.hookOnEstablished?.()
          this.options.onSourceEstablished?.(this)
        }
        this.destination?.write(data)
      }
      socket.onerror = onFailure
      socket.onclose = () => {
        if (!this.destroyed) onFailure()
      }
    }

    resume() {}

    destroy() {
      this.destroyed = true
      const socket = this.socket
      this.socket = null
      if (!socket) return
      socket.onmessage = null
      socket.onerror = null
      socket.onclose = null
      if (
        socket.readyState === WebSocket.CONNECTING ||
        socket.readyState === WebSocket.OPEN
      ) {
        socket.close()
      }
    }
  }
}

function JSMpegStreamPlayer({
  streamId,
  ariaLabel = 'Live RTSP video',
  onStatusChange,
  onError,
}: JSMpegStreamPlayerProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const [hasDecodedFrame, setHasDecodedFrame] = useState(false)

  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return

    let disposed = false
    let failed = false
    let player: InstanceType<typeof JSMpeg.Player> | null = null
    let timeoutId = 0
    let initializationTimeoutId = 0
    let decodedFirstFrame = false

    const destroyPlayer = () => {
      const currentPlayer = player
      player = null
      currentPlayer?.destroy()
    }

    const fail = (message: string) => {
      if (disposed || failed) return
      failed = true
      window.clearTimeout(timeoutId)
      destroyPlayer()
      onStatusChange(decodedFirstFrame ? 'disconnected' : 'error')
      onError(message)
    }

    onStatusChange('connecting')
    timeoutId = window.setTimeout(() => {
      fail(
        'No video frames arrived. Check that the RTSP source is available and the backend is running.',
      )
    }, startupTimeoutMs)

    initializationTimeoutId = window.setTimeout(() => {
      if (disposed || failed) return
      try {
        const source = createWebSocketSource(() => {
          fail(
            decodedFirstFrame
            ? 'The video connection was interrupted. Use Reconnect to try the live feed again.'
              : 'Could not connect to video. Check the RTSP source and backend, then try again.',
          )
        })
        player = new JSMpeg.Player(getStreamWebSocketUrl(streamId), {
          source,
          canvas,
          audio: false,
          video: true,
          autoplay: true,
          loop: false,
          reconnectInterval: 0,
          onVideoDecode: () => {
            if (disposed || failed || decodedFirstFrame) return
            decodedFirstFrame = true
            window.clearTimeout(timeoutId)
            setHasDecodedFrame(true)
            onStatusChange('live')
          },
        })
      } catch {
        fail('The video decoder could not be initialized. Please try again.')
      }
    }, 0)

    return () => {
      disposed = true
      window.clearTimeout(timeoutId)
      window.clearTimeout(initializationTimeoutId)
      destroyPlayer()
    }
  }, [streamId, onError, onStatusChange])

  return (
    <div className="pointer-events-none relative aspect-video overflow-hidden rounded-xl border border-slate-800 bg-black">
      <canvas
        ref={canvasRef}
        aria-label={ariaLabel}
        className="pointer-events-none absolute inset-0 size-full object-contain"
      />
      {!hasDecodedFrame && (
        <div className="pointer-events-none absolute inset-0 grid place-items-center bg-slate-950/75 px-6 text-center">
          <div>
            <span
              aria-hidden="true"
              className="mx-auto mb-3 block size-7 animate-spin rounded-full border-2 border-slate-700 border-t-cyan-300"
            />
            <p className="text-sm font-medium text-slate-200">
              Waiting for video…
            </p>
            <p className="mt-1 text-xs text-slate-400">
              The first decoded frame can take a few seconds.
            </p>
          </div>
        </div>
      )}
    </div>
  )
}

export default JSMpegStreamPlayer
