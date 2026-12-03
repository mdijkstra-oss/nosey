import type { AuditEvent, Session } from '../../shared/api/schemas'

/** A session with no time span still gets a visible track. */
const MIN_SPAN_MS = 1000

/**
 * The track runs from the earlier of started_at and the first event to the later of ended_at and the last event,
 * so an event with a skewed clock is still on the track (architecture/WEB.md, Replay step 3).
 */
export function timelineBounds(session: Session, times: readonly number[] /* ascending */): { startMs: number; endMs: number } {
  const started = Date.parse(session.started_at)
  const ended = session.ended_at === null ? Number.NEGATIVE_INFINITY : Date.parse(session.ended_at)
  const first = times[0] ?? started
  const last = times.at(-1) ?? started
  const startMs = Math.min(started, first)
  const endMs = Math.max(ended, started, last)
  return { startMs, endMs: Math.max(endMs, startMs + MIN_SPAN_MS) }
}

export function eventTimes(items: readonly AuditEvent[]): readonly number[] {
  return items.map((item) => Date.parse(item.occurred_at))
}

/** Index of the last event at or before the playhead, or -1 before the first event. `times` is ascending. */
export function currentIndex(times: readonly number[], positionMs: number): number {
  let low = 0
  let high = times.length
  while (low < high) {
    const mid = (low + high) >>> 1
    if ((times[mid] ?? Number.POSITIVE_INFINITY) <= positionMs) low = mid + 1
    else high = mid
  }
  return low - 1
}

export function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value))
}

export interface TimelineMarker {
  /** Position on the track, 0 to 1. */
  readonly offset: number
  readonly count: number
  readonly firstIndex: number
  readonly lastIndex: number
}

/**
 * Groups markers that are closer than `minGapPx` on a track `widthPx` wide into one marker with a count.
 * A group starts at its first marker, so a long chain of close events does not merge into one group without bound.
 */
export function clusterMarkers(
  times: readonly number[],
  startMs: number,
  endMs: number,
  widthPx: number,
  minGapPx: number,
): readonly TimelineMarker[] {
  const span = Math.max(endMs - startMs, 1)
  const markers: TimelineMarker[] = []
  let group: { firstPx: number; sumOffset: number; firstIndex: number; lastIndex: number } | null = null
  const flush = (): void => {
    if (group === null) return
    const count = group.lastIndex - group.firstIndex + 1
    markers.push({ offset: group.sumOffset / count, count, firstIndex: group.firstIndex, lastIndex: group.lastIndex })
  }
  times.forEach((time, index) => {
    const offset = clamp((time - startMs) / span, 0, 1)
    const px = offset * widthPx
    if (group !== null && px - group.firstPx < minGapPx) {
      group = { ...group, sumOffset: group.sumOffset + offset, lastIndex: index }
      return
    }
    flush()
    group = { firstPx: px, sumOffset: offset, firstIndex: index, lastIndex: index }
  })
  flush()
  return markers
}

/** Elapsed time on the track, as m:ss.mmm (h:mm:ss.mmm from one hour). */
export function formatElapsed(ms: number): string {
  const total = Math.max(0, Math.floor(ms))
  const millis = String(total % 1000).padStart(3, '0')
  const seconds = Math.floor(total / 1000) % 60
  const minutes = Math.floor(total / 60_000) % 60
  const hours = Math.floor(total / 3_600_000)
  const ss = String(seconds).padStart(2, '0')
  return hours > 0 ? `${String(hours)}:${String(minutes).padStart(2, '0')}:${ss}.${millis}` : `${String(minutes)}:${ss}.${millis}`
}
