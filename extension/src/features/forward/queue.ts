import type { StorageArea } from '../../shared/browser.ts'
import type { KeyEvent } from '@nosey/api'

export const MAX_QUEUE_SIZE = 500
export const QUEUE_STORAGE_KEY = 'nosey.forwardQueue'

export type Queue = readonly KeyEvent[]

export function keepNewest(events: Queue, max: number = MAX_QUEUE_SIZE): { kept: Queue; dropped: Queue } {
  const overflow = Math.max(0, events.length - max)
  return { kept: events.slice(overflow), dropped: events.slice(0, overflow) }
}

// Only saveQueue writes this key. An event the backend no longer accepts gets a 4xx, and the forwarder drops it.
export async function loadQueue(storage: StorageArea): Promise<Queue> {
  const stored = (await storage.get(QUEUE_STORAGE_KEY))[QUEUE_STORAGE_KEY]
  return Array.isArray(stored) ? (stored as Queue) : []
}

export function saveQueue(storage: StorageArea, queue: Queue): Promise<void> {
  return storage.set({ [QUEUE_STORAGE_KEY]: queue })
}
