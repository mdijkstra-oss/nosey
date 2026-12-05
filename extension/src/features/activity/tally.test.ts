import { describe, expect, it } from 'vitest'
import type { ActivityEvent, ActivityKind } from '../../shared/activity.ts'
import { add, emptyState, isActivityState } from './tally.ts'

const event = (kind: ActivityKind, id: string): ActivityEvent => ({ id, kind, at: '2026-12-04T19:00:00.000Z', url: 'https://a.example/' })

describe('activity tally', () => {
  it('counts each event by kind and keeps the last one', () => {
    // 📦 Given two clicks and a submit
    const events = [event('click', '1'), event('click', '2'), event('submit', '3')]

    // ⚡ When they are added in order
    const state = events.reduce(add, emptyState())

    // ✅ Then the counts and the last event match
    expect(state.counts).toMatchObject({ click: 2, submit: 1, navigation: 0 })
    expect(state.last?.id).toBe('3')
  })

  it('accepts a state and refuses another shape', () => {
    // 📦 Given a real state and three wrong replies
    const state = add(emptyState(), event('click', '1'))
    const wrong = [undefined, { last: null }, { last: null, counts: { click: '1' } }]

    // ⚡ When each is checked
    const results = wrong.map(isActivityState)

    // ✅ Then only the state passes
    expect(isActivityState(state)).toBe(true)
    expect(isActivityState(emptyState())).toBe(true)
    expect(results).toEqual([false, false, false])
  })
})
