const pad = (value: number, length = 2): string => String(value).padStart(length, '0')

/** Local wall-clock time with milliseconds, as in a log viewer: 12:01:03.210. */
export function formatClock(iso: string): string {
  const date = new Date(iso)
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}.${pad(date.getMilliseconds(), 3)}`
}

export function formatDateTime(iso: string): string {
  return new Date(iso).toLocaleString(undefined, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  })
}

export function formatDuration(ms: number): string {
  const seconds = Math.max(0, Math.round(ms / 1000))
  if (seconds < 60) return `${String(seconds)}s`
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return `${String(minutes)}m ${pad(seconds % 60)}s`
  return `${String(Math.floor(minutes / 60))}h ${pad(minutes % 60)}m`
}

export function shortId(id: string, length = 8): string {
  return id.length <= length ? id : id.slice(0, length)
}
