import { describe, expect, it } from 'vitest'
import type { KeyValueStore } from '../../shared/browser/browser.ts'
import { QUEUE_STORAGE_KEY, storageQueueStore } from './queue.ts'

const valid = { id: '7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11', kind: 'navigation', at: '2026-12-03T12:00:00.000Z', url: 'https://a.example/' }

function fakeStorage(initial: Record<string, unknown>): KeyValueStore & { data: Record<string, unknown> } {
  const data = { ...initial }
  return {
    data,
    get: (key) => Promise.resolve(data[key]),
    set: (key, value) => {
      data[key] = value
      return Promise.resolve()
    },
  }
}

describe('storageQueueStore', () => {
  it('restores only events that match the schema', async () => {
    // 📦 Given storage with one valid and two invalid entries
    const storage = fakeStorage({ [QUEUE_STORAGE_KEY]: [valid, { ...valid, kind: 'click' }, 'junk'] })

    // ⚡ When the queue is loaded
    const queue = await storageQueueStore(storage).load()

    // ✅ Then only the valid event remains
    expect(queue).toEqual([valid])
  })

  it('writes the queue under its key', async () => {
    // 📦 Given empty storage
    const storage = fakeStorage({})

    // ⚡ When a queue is saved
    await storageQueueStore(storage).save([])

    // ✅ Then storage holds it
    expect(storage.data).toEqual({ [QUEUE_STORAGE_KEY]: [] })
  })
})
