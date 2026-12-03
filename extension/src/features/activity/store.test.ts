import { describe, expect, it } from 'vitest'
import type { ActivityEvent } from '../../shared/activity/activity-event.ts'
import type { Model } from './model.ts'
import { createActivity } from './store.ts'

const click: ActivityEvent = { id: 'c1', kind: 'click', at: '2026-12-03T12:00:00.000Z', url: 'https://a.example/' }

describe('createActivity', () => {
  it('renders at most once per animation frame', () => {
    // 📦 Given a store with a manual frame queue
    const frames: (() => void)[] = []
    const renders: Model[] = []
    const activity = createActivity({ render: (model) => renders.push(model), requestFrame: (cb) => frames.push(cb) })

    // ⚡ When three events arrive before the frame runs
    for (let i = 0; i < 3; i++) activity.dispatch({ type: 'activity_captured', event: click })
    const requested = frames.length
    frames.forEach((frame) => {
      frame()
    })

    // ✅ Then one frame was requested and it rendered the latest model
    expect(requested).toBe(1)
    expect(renders).toHaveLength(1)
    expect(renders[0]?.counts.click).toBe(3)
  })
})
