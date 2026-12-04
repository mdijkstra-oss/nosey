import type { SessionsPage } from '@nosey/api'
import { describe, expect, it } from 'vitest'
import { effectScope } from 'vue'
import type { SessionsQuery } from '../../shared/api/client'
import { makeSession } from '../../testing/builders'
import { useSessions } from './useSessions'

interface Call {
  readonly query: SessionsQuery
  readonly signal: AbortSignal | undefined
  resolve(page: SessionsPage): void
  reject(error: unknown): void
}

/** A sessions API whose answers the test sends by hand. */
function fakeApi() {
  const calls: Call[] = []
  const api = {
    sessions: (query: SessionsQuery, signal?: AbortSignal) =>
      new Promise<SessionsPage>((resolve, reject) => {
        signal?.addEventListener('abort', () => { reject(new DOMException('aborted', 'AbortError')) })
        calls.push({ query, signal, resolve, reject })
      }),
  }
  return { api, calls }
}

function call(calls: readonly Call[], index: number): Call {
  const found = calls[index]
  if (found === undefined) throw new Error(`no call ${String(index)}`)
  return found
}

const settle = () => new Promise((resolve) => setTimeout(resolve))

function start() {
  const fake = fakeApi()
  const sessions = effectScope().run(() => useSessions(fake.api))
  if (sessions === undefined) throw new Error('no scope')
  return { ...fake, sessions }
}

describe('useSessions', () => {
  it('loads the first page at start and orders it', async () => {
    // 📦 Given a started panel
    const { sessions, calls } = start()
    const ended = makeSession({ session_id: 'ended' })
    const live = makeSession({ session_id: 'live', status: 'live', ended_at: null })

    // ⚡ When the first page arrives
    call(calls, 0).resolve({ items: [ended, live], next_cursor: null })
    await settle()

    // ✅ Then the list is ready with the live session first
    expect(call(calls, 0).query).toEqual({ limit: 50 })
    expect(sessions.status.value).toBe('ready')
    expect(sessions.items.value.map((s) => s.session_id)).toEqual(['live', 'ended'])
    expect(sessions.hasMore.value).toBe(false)
  })

  it('drops the answer of a request that a reload replaced', async () => {
    // 📦 Given a reload while the first request runs
    const { sessions, calls } = start()
    sessions.reload()

    // ⚡ When the first request answers late
    call(calls, 0).resolve({ items: [makeSession({ session_id: 'old' })], next_cursor: null })
    await settle()

    // ✅ Then the list still waits for the reload
    expect(call(calls, 0).signal?.aborted).toBe(true)
    expect(sessions.status.value).toBe('loading')
    expect(sessions.items.value).toEqual([])
  })

  it('pages with the cursor and merges the older page', async () => {
    // 📦 Given a first page with a next cursor
    const { sessions, calls } = start()
    const a = makeSession({ session_id: 'a' })
    call(calls, 0).resolve({ items: [a], next_cursor: 8 })
    await settle()

    // ⚡ When more is asked for twice and the older page arrives
    sessions.loadMore()
    sessions.loadMore()
    const b = makeSession({ session_id: 'b', started_at: '2026-12-03T11:00:00.000Z' })
    call(calls, 1).resolve({ items: [a, b], next_cursor: null })
    await settle()

    // ✅ Then one request sent the cursor and b is added once
    expect(calls).toHaveLength(2)
    expect(call(calls, 1).query).toEqual({ cursor: 8, limit: 50 })
    expect(sessions.items.value.map((s) => s.session_id)).toEqual(['a', 'b'])
    expect(sessions.hasMore.value).toBe(false)
    expect(sessions.loadingMore.value).toBe(false)
  })

  it('shows a failed older page next to the list and clears it on retry', async () => {
    // 📦 Given a loaded first page and an older page in flight
    const { sessions, calls } = start()
    const a = makeSession({ session_id: 'a' })
    call(calls, 0).resolve({ items: [a], next_cursor: 8 })
    await settle()
    sessions.loadMore()

    // ⚡ When the older page fails and the user retries
    call(calls, 1).reject(new Error('down'))
    await settle()
    const failed = { error: sessions.moreError.value, status: sessions.status.value, items: sessions.items.value }
    sessions.loadMore()

    // ✅ Then the error showed with the list, and the retry clears it and asks again
    expect(failed.error).toBe('Request failed.')
    expect(failed.status).toBe('ready')
    expect(failed.items).toEqual([a])
    expect(sessions.moreError.value).toBeNull()
    expect(call(calls, 2).query).toEqual({ cursor: 8, limit: 50 })
  })

  it('loads every live session when "Live only" is on, and drops one that ends', async () => {
    // 📦 Given a loaded panel
    const { sessions, calls } = start()
    call(calls, 0).resolve({ items: [makeSession({ session_id: 'ended' })], next_cursor: null })
    await settle()
    const a = makeSession({ session_id: 'a', status: 'live', ended_at: null })
    const b = makeSession({ session_id: 'b', status: 'live', ended_at: null, started_at: '2026-12-03T11:00:00.000Z' })

    // ⚡ When the switch goes on, two pages of live sessions arrive, and the stream reports the end of one
    sessions.setLiveOnly(true)
    call(calls, 1).resolve({ items: [a], next_cursor: 8 })
    await settle()
    call(calls, 2).resolve({ items: [b], next_cursor: null })
    await settle()
    const loaded = sessions.items.value.map((s) => s.session_id)
    sessions.sessionReceived({ ...a, status: 'ended', ended_at: '2026-12-03T12:05:00.000Z' })

    // ✅ Then it followed the cursor to the end with the live filter, and only the live session stays
    expect(call(calls, 1).query).toEqual({ status: ['live'], limit: 500 })
    expect(call(calls, 2).query).toEqual({ status: ['live'], limit: 500, cursor: 8 })
    expect(loaded).toEqual(['a', 'b'])
    expect(sessions.hasMore.value).toBe(false)
    expect(sessions.items.value.map((s) => s.session_id)).toEqual(['b'])
  })

  it('updates a session from the stream', async () => {
    // 📦 Given a loaded live session
    const { sessions, calls } = start()
    const live = makeSession({ session_id: 's1', status: 'live', ended_at: null })
    call(calls, 0).resolve({ items: [live], next_cursor: null })
    await settle()

    // ⚡ When the stream reports its end
    const ended = { ...live, status: 'ended' as const, ended_at: '2026-12-03T12:05:00.000Z' }
    sessions.sessionReceived(ended)

    // ✅ Then the session is ended in place
    expect(sessions.items.value).toEqual([ended])
  })
})
