import type { AuditEvent, Session } from '@nosey/api'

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

/**
 * The replay runs on the browser time `at` of each event. The Webfuse time `occurred_at` moves with a slow network
 * or a retry, so the gaps between events would be wrong.
 */
export function eventTimes(items: readonly AuditEvent[]): readonly number[] {
  return items.map((item) => Date.parse(item.at))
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

/** The track time under the pointer. A pointer outside the track gives the nearest end. */
export function positionAtPointer(
  clientX: number,
  track: { readonly left: number; readonly width: number },
  bounds: { readonly startMs: number; readonly endMs: number },
): number {
  if (track.width === 0) return bounds.startMs
  return bounds.startMs + clamp((clientX - track.left) / track.width, 0, 1) * (bounds.endMs - bounds.startMs)
}

export interface MarkerPoint {
  readonly timeMs: number
  readonly sensitive: boolean
}

export function markerPoints(items: readonly AuditEvent[]): readonly MarkerPoint[] {
  return items.map((item) => ({ timeMs: Date.parse(item.at), sensitive: item.is_sensitive }))
}

export interface TimelineMarker {
  /** Position on the track, 0 to 1. */
  readonly offset: number
  readonly count: number
  readonly firstIndex: number
  readonly lastIndex: number
  /** At least one event in the marker is on a sensitive path. */
  readonly sensitive: boolean
}

export interface TrackLayout {
  readonly widthPx: number
  /** Markers closer than this merge into one. */
  readonly minGapPx: number
}

/**
 * Groups markers that are closer than `minGapPx` into one marker with a count.
 * A group starts at its first marker, so a long chain of close events does not merge into one group without bound.
 */
export function clusterMarkers(
  points: readonly MarkerPoint[],
  bounds: { readonly startMs: number; readonly endMs: number },
  layout: TrackLayout,
): readonly TimelineMarker[] {
  const span = Math.max(bounds.endMs - bounds.startMs, 1)
  const markers: TimelineMarker[] = []
  let group: { firstPx: number; sumOffset: number; firstIndex: number; lastIndex: number; sensitive: boolean } | null = null
  const flush = (): void => {
    if (group === null) return
    const count = group.lastIndex - group.firstIndex + 1
    markers.push({ offset: group.sumOffset / count, count, firstIndex: group.firstIndex, lastIndex: group.lastIndex, sensitive: group.sensitive })
  }
  points.forEach((point, index) => {
    const offset = clamp((point.timeMs - bounds.startMs) / span, 0, 1)
    const px = offset * layout.widthPx
    if (group !== null && px - group.firstPx < layout.minGapPx) {
      group = { ...group, sumOffset: group.sumOffset + offset, lastIndex: index, sensitive: group.sensitive || point.sensitive }
      return
    }
    flush()
    group = { firstPx: px, sumOffset: offset, firstIndex: index, lastIndex: index, sensitive: point.sensitive }
  })
  flush()
  return markers
}
