declare module '@cycjimmy/jsmpeg-player' {
  export interface Source {
    streaming: boolean
    established: boolean
    progress: number
    completed: boolean
    connect(destination: { write(data: ArrayBuffer): void }): void
    start(): void
    resume(): void
    destroy(): void
  }

  export interface PlayerOptions {
    canvas?: HTMLCanvasElement
    audio?: boolean
    video?: boolean
    autoplay?: boolean
    loop?: boolean
    reconnectInterval?: number
    disableGl?: boolean
    disableWebAssembly?: boolean
    onSourceEstablished?: (source: Source) => void
    onVideoDecode?: (decoder: unknown, elapsedTime: number) => void
    hookOnEstablished?: () => void
    source?: new (url: string, options: PlayerOptions) => Source
  }

  export class Player {
    constructor(url: string, options?: PlayerOptions)
    play(): void
    pause(): void
    destroy(): void
  }

  const JSMpeg: {
    Player: typeof Player
  }

  export default JSMpeg
}
