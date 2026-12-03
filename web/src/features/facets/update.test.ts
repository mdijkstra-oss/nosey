import { describe, expect, it } from 'vitest'
import { emptyFilters } from '../../shared/api/filters'
import { REFRESH_INTERVAL_MS } from './model'
import { init, update } from './update'

const facets = { kind: [], host: [], path_pattern: [], is_sensitive: [], session_id: [] }

describe('facets update', () => {
  it('fetches at start and shows the answer of the current generation only', () => {
    // 📦 Given a started slice
    const [model, effects] = init(emptyFilters, 0)

    // ⚡ When an old and a current answer arrive
    const [stale] = update(model, { type: 'Loaded', generation: 0, facets })
    const [current] = update(model, { type: 'Loaded', generation: 1, facets })

    // ✅ Then only the current one is shown
    expect(effects).toEqual([{ type: 'Fetch', generation: 1, filters: emptyFilters }])
    expect(stale).toBe(model)
    expect(current.facets).toBe(facets)
  })

  it('refreshes at once when the last request is older than the interval', () => {
    // 📦 Given a request at time 0
    const [model] = init(emptyFilters, 0)

    // ⚡ When an event arrives after the interval
    const [next, effects] = update(model, { type: 'EventArrived', now: REFRESH_INTERVAL_MS })

    // ✅ Then the counts load again now
    expect(effects).toEqual([{ type: 'Fetch', generation: 2, filters: emptyFilters }])
    expect(next.lastRequestAt).toBe(REFRESH_INTERVAL_MS)
  })

  it('schedules one refresh for a burst of events inside the interval', () => {
    // 📦 Given a request at time 0
    const [model] = init(emptyFilters, 0)

    // ⚡ When three events arrive within 2 seconds and the timer fires
    const [first, firstEffects] = update(model, { type: 'EventArrived', now: 500 })
    const [second, secondEffects] = update(first, { type: 'EventArrived', now: 900 })
    const [third, thirdEffects] = update(second, { type: 'EventArrived', now: 1500 })
    const [fired, firedEffects] = update(third, { type: 'RefreshTimerFired', now: 2000 })

    // ✅ Then one timer covers all three and one fetch follows
    expect(firstEffects).toEqual([{ type: 'ScheduleRefresh', delayMs: 1500 }])
    expect(secondEffects).toEqual([])
    expect(thirdEffects).toEqual([])
    expect(firedEffects).toEqual([{ type: 'Fetch', generation: 2, filters: emptyFilters }])
    expect(fired.refreshScheduled).toBe(false)
  })

  it('cancels a pending refresh when the filters change', () => {
    // 📦 Given a scheduled refresh
    const [model] = init(emptyFilters, 0)
    const [scheduled] = update(model, { type: 'EventArrived', now: 100 })
    const filters = { ...emptyFilters, kind: ['navigation' as const] }

    // ⚡ When the filters change
    const [next, effects] = update(scheduled, { type: 'FiltersChanged', filters, now: 200 })

    // ✅ Then the timer is cancelled and the new filters load
    expect(effects).toEqual([{ type: 'CancelRefresh' }, { type: 'Fetch', generation: 2, filters }])
    expect(next.refreshScheduled).toBe(false)
  })

  it('ignores a timer that fires after it was cancelled', () => {
    // 📦 Given a slice with no scheduled refresh
    const [model] = init(emptyFilters, 0)

    // ⚡ When a late timer fires
    const [next, effects] = update(model, { type: 'RefreshTimerFired', now: 5000 })

    // ✅ Then nothing happens
    expect(next).toBe(model)
    expect(effects).toEqual([])
  })

  it('keeps the old counts when a refresh fails', () => {
    // 📦 Given loaded counts
    const [model] = init(emptyFilters, 0)
    const [loaded] = update(model, { type: 'Loaded', generation: 1, facets })
    const [refreshing] = update(loaded, { type: 'EventArrived', now: 3000 })

    // ⚡ When the refresh fails
    const [next] = update(refreshing, { type: 'Failed', generation: 2, error: 'down' })

    // ✅ Then the counts stay and the error shows
    expect(next.facets).toBe(facets)
    expect(next.error).toBe('down')
  })
})
