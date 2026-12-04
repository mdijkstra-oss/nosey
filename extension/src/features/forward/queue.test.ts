import { describe, expect, it } from 'vitest'
import type { StorageArea } from '../../shared/browser.ts'
import { keepNewest, loadQueue, QUEUE_STORAGE_KEY, saveQueue } from './queue.ts'

const valid = { id: '7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11', kind: 'navigation', at: '2026-12-03T12:00:00.000Z', url: 'https://a.example/' } as const

function memoryStorage(initial: Record<string, unknown>): StorageArea & { data: Record<string, unknown> } {
  const data = { ...initial }
  return {
    data,
    get: (key) => Promise.resolve({ [key]: data[key] }),
    set: (items) => {
      Object.assign(data, items)
      return Promise.resolve()
    },
  }
}

describe('forward queue', () => {
  it('restores only events that match the schema', async () => {
    // 📦 Given storage with one valid and two invalid entries
    const storage = memoryStorage({ [QUEUE_STORAGE_KEY]: [valid, { ...valid, kind: 'click' }, 'junk'] })

    // ⚡ When the queue is loaded
    const queue = await loadQueue(storage)

    // ✅ Then only the valid event remains
    expect(queue).toEqual([valid])
  })

  it('writes the queue under its key', async () => {
    // 📦 Given empty storage
    const storage = memoryStorage({})

    // ⚡ When a queue is saved
    await saveQueue(storage, [valid])

    // ✅ Then storage holds it
    expect(storage.data).toEqual({ [QUEUE_STORAGE_KEY]: [valid] })
  })

  it('keeps the newest events', () => {
    // 📦 Given three events and room for two
    const events = [1, 2, 3].map((n) => ({ ...valid, url: `https://a.example/${String(n)}` }))

    // ⚡ When the queue is cut
    const { kept, dropped } = keepNewest(events, 2)

    // ✅ Then the oldest one is dropped
    expect(kept).toEqual(events.slice(1))
    expect(dropped).toEqual(events.slice(0, 1))
  })
})
