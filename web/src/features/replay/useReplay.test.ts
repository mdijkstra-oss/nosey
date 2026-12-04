import type { EventsPage } from '@nosey/api'
import { describe, expect, it } from 'vitest'
import { effectScope } from 'vue'
import type { EventsQuery } from '../../shared/api/client'
import { emptyFilters } from '../../shared/api/filters'
import { makeEvent, makePage, makeSession } from '../../testing/builders'
import { useReplay } from './useReplay'

function start(pages: (EventsPage | Error)[]) {
  const asked: EventsQuery[] = []
  const api = {
    events: (query: EventsQuery) => {
      asked.push(query)
      const next = pages.shift() ?? makePage([])
      return next instanceof Error ? Promise.reject(next) : Promise.resolve(next)
    },
  }
  const replay = effectScope().run(() => useReplay(api))
  if (replay === undefined) throw new Error('no scope')
  return { replay, asked }
}

const settle = () => new Promise((resolve) => setTimeout(resolve))
const session = makeSession({ session_id: 's1' })
const filters = { ...emptyFilters, session_id: ['s1'] }

describe('useReplay', () => {
  it('loads every page of the session, oldest first, and then is ready', async () => {
    // 📦 Given a session whose events come in two pages
    const [a, b] = [makeEvent('2026-12-03T12:00:01.000Z'), makeEvent('2026-12-03T12:00:02.000Z')]
    const { replay, asked } = start([makePage([a], 17), makePage([b], null)])

    // ⚡ When the replay starts
    replay.dispatch({ type: 'Started', session })
    await settle()

    // ✅ Then it followed the cursor with the session filter, and holds both events
    expect(asked).toEqual([
      { filters, order: 'asc', limit: 500, cursor: null },
      { filters, order: 'asc', limit: 500, cursor: 17 },
    ])
    expect(replay.model.value).toMatchObject({ phase: 'ready', items: [a, b] })
  })

  it('shows a failed page and loads again on retry', async () => {
    // 📦 Given a first request that fails
    const { replay, asked } = start([new Error('down'), makePage([])])
    replay.dispatch({ type: 'Started', session })
    await settle()
    const failed = replay.model.value

    // ⚡ When the user retries
    replay.dispatch({ type: 'RetryRequested' })
    await settle()

    // ✅ Then the error showed, and the second request made the replay ready
    expect(failed).toMatchObject({ phase: 'failed', error: 'Request failed.' })
    expect(asked).toHaveLength(2)
    expect(replay.model.value.phase).toBe('ready')
  })
})
