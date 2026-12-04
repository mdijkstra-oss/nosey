import type { EventsPage, Session } from '@nosey/api'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, ref } from 'vue'
import type { EventsQuery } from '../../shared/api/client'
import { emptyFilters, type Filters } from '../../shared/api/filters'
import { makeEvent, makePage, makeSession } from '../../testing/builders'
import { useEvents } from './useEvents'

/** Stands in for the browser EventSource. The test sends its messages by hand. */
class FakeEventSource {
  static readonly opened: FakeEventSource[] = []
  readonly readyState = 1
  closed = false
  private readonly listeners = new Map<string, ((event: MessageEvent<string>) => void)[]>()

  readonly url: string

  constructor(url: string) {
    this.url = url
    FakeEventSource.opened.push(this)
  }

  addEventListener(type: string, listener: (event: MessageEvent<string>) => void): void {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), listener])
  }

  close(): void {
    this.closed = true
  }

  send(type: string, data: unknown = null, lastEventId = ''): void {
    const event = { type, data: JSON.stringify(data), lastEventId } as MessageEvent<string>
    for (const listener of this.listeners.get(type) ?? []) listener(event)
  }
}

function source(index: number): FakeEventSource {
  const found = FakeEventSource.opened[index]
  if (found === undefined) throw new Error(`no stream ${String(index)}`)
  return found
}

function start(pages: EventsPage[]) {
  const asked: EventsQuery[] = []
  const api = {
    events: (query: EventsQuery) => {
      asked.push(query)
      return Promise.resolve(pages.shift() ?? makePage([]))
    },
    streamUrl: (filters: Filters, after: number) => `stream?session=${filters.session_id.join(',')}&after=${String(after)}`,
  }
  const hooks = { arrived: 0, opened: 0, sessions: [] as Session[] }
  const filters = ref<Filters>(emptyFilters)
  const events = effectScope().run(() =>
    useEvents(filters, api, {
      onEventArrived: () => { hooks.arrived += 1 },
      onSession: (session) => { hooks.sessions.push(session) },
      onStreamOpened: () => { hooks.opened += 1 },
    }),
  )
  if (events === undefined) throw new Error('no scope')
  return { events, filters, asked, hooks }
}

const settle = () => new Promise((resolve) => setTimeout(resolve))

describe('useEvents', () => {
  beforeEach(() => {
    FakeEventSource.opened.length = 0
    vi.stubGlobal('EventSource', FakeEventSource)
  })
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('loads the first page, then opens the stream at its head and passes on what the stream sends', async () => {
    // 📦 Given a first page with one row and head cursor 50
    const row = makeEvent('2026-12-03T12:00:00.000Z', { seq: 50 })
    const { events, asked, hooks } = start([makePage([row], null, 50)])
    await settle()
    const live = makeEvent('2026-12-03T12:00:05.000Z', { seq: 51 })
    const session = makeSession({ session_id: 's1' })

    // ⚡ When the stream opens and sends an event and a session
    source(0).send('open')
    source(0).send('audit_event', live, '51')
    source(0).send('session', session)

    // ✅ Then the list holds the new row first, and the hooks heard of the open, the event and the session
    expect(asked).toEqual([{ filters: emptyFilters, limit: 100 }])
    expect(source(0).url).toBe('stream?session=&after=50')
    expect(events.model.value.stream).toBe('live')
    expect(events.model.value.items).toEqual([live, row])
    expect(hooks).toEqual({ arrived: 1, opened: 1, sessions: [session] })
  })

  it('closes the stream and starts again when the filters change', async () => {
    // 📦 Given a loaded list with an open stream
    const { events, filters, asked } = start([makePage([], null, 50), makePage([], null, 60)])
    await settle()
    const next: Filters = { ...emptyFilters, session_id: ['s1'] }

    // ⚡ When the filters change, and the old stream sends one more row
    filters.value = next
    await settle()
    source(0).send('audit_event', makeEvent('2026-12-03T12:00:05.000Z', { seq: 51 }), '51')

    // ✅ Then the old stream is closed and its row is dropped, and a new stream runs for the new filters
    expect(source(0).closed).toBe(true)
    expect(asked[1]).toEqual({ filters: next, limit: 100 })
    expect(source(1).url).toBe('stream?session=s1&after=60')
    expect(events.model.value.items).toEqual([])
  })
})
