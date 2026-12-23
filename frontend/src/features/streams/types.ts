export type StreamCardStatus =
  | 'connecting'
  | 'live'
  | 'paused'
  | 'disconnected'
  | 'error'
  | 'removing'

export interface DashboardStream {
  id: string
  name: string
  sourceUrl: string
  status: StreamCardStatus
  errorMessage: string | null
  connectionAttempt: number
}

export function getSuggestedCameraName(
  sourceUrl: string,
  fallbackNumber: number,
): string {
  try {
    const pathName = new URL(sourceUrl).pathname.split('/').filter(Boolean).at(-1)
    const cameraNumber = pathName?.match(/^camera(\d+)$/i)?.[1]
    if (cameraNumber) return `Camera ${cameraNumber}`
    if (pathName) {
      return pathName
        .replace(/[-_]+/g, ' ')
        .replace(/\b\w/g, (letter) => letter.toUpperCase())
    }
  } catch {
    return `Camera ${fallbackNumber}`
  }
  return `Camera ${fallbackNumber}`
}

export function getSafeSourceLabel(sourceUrl: string): string {
  try {
    const source = new URL(sourceUrl)
    return `${source.protocol}//${source.host}${source.pathname}`
  } catch {
    return 'RTSP source'
  }
}
