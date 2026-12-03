import { describe, expect, it } from 'vitest'
import type { KeyEvent } from '../../shared/contract/ingest.ts'
import { manualTimers } from '../../testing/manual-timers.ts'
import type { SendOutcome } from './client.ts'
import { createForwarder, UNKNOWN_SESSION_RETRY_MS } from './forwarder.ts'
import type { Queue, QueueStore } from './queue.ts'

function navigation(n: number): KeyEvent {
  return {
    id: `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`,
    kind: 'navigation',
    at: '2026-12-03T12:00:00.000Z',
    url: `https://a.example/${String(n)}`,
  }
}

function memoryStore(initial: Queue = []): QueueStore & { saved: Queue[] } {
  const saved: Queue[] = []
  return { saved, load: () => Promise.resolve(initial), save: (queue) => (saved.push(queue), Promise.resolve()) }
}

function setup(outcomes: SendOutcome[], store = memoryStore()) {
  const sent: string[] = []
  const delays: number[] = []
  const logs: string[] = []
  const timers = manualTimers()
  const forwarder = createForwarder({
    send: (event) => {
      sent.push(event.id)
      return Promise.resolve(outcomes.shift() ?? 'sent')
    },
    store,
    // The clock moves by the backoff delay at once, so a test does not wait in real time.
    sleep: (ms) => {
      delays.push(ms)
      timers.advance(ms)
      return Promise.resolve()
    },
    now: () => timers.now(),
    log: (message) => logs.push(message),
  })
  return { forwarder, sent, delays, logs, store, timers }
}

describe('forwarder', () => {
  it('retries a 401 with backoff and then sends', async () => {
    // 📦 Given a backend that answers 401 twice, then 201
    const { forwarder, sent, delays, store } = setup(['unknown-session', 'unknown-session', 'sent'])

    // ⚡ When one event is queued
    forwarder.enqueue(navigation(1))
    await forwarder.idle()

    // ✅ Then it was sent three times, waiting 1 s and 2 s, and the stored queue is empty
    expect(sent).toEqual([navigation(1).id, navigation(1).id, navigation(1).id])
    expect(delays).toEqual([1000, 2000])
    expect(store.saved.at(-1)).toEqual([])
  })

  it('drops an event the backend rejects with 400 and continues with the next', async () => {
    // 📦 Given a backend that rejects the first event
    const { forwarder, sent, delays, logs } = setup(['drop', 'sent'])

    // ⚡ When two events are queued
    forwarder.enqueue(navigation(1))
    forwarder.enqueue(navigation(2))
    await forwarder.idle()

    // ✅ Then each is sent once, nothing waits, and the drop is logged
    expect(sent).toEqual([navigation(1).id, navigation(2).id])
    expect(delays).toEqual([])
    expect(logs).toEqual(['forward: backend rejected the event, dropped it'])
  })

  it('keeps at most 500 events and drops the oldest', () => {
    // 📦 Given a forwarder whose first send never finishes
    const store = memoryStore()
    const forwarder = createForwarder({
      send: () => new Promise<SendOutcome>(() => undefined),
      store,
      sleep: () => Promise.resolve(),
      now: () => 0,
      log: () => undefined,
    })

    // ⚡ When 502 events are queued
    for (let n = 1; n <= 502; n++) forwarder.enqueue(navigation(n))
    const last = store.saved.at(-1) ?? []

    // ✅ Then the stored queue holds events 3 to 502
    expect(last).toHaveLength(500)
    expect(last[0]).toEqual(navigation(3))
    expect(last.at(-1)).toEqual(navigation(502))
  })

  it('copies every queue change to storage', async () => {
    // 📦 Given a backend that accepts everything
    const { forwarder, store } = setup([])

    // ⚡ When one event is queued and sent
    forwarder.enqueue(navigation(1))
    await forwarder.idle()

    // ✅ Then storage saw the queue with the event, then the empty queue
    expect(store.saved).toEqual([[navigation(1)], []])
  })

  it('sends restored events before the events queued since', async () => {
    // 📦 Given storage that holds an event from an earlier service worker
    const { forwarder, sent } = setup([], memoryStore([navigation(1)]))

    // ⚡ When a new event is queued and the queue is restored
    forwarder.enqueue(navigation(2))
    await forwarder.restore()
    await forwarder.idle()

    // ✅ Then all events are sent, the restored one first after the one already in flight
    expect(sent).toEqual([navigation(2).id, navigation(1).id])
  })

  it('drops an event whose session stays unknown for 4 minutes and sends the next', async () => {
    // 📦 Given a backend that answers 401 to the 13 tries that fit in 4 minutes of backoff, then accepts
    const outcomes: SendOutcome[] = Array.from({ length: 13 }, () => 'unknown-session')
    const { forwarder, sent, delays, logs, timers } = setup(outcomes)

    // ⚡ When two events are queued
    forwarder.enqueue(navigation(1))
    forwarder.enqueue(navigation(2))
    await forwarder.idle()

    // ✅ Then the first event is dropped at its first try after 4 minutes, and the second is sent once
    expect(sent.filter((id) => id === navigation(1).id)).toHaveLength(13)
    expect(sent.filter((id) => id === navigation(2).id)).toHaveLength(1)
    expect(timers.now()).toBe(241_000)
    expect(timers.now()).toBeGreaterThanOrEqual(UNKNOWN_SESSION_RETRY_MS)
    expect(delays).toHaveLength(12)
    expect(logs).toContain('forward: session still unknown to the backend, dropped the event')
  })

  it('keeps retrying a 429 after 4 minutes', async () => {
    // 📦 Given a backend that answers 429 for six minutes of retries, then accepts
    const outcomes: SendOutcome[] = Array.from({ length: 15 }, () => 'retry')
    const { forwarder, sent, logs, timers } = setup(outcomes)

    // ⚡ When one event is queued
    forwarder.enqueue(navigation(1))
    await forwarder.idle()

    // ✅ Then it is sent in the end and nothing is dropped
    expect(timers.now()).toBeGreaterThan(UNKNOWN_SESSION_RETRY_MS)
    expect(sent).toHaveLength(16)
    expect(logs).toEqual([])
  })
})
