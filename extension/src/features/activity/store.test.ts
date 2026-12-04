import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ActivityEvent } from '../../shared/activity.ts'
import type { Model } from './model.ts'
import { createActivity } from './store.ts'

const click: ActivityEvent = { id: 'c1', kind: 'click', at: '2026-12-03T12:00:00.000Z', url: 'https://a.example/' }

describe('createActivity', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  it('renders at most once per animation frame', () => {
    // 📦 Given an activity store
    const renders: Model[] = []
    const dispatch = createActivity((model) => renders.push(model))

    // ⚡ When three events arrive before the next frame
    for (let i = 0; i < 3; i++) dispatch({ type: 'activity_captured', event: click })
    const beforeFrame = renders.length
    vi.advanceTimersToNextFrame()

    // ✅ Then one render ran, after the frame, with the latest model
    expect(beforeFrame).toBe(0)
    expect(renders).toHaveLength(1)
    expect(renders[0]?.counts.click).toBe(3)
  })
})
