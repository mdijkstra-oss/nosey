import { describe, expect, it } from 'vitest'
import { makeSession } from '../../testing/builders'
import { isPlainClick, orderedSessions, upsertSession, sessionHref } from './list'

describe('session list', () => {
  it('updates a known session in place and adds a new one at the front', () => {
    // 📦 Given a list with a live session
    const live = makeSession({ session_id: 's1', status: 'live', ended_at: null })
    const ended = { ...live, status: 'ended' as const, ended_at: '2026-12-03T12:05:00.000Z' }
    const fresh = makeSession({ session_id: 's2', status: 'live', ended_at: null })

    // ⚡ When the end of s1 and a new s2 arrive
    const afterEnd = upsertSession([live], ended)
    const afterNew = upsertSession(afterEnd, fresh)

    // ✅ Then s1 is ended in place and s2 is added
    expect(afterEnd).toEqual([ended])
    expect(afterNew).toEqual([fresh, ended])
  })

  it('orders live sessions first, then by start time, newest first', () => {
    // 📦 Given ended, stale and live sessions in random order
    const old = makeSession({ session_id: 'old', started_at: '2026-12-03T10:00:00.000Z' })
    const stale = makeSession({ session_id: 'stale', status: 'stale', ended_at: null, started_at: '2026-12-03T10:30:00.000Z' })
    const recent = makeSession({ session_id: 'recent', started_at: '2026-12-03T11:00:00.000Z' })
    const live = makeSession({ session_id: 'live', status: 'live', ended_at: null, started_at: '2026-12-03T09:00:00.000Z' })

    // ⚡ When they are ordered
    const ordered = orderedSessions([old, stale, live, recent])

    // ✅ Then the live one leads, and a stale one sorts with the ended ones
    expect(ordered.map((s) => s.session_id)).toEqual(['live', 'recent', 'stale', 'old'])
  })
})

describe('session link', () => {
  it('points at the log filtered on the session', () => {
    // 📦 Given a session whose id has characters with a meaning in a URL
    const session = makeSession({ session_id: 's 1&x' })

    // ⚡ When its address is made and read back
    const href = sessionHref(session)
    const read = new URLSearchParams(href).getAll('session_id')

    // ✅ Then it holds the full id as the session filter
    expect(href).toBe('?session_id=s+1%26x')
    expect(read).toEqual(['s 1&x'])
  })

  it.each([
    [{ button: 0 }, true],
    [{ button: 0, metaKey: true }, false],
    [{ button: 0, ctrlKey: true }, false],
    [{ button: 0, shiftKey: true }, false],
    [{ button: 1 }, false],
  ])('handles the click %j in the page: %s', (click, expected) => {
    // 📦 Given a click on a session row

    // ⚡ When it is checked
    const plain = isPlainClick({ metaKey: false, ctrlKey: false, shiftKey: false, altKey: false, ...click })

    // ✅ Then only a click without a modifier key stays in this tab
    expect(plain).toBe(expected)
  })
})
