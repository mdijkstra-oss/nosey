import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest'
import type { StorageArea } from '../../shared/browser.ts'
import type { KeyEvent } from '@nosey/api'
import type { Outcome } from './client.ts'
import { createForwarder, retryDelay, UNKNOWN_SESSION_RETRY_MS } from './forwarder.ts'
import { QUEUE_STORAGE_KEY, type Queue } from './queue.ts'

const AT = '2026-12-03T12:00:00.000Z'
const T0 = Date.parse(AT)

function navigation(n: number, at = AT): KeyEvent {
  return {
    id: `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`,
    kind: 'navigation',
    at,
    url: `https://a.example/${String(n)}`,
  }
}

function memoryStorage(initial: Queue = []): StorageArea & { saved: Queue[] } {
  const saved: Queue[] = []
  return {
    saved,
    get: () => Promise.resolve({ [QUEUE_STORAGE_KEY]: initial }),
    set: (items) => {
      saved.push(items[QUEUE_STORAGE_KEY] as Queue)
      return Promise.resolve()
    },
  }
}

/** A backend that answers with the given outcomes, then with 'sent'. */
function fakeBackend(outcomes: Outcome[]) {
  const sent: string[] = []
  const send = (event: KeyEvent): Promise<Outcome> => {
    sent.push(event.id)
    return Promise.resolve(outcomes.shift() ?? 'sent')
  }
  return { send, sent }
}

async function settle(forwarder: { idle(): Promise<void> }): Promise<void> {
  await vi.runAllTimersAsync()
  await forwarder.idle()
}

describe('forwarder', () => {
  let warn: MockInstance<typeof console.warn>
  beforeEach(() => {
    vi.useFakeTimers({ now: T0 })
    warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined)
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  const warnings = (): unknown[] => warn.mock.calls.map((call): unknown => call[0])

  it('backs off from 1 s, doubling, to at most 30 s', () => {
    // 📦 Given the first seven attempts
    const attempts = [0, 1, 2, 3, 4, 5, 6]

    // ⚡ When their delays are computed
    const delays = attempts.map(retryDelay)

    // ✅ Then they double and stop at 30 s
    expect(delays).toEqual([1000, 2000, 4000, 8000, 16000, 30000, 30000])
  })

  it('retries a 401 with backoff and then sends', async () => {
    // 📦 Given a backend that answers 401 twice, then 201
    const backend = fakeBackend(['unknown-session', 'unknown-session', 'sent'])
    const storage = memoryStorage()
    const forwarder = createForwarder(backend.send, storage)

    // ⚡ When one event is queued
    forwarder.enqueue(navigation(1))
    await settle(forwarder)

    // ✅ Then it was sent three times, after 1 s and 2 s of waiting, and the stored queue is empty
    expect(backend.sent).toEqual([navigation(1).id, navigation(1).id, navigation(1).id])
    expect(Date.now() - T0).toBe(3000)
    expect(storage.saved.at(-1)).toEqual([])
  })

  it('drops an event the backend rejects with 422 and continues with the next', async () => {
    // 📦 Given a backend that rejects the first event
    const backend = fakeBackend(['drop', 'sent'])
    const forwarder = createForwarder(backend.send, memoryStorage())

    // ⚡ When two events are queued
    forwarder.enqueue(navigation(1))
    forwarder.enqueue(navigation(2))
    await settle(forwarder)

    // ✅ Then each is sent once, nothing waits, and the drop is logged
    expect(backend.sent).toEqual([navigation(1).id, navigation(2).id])
    expect(Date.now() - T0).toBe(0)
    expect(warnings()).toEqual(['nosey: forward: backend rejected the event, dropped it'])
  })

  it('keeps at most 500 events and drops the oldest', () => {
    // 📦 Given a forwarder whose first send never finishes
    const storage = memoryStorage()
    const forwarder = createForwarder(() => new Promise<Outcome>(() => undefined), storage)

    // ⚡ When 502 events are queued
    for (let n = 1; n <= 502; n++) forwarder.enqueue(navigation(n))
    const last = storage.saved.at(-1) ?? []

    // ✅ Then the stored queue holds events 3 to 502
    expect(last).toHaveLength(500)
    expect(last[0]).toEqual(navigation(3))
    expect(last.at(-1)).toEqual(navigation(502))
  })

  it('copies every queue change to storage', async () => {
    // 📦 Given a backend that accepts everything
    const storage = memoryStorage()
    const forwarder = createForwarder(fakeBackend([]).send, storage)

    // ⚡ When one event is queued and sent
    forwarder.enqueue(navigation(1))
    await settle(forwarder)

    // ✅ Then storage saw the queue with the event, then the empty queue
    expect(storage.saved).toEqual([[navigation(1)], []])
  })

  it('sends restored events before the events queued since', async () => {
    // 📦 Given storage that holds an event from an earlier service worker
    const backend = fakeBackend([])
    const forwarder = createForwarder(backend.send, memoryStorage([navigation(1)]))

    // ⚡ When a new event is queued and the queue is restored
    forwarder.enqueue(navigation(2))
    await forwarder.restore()
    await settle(forwarder)

    // ✅ Then all events are sent, the restored one first after the one already in flight
    expect(backend.sent).toEqual([navigation(2).id, navigation(1).id])
  })

  it('drops an event whose session stays unknown for 24 hours after its capture and sends the next', async () => {
    // 📦 Given a backend that answers 401 to the first event and accepts the second
    const sent: string[] = []
    const send = (event: KeyEvent): Promise<Outcome> => {
      sent.push(event.id)
      return Promise.resolve(event.id === navigation(1).id ? 'unknown-session' : 'sent')
    }
    const forwarder = createForwarder(send, memoryStorage())

    // ⚡ When two events are queued
    forwarder.enqueue(navigation(1))
    forwarder.enqueue(navigation(2))
    await settle(forwarder)

    // ✅ Then the first event is dropped at its first try after 24 hours, and the second is sent once
    expect(Date.now() - T0).toBeGreaterThanOrEqual(UNKNOWN_SESSION_RETRY_MS)
    expect(Date.now() - T0).toBeLessThan(UNKNOWN_SESSION_RETRY_MS + 30_000)
    expect(sent.filter((id) => id === navigation(2).id)).toHaveLength(1)
    expect(warnings()).toEqual(['nosey: forward: session still unknown to the backend, dropped the event'])
  })

  it('keeps retrying a 429 past the unknown-session limit', async () => {
    // 📦 Given a backend that answers 429 until the unknown-session limit has passed, then accepts
    let calls = 0
    const send = (): Promise<Outcome> => {
      calls++
      return Promise.resolve(Date.now() - T0 > UNKNOWN_SESSION_RETRY_MS ? 'sent' : 'retry')
    }
    const forwarder = createForwarder(send, memoryStorage())

    // ⚡ When one event is queued
    forwarder.enqueue(navigation(1))
    await settle(forwarder)

    // ✅ Then it is sent in the end and nothing is dropped
    expect(Date.now() - T0).toBeGreaterThan(UNKNOWN_SESSION_RETRY_MS)
    expect(calls).toBeGreaterThan(2000)
    expect(warnings()).toEqual([])
  })

  it('measures the unknown-session limit from the capture time, so a restored old event drops at its first 401', async () => {
    // 📦 Given an event from an earlier service worker, captured 24 hours ago, and a backend that answers 401 once
    const backend = fakeBackend(['unknown-session'])
    const old = navigation(1, new Date(T0 - UNKNOWN_SESSION_RETRY_MS).toISOString())
    const forwarder = createForwarder(backend.send, memoryStorage([old]))

    // ⚡ When the queue is restored
    await forwarder.restore()
    await settle(forwarder)

    // ✅ Then the event is sent once and dropped without a wait
    expect(backend.sent).toEqual([old.id])
    expect(Date.now() - T0).toBe(0)
    expect(warnings()).toEqual(['nosey: forward: session still unknown to the backend, dropped the event'])
  })
})
