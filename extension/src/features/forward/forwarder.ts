import type { KeyEvent } from '../../shared/contract/ingest.ts'
import { backoffDelay } from './backoff.ts'
import type { SendOutcome } from './client.ts'
import { append, MAX_QUEUE_SIZE, type Queue, type QueueStore } from './queue.ts'

// The backend rejects an `occurred_at` more than 5 minutes from its clock (architecture/BACKEND.md), so a
// session that is still unknown after 4 minutes is unlikely to become useful, and the event would block the queue.
export const UNKNOWN_SESSION_RETRY_MS = 4 * 60_000

export type ForwarderDeps = {
  readonly send: (event: KeyEvent) => Promise<SendOutcome>
  readonly store: QueueStore
  readonly sleep: (ms: number) => Promise<void>
  readonly now: () => number
  readonly log: (message: string, event?: KeyEvent) => void
  readonly maxSize?: number
}

export type Forwarder = {
  enqueue(event: KeyEvent): void
  /** Puts events saved by an earlier service worker before the events queued since. */
  restore(): Promise<void>
  /** Resolves when no send loop runs. */
  idle(): Promise<void>
}

// One send at a time from one FIFO queue. That keeps every tab's events in order, and a retry
// holds back the events behind it instead of letting them overtake it.
export function createForwarder(deps: ForwarderDeps): Forwarder {
  const maxSize = deps.maxSize ?? MAX_QUEUE_SIZE
  let queue: Queue = []
  let loop: Promise<void> | null = null
  // A restored event starts a new deadline: the first attempt of an earlier service worker is not stored.
  const firstAttempt = new Map<string, number>()

  const replace = (next: Queue): void => {
    queue = next
    deps.store.save(queue).catch(() => {
      deps.log('forward: could not copy the queue to storage.session')
    })
  }

  const add = (events: Queue, position: 'front' | 'back'): void => {
    const result = position === 'back' ? append(queue, events, maxSize) : append(events, queue, maxSize)
    for (const event of result.dropped) deps.log('forward: queue full, dropped the oldest event', event)
    replace(result.queue)
    kick()
  }

  // Events can arrive after drain saw an empty queue but before its promise settled, so the
  // loop checks again when it ends.
  const kick = (): void => {
    if (loop !== null) return
    loop = drain().finally(() => {
      loop = null
      if (queue.length > 0) kick()
    })
  }

  const drain = async (): Promise<void> => {
    let attempt = 0
    for (let head = queue[0]; head !== undefined; head = queue[0]) {
      if (!firstAttempt.has(head.id)) firstAttempt.set(head.id, deps.now())
      const outcome = await deps.send(head)
      const expired = deps.now() - (firstAttempt.get(head.id) ?? 0) >= UNKNOWN_SESSION_RETRY_MS
      if (outcome === 'retry' || (outcome === 'unknown-session' && !expired)) {
        await deps.sleep(backoffDelay(attempt))
        attempt += 1
        continue
      }
      attempt = 0
      if (outcome === 'drop') deps.log('forward: backend rejected the event, dropped it', head)
      if (outcome === 'unknown-session') deps.log('forward: session still unknown to the backend, dropped the event', head)
      firstAttempt.delete(head.id)
      // The head can already be gone: an overflow during the send drops the oldest event.
      const sent = head
      replace(queue.filter((event) => event !== sent))
    }
  }

  return {
    enqueue(event) {
      add([event], 'back')
    },
    async restore() {
      const saved = await deps.store.load()
      if (saved.length > 0) add(saved, 'front')
    },
    async idle() {
      while (loop !== null) await loop
    },
  }
}
