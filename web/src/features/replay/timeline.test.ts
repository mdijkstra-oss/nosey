import { describe, expect, it } from 'vitest'
import { makeSession } from '../../testing/builders'
import { clusterMarkers, currentIndex, timelineBounds, positionAtPointer } from './timeline'

const points = (times: readonly number[], sensitive: readonly number[] = []) =>
  times.map((timeMs, index) => ({ timeMs, sensitive: sensitive.includes(index) }))

const T0 = Date.parse('2026-12-03T12:00:00.000Z')

describe('replay timeline', () => {
  it('runs from started_at to ended_at when every event is inside', () => {
    // 📦 Given a session of 10 minutes with events inside it
    const session = makeSession()
    const times = [T0 + 1000, T0 + 2000]

    // ⚡ When the bounds are computed
    const bounds = timelineBounds(session, times)

    // ✅ Then they are the session times
    expect(bounds).toEqual({ startMs: T0, endMs: T0 + 600_000 })
  })

  it('stretches to include events with a skewed clock', () => {
    // 📦 Given events before the start and after the end
    const session = makeSession()
    const times = [T0 - 5000, T0 + 700_000]

    // ⚡ When the bounds are computed
    const bounds = timelineBounds(session, times)

    // ✅ Then both events are on the track
    expect(bounds).toEqual({ startMs: T0 - 5000, endMs: T0 + 700_000 })
  })

  it('gives a session without span or events a short track', () => {
    // 📦 Given a session that ended when it started, with no events
    const session = makeSession({ ended_at: '2026-12-03T12:00:00.000Z' })

    // ⚡ When the bounds are computed
    const bounds = timelineBounds(session, [])

    // ✅ Then the track is one second long
    expect(bounds).toEqual({ startMs: T0, endMs: T0 + 1000 })
  })

  it.each([
    [-1, -1],
    [0, 0],
    [5, 0],
    [10, 2],
    [29, 2],
    [30, 3],
    [1000, 3],
  ])('at %i ms the current event is index %i', (position, expected) => {
    // 📦 Given events at 0, 10, 10 and 30 ms
    const times = [0, 10, 10, 30]

    // ⚡ When the current event is found
    const index = currentIndex(times, position)

    // ✅ Then it is the last event at or before the playhead
    expect(index).toBe(expected)
  })

  it('finds nothing in an empty session', () => {
    // 📦 Given no events
    const times: number[] = []

    // ⚡ When the current event is found
    const index = currentIndex(times, 100)

    // ✅ Then there is none
    expect(index).toBe(-1)
  })

  it('merges markers that are too close to tell apart and counts them', () => {
    // 📦 Given a 100 px track over 1000 ms: three events close together and one far away
    const times = [100, 110, 130, 900]

    // ⚡ When markers are clustered with an 8 px gap
    const markers = clusterMarkers(points(times), { startMs: 0, endMs: 1000 }, { widthPx: 100, minGapPx: 8 })

    // ✅ Then the close ones form one marker with count 3 at their mean position
    expect(markers).toHaveLength(2)
    expect(markers[0]).toMatchObject({ count: 3, firstIndex: 0, lastIndex: 2 })
    expect(markers[0]?.offset).toBeCloseTo(0.1133, 3)
    expect(markers[1]).toEqual({ offset: 0.9, count: 1, firstIndex: 3, lastIndex: 3, sensitive: false })
  })

  it('keeps markers apart on a wider track', () => {
    // 📦 Given the same events on a 1000 px track
    const times = [100, 110, 130, 900]

    // ⚡ When markers are clustered with an 8 px gap
    const markers = clusterMarkers(points(times), { startMs: 0, endMs: 1000 }, { widthPx: 1000, minGapPx: 8 })

    // ✅ Then each event has its own marker
    expect(markers.map((m) => m.count)).toEqual([1, 1, 1, 1])
  })

  it('starts a new group after the gap, measured from the first marker of a group', () => {
    // 📦 Given a chain of events 5 px apart on a 100 px track
    const times = [0, 50, 100, 150]

    // ⚡ When markers are clustered with an 8 px gap
    const markers = clusterMarkers(points(times), { startMs: 0, endMs: 1000 }, { widthPx: 100, minGapPx: 8 })

    // ✅ Then the chain splits in pairs instead of one long group
    expect(markers.map((m) => m.count)).toEqual([2, 2])
  })

  it('flags a marker as sensitive when one of its events is sensitive', () => {
    // 📦 Given three close events, the middle one sensitive, and one far event that is not
    const input = points([100, 110, 130, 900], [1])

    // ⚡ When markers are clustered
    const markers = clusterMarkers(input, { startMs: 0, endMs: 1000 }, { widthPx: 100, minGapPx: 8 })

    // ✅ Then only the group with the sensitive event is flagged
    expect(markers.map((m) => m.sensitive)).toEqual([true, false])
  })
})

describe('scrub position', () => {
  const track = { left: 100, width: 400 }
  const bounds = { startMs: 10_000, endMs: 20_000 }

  it.each([
    ['at the left end', 100, 10_000],
    ['at one quarter', 200, 12_500],
    ['at the right end', 500, 20_000],
    ['left of the track', 20, 10_000],
    ['right of the track', 900, 20_000],
  ])('gives the track time for a pointer %s', (_, clientX, expected) => {
    // 📦 Given a track of 400 px that starts at x = 100 and holds 10 s

    // ⚡ When the pointer position is converted
    const positionMs = positionAtPointer(clientX, track, bounds)

    // ✅ Then the time is in proportion, and never outside the track
    expect(positionMs).toBe(expected)
  })

  it('gives the start for a track that has no width yet', () => {
    // 📦 Given a track before its first layout
    const hidden = { left: 0, width: 0 }

    // ⚡ When the pointer position is converted
    const positionMs = positionAtPointer(50, hidden, bounds)

    // ✅ Then it is the start, not NaN
    expect(positionMs).toBe(10_000)
  })
})
