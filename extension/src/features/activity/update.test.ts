import { describe, expect, it } from 'vitest'
import type { ActivityEvent } from '../../shared/activity/activity-event.ts'
import { initialModel } from './model.ts'
import { update } from './update.ts'

const click: ActivityEvent = { id: 'c1', kind: 'click', at: '2026-12-03T12:00:00.000Z', url: 'https://a.example/' }

describe('activity update', () => {
  it('keeps the last event, counts it and asks for a render', () => {
    // 📦 Given the initial model
    const model = initialModel

    // ⚡ When two clicks are captured
    const [once] = update(model, { type: 'activity_captured', event: click })
    const [twice, effects] = update(once, { type: 'activity_captured', event: { ...click, id: 'c2' } })

    // ✅ Then the counter is 2 and the last event is the second click
    expect(twice.counts.click).toBe(2)
    expect(twice.last?.id).toBe('c2')
    expect(effects).toEqual([{ type: 'render' }])
  })

  it('records a navigation when the observed URL changes, not when only the fragment does', () => {
    // 📦 Given a model that has seen a URL
    const [seen] = update(initialModel, { type: 'url_observed', id: 'u1', url: 'https://a.example/p', at: click.at })

    // ⚡ When a fragment-only change and then a path change are observed
    const [afterHash, hashEffects] = update(seen, { type: 'url_observed', id: 'u2', url: 'https://a.example/p#x', at: click.at })
    const [afterPath] = update(afterHash, { type: 'url_observed', id: 'u3', url: 'https://a.example/q', at: click.at })

    // ✅ Then only the path change counts as a navigation
    expect(hashEffects).toEqual([])
    expect(afterPath.counts.navigation).toBe(1)
    expect(afterPath.last).toEqual({ id: 'u3', kind: 'navigation', at: click.at, url: 'https://a.example/q' })
  })

  it('does not change the model it is given', () => {
    // 📦 Given the initial model
    const before = structuredClone(initialModel)

    // ⚡ When a click is captured
    update(initialModel, { type: 'activity_captured', event: click })

    // ✅ Then the initial model is unchanged
    expect(initialModel).toEqual(before)
  })
})
