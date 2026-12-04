import { describe, expect, it } from 'vitest'
import { emptyFilters } from '../../shared/api/filters'
import { init, update } from './update'

const facets = { kind: [], host: [], path_pattern: [], is_sensitive: [], session_id: [] }

describe('facets update', () => {
  it('fetches at start and shows the answer of the current generation only', () => {
    // 📦 Given a started slice
    const [model, effects] = init(emptyFilters)

    // ⚡ When an old and a current answer arrive
    const [stale] = update(model, { type: 'Loaded', generation: 0, facets })
    const [current] = update(model, { type: 'Loaded', generation: 1, facets })

    // ✅ Then only the current one is shown
    expect(effects).toEqual([{ type: 'Fetch', generation: 1, filters: emptyFilters }])
    expect(stale).toBe(model)
    expect(current.facets).toBe(facets)
  })

  it('fetches the counts again on a refresh', () => {
    // 📦 Given loaded counts
    const [model] = init(emptyFilters)
    const [loaded] = update(model, { type: 'Loaded', generation: 1, facets })

    // ⚡ When a refresh is requested
    const [next, effects] = update(loaded, { type: 'RefreshRequested' })

    // ✅ Then a new generation loads and the old counts stay visible
    expect(effects).toEqual([{ type: 'Fetch', generation: 2, filters: emptyFilters }])
    expect(next.facets).toBe(facets)
  })

  it('fetches for new filters and ignores equal ones', () => {
    // 📦 Given a started slice
    const [model] = init(emptyFilters)
    const filters = { ...emptyFilters, kind: ['navigation' as const] }

    // ⚡ When the same filters and then new filters arrive
    const [same, sameEffects] = update(model, { type: 'FiltersChanged', filters: { ...emptyFilters } })
    const [, newEffects] = update(model, { type: 'FiltersChanged', filters })

    // ✅ Then only the new filters load
    expect(same).toBe(model)
    expect(sameEffects).toEqual([])
    expect(newEffects).toEqual([{ type: 'Fetch', generation: 2, filters }])
  })

  it('keeps the old counts when a refresh fails', () => {
    // 📦 Given loaded counts and a refresh in flight
    const [model] = init(emptyFilters)
    const [loaded] = update(model, { type: 'Loaded', generation: 1, facets })
    const [refreshing] = update(loaded, { type: 'RefreshRequested' })

    // ⚡ When the refresh fails
    const [next] = update(refreshing, { type: 'Failed', generation: 2, error: 'down' })

    // ✅ Then the counts stay and the error shows
    expect(next.facets).toBe(facets)
    expect(next.error).toBe('down')
  })
})
