import { keyEventSchema, type KeyEvent } from '../../shared/contract/ingest.ts'
import type { KeyValueStore } from '../../shared/browser/browser.ts'

export const MAX_QUEUE_SIZE = 500
export const QUEUE_STORAGE_KEY = 'nosey.forwardQueue'

export type Queue = readonly KeyEvent[]

/** Appends and keeps the newest `max` events. */
export function append(queue: Queue, events: Queue, max: number = MAX_QUEUE_SIZE): { queue: Queue; dropped: Queue } {
  const all = [...queue, ...events]
  const overflow = Math.max(0, all.length - max)
  return { queue: all.slice(overflow), dropped: all.slice(0, overflow) }
}

export type QueueStore = {
  load(): Promise<Queue>
  save(queue: Queue): Promise<void>
}

// Storage can hold data from an older version, so only events that still match the schema are restored.
export function storageQueueStore(storage: KeyValueStore): QueueStore {
  return {
    async load() {
      const stored = await storage.get(QUEUE_STORAGE_KEY)
      if (!Array.isArray(stored)) return []
      return stored.flatMap((item: unknown) => {
        const parsed = keyEventSchema.safeParse(item)
        return parsed.success ? [parsed.data] : []
      })
    },
    save: (queue) => storage.set(QUEUE_STORAGE_KEY, queue),
  }
}
