import { describe, expect, it } from 'vitest'
import { makeSession } from '../../testing/builders'
import { orderedSessions } from './model'
import { init, update } from './update'

describe('sessions update', () => {
  it('loads the first page at start and on reload', () => {
    // 📦 Given a started slice
    const [model, effects] = init()

    // ⚡ When a reload is requested
    const [next, reloadEffects] = update(model, { type: 'ReloadRequested' })

    // ✅ Then each asks for the first page under its own generation
    expect(effects).toEqual([{ type: 'FetchFirstPage', generation: 1 }])
    expect(reloadEffects).toEqual([{ type: 'FetchFirstPage', generation: 2 }])
    expect(next.status).toBe('loading')
  })

  it('updates a known session and adds a new one from the stream', () => {
    // 📦 Given a loaded live session
    const live = makeSession({ session_id: 's1', status: 'live', ended_at: null })
    const model = update(init()[0], { type: 'FirstPageLoaded', generation: 1, page: { items: [live], next_cursor: null } })[0]
    const ended = { ...live, status: 'ended' as const, ended_at: '2026-12-03T12:05:00.000Z' }
    const fresh = makeSession({ session_id: 's2', status: 'live', ended_at: null })

    // ⚡ When the stream reports the end of s1 and a new s2
    const [afterEnd] = update(model, { type: 'SessionReceived', session: ended })
    const [afterNew] = update(afterEnd, { type: 'SessionReceived', session: fresh })

    // ✅ Then s1 is ended in place and s2 is added
    expect(afterEnd.items).toEqual([ended])
    expect(afterNew.items).toEqual([fresh, ended])
  })

  it('drops a page from before a reload', () => {
    // 📦 Given a reload during the first request
    const [reloading] = update(init()[0], { type: 'ReloadRequested' })

    // ⚡ When the first request answers
    const [next] = update(reloading, { type: 'FirstPageLoaded', generation: 1, page: { items: [makeSession()], next_cursor: null } })

    // ✅ Then it is ignored
    expect(next).toBe(reloading)
  })

  it('pages with the cursor and merges the result', () => {
    // 📦 Given a first page with a next cursor
    const a = makeSession({ session_id: 'a' })
    const model = update(init()[0], { type: 'FirstPageLoaded', generation: 1, page: { items: [a], next_cursor: 'n1' } })[0]

    // ⚡ When more is requested and arrives
    const [loading, effects] = update(model, { type: 'MoreRequested' })
    const b = makeSession({ session_id: 'b', started_at: '2026-12-03T11:00:00.000Z' })
    const [next] = update(loading, { type: 'MorePageLoaded', generation: 1, page: { items: [a, b], next_cursor: null } })

    // ✅ Then the cursor was sent and b is added once
    expect(effects).toEqual([{ type: 'FetchMore', generation: 1, cursor: 'n1' }])
    expect(next.items.map((s) => s.session_id).sort()).toEqual(['a', 'b'])
    expect(next.nextCursor).toBeNull()
  })

  it('shows a failed older page and clears it on retry', () => {
    // 📦 Given a loaded first page with a cursor and an older page in flight
    const a = makeSession({ session_id: 'a' })
    const model = update(init()[0], { type: 'FirstPageLoaded', generation: 1, page: { items: [a], next_cursor: 'n1' } })[0]
    const [loading] = update(model, { type: 'MoreRequested' })

    // ⚡ When the older page fails and the user retries
    const [failed] = update(loading, { type: 'MorePageFailed', generation: 1, error: 'down' })
    const [retrying, effects] = update(failed, { type: 'MoreRequested' })

    // ✅ Then the error shows next to the loaded list, and the retry clears it and fetches again
    expect(failed.moreError).toBe('down')
    expect(failed.status).toBe('ready')
    expect(failed.items).toEqual([a])
    expect(retrying.moreError).toBeNull()
    expect(effects).toEqual([{ type: 'FetchMore', generation: 1, cursor: 'n1' }])
  })

  it('orders live sessions first, then by start time, newest first', () => {
    // 📦 Given ended and live sessions in random order
    const old = makeSession({ session_id: 'old', started_at: '2026-12-03T10:00:00.000Z' })
    const recent = makeSession({ session_id: 'recent', started_at: '2026-12-03T11:00:00.000Z' })
    const live = makeSession({ session_id: 'live', status: 'live', ended_at: null, started_at: '2026-12-03T09:00:00.000Z' })

    // ⚡ When they are ordered
    const ordered = orderedSessions([old, live, recent])

    // ✅ Then the live one leads
    expect(ordered.map((s) => s.session_id)).toEqual(['live', 'recent', 'old'])
  })
})
