import type { StorageArea } from '../../shared/browser.ts'
import { keyEventSchema, type KeyEvent } from '../../shared/contract.ts'

export const MAX_QUEUE_SIZE = 500
export const QUEUE_STORAGE_KEY = 'nosey.forwardQueue'

export type Queue = readonly KeyEvent[]

export function keepNewest(events: Queue, max: number = MAX_QUEUE_SIZE): { kept: Queue; dropped: Queue } {
  const overflow = Math.max(0, events.length - max)
  return { kept: events.slice(overflow), dropped: events.slice(0, overflow) }
}

// Storage can hold data from an older version, so only events that still match the schema are restored.
export async function loadQueue(storage: StorageArea): Promise<Queue> {
  const stored = (await storage.get(QUEUE_STORAGE_KEY))[QUEUE_STORAGE_KEY]
  if (!Array.isArray(stored)) return []
  return stored.flatMap((item: unknown) => {
    const parsed = keyEventSchema.safeParse(item)
    return parsed.success ? [parsed.data] : []
  })
}

export function saveQueue(storage: StorageArea, queue: Queue): Promise<void> {
  return storage.set({ [QUEUE_STORAGE_KEY]: queue })
}
