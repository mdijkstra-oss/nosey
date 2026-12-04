import type { StorageArea } from '../../shared/browser.ts'
import type { KeyEvent } from '@nosey/api'
import type { Outcome } from './client.ts'
import { keepNewest, loadQueue, saveQueue, type Queue } from './queue.ts'

// A started webhook that failed during a backend outage comes again hours later: Webfuse retries after 5 minutes,
// then up to 12 hours apart (https://dev.webfu.se/webhooks/). The backend takes events until 24 hours after the
// session start (architecture/BACKEND.md), so the limit matches. It counts from `at`, so a restart does not reset it.
export const UNKNOWN_SESSION_RETRY_MS = 24 * 60 * 60_000
const FIRST_RETRY_DELAY_MS = 1_000
const MAX_RETRY_DELAY_MS = 30_000

/** Delay before retry number `attempt` (0-based): 1 s, doubling, at most 30 s. */
export function retryDelay(attempt: number): number {
  return Math.min(FIRST_RETRY_DELAY_MS * 2 ** attempt, MAX_RETRY_DELAY_MS)
}

export type Forwarder = {
  enqueue(event: KeyEvent): void
  /** Puts the events saved by an earlier service worker before the events queued since. */
  restore(): Promise<void>
  /** Resolves when the queue is empty. */
  idle(): Promise<void>
}

const sleep = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms))

const warn = (message: string, event: KeyEvent): void => {
  console.warn(`nosey: forward: ${message}`, event.kind, event.id)
}

// One send at a time from one FIFO queue (architecture/EXTENSION.md, Forward). That keeps every tab's
// events in order, and a retry holds back the events behind it.
export function createForwarder(send: (event: KeyEvent) => Promise<Outcome>, storage: StorageArea): Forwarder {
  let queue: Queue = []
  let draining: Promise<void> | null = null

  const setQueue = (next: Queue): void => {
    queue = next
    saveQueue(storage, queue).catch(() => {
      console.warn('nosey: forward: could not copy the queue to storage.session')
    })
  }

  /** Keeps the newest events, saves the queue and starts sending. */
  const replaceQueue = (next: Queue): void => {
    const { kept, dropped } = keepNewest(next)
    for (const event of dropped) warn('queue full, dropped the oldest event', event)
    setQueue(kept)
    startDraining()
  }

  // Events can arrive after the loop saw an empty queue but before its promise settled.
  const startDraining = (): void => {
    draining ??= drain().finally(() => {
      draining = null
      if (queue.length > 0) startDraining()
    })
  }

  const drain = async (): Promise<void> => {
    for (;;) {
      const head = queue[0]
      if (head === undefined) return
      if (await deliver(head)) setQueue(queue.filter((event) => event !== head))
    }
  }

  /** Sends until the event is sent or dropped (true), or until it is no longer the head of the queue (false). */
  const deliver = async (event: KeyEvent): Promise<boolean> => {
    for (let attempt = 0; queue[0] === event; attempt++) {
      const outcome = await send(event)
      if (outcome === 'sent') return true
      if (outcome === 'drop') {
        warn('backend rejected the event, dropped it', event)
        return true
      }
      if (outcome === 'unknown-session' && Date.now() - Date.parse(event.at) >= UNKNOWN_SESSION_RETRY_MS) {
        warn('session still unknown to the backend, dropped the event', event)
        return true
      }
      await sleep(retryDelay(attempt))
    }
    return false
  }

  return {
    enqueue(event) {
      replaceQueue([...queue, event])
    },
    async restore() {
      const saved = await loadQueue(storage)
      if (saved.length > 0) replaceQueue([...saved, ...queue])
    },
    async idle() {
      while (draining !== null) await draining
    },
  }
}
