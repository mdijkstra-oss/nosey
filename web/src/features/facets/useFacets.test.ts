import type { Facets } from '@nosey/api'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, ref } from 'vue'
import { emptyFilters, type Filters } from '../../shared/api/filters'
import { useFacets } from './useFacets'

const counts: Facets = { kind: [], host: [], path_pattern: [], is_sensitive: [], session_id: [] }

/** A facets API that answers each call with the next queued result. */
function start(results: (Facets | Error)[] = []) {
  const asked: Filters[] = []
  const api = {
    facets: (filters: Filters) => {
      asked.push(filters)
      const next = results.shift() ?? counts
      return next instanceof Error ? Promise.reject(next) : Promise.resolve(next)
    },
  }
  const filters = ref<Filters>(emptyFilters)
  const facets = effectScope().run(() => useFacets(filters, api))
  if (facets === undefined) throw new Error('no scope')
  return { facets, filters, asked }
}

const settle = () => vi.advanceTimersByTimeAsync(0)

describe('useFacets', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  it('loads at start and again for new filters, not for equal ones', async () => {
    // 📦 Given loaded counts
    const { facets, filters, asked } = start()
    await settle()
    const navigation: Filters = { ...emptyFilters, kind: ['navigation'] }

    // ⚡ When equal filters and then new filters arrive
    filters.value = { ...emptyFilters }
    await settle()
    filters.value = navigation
    await settle()

    // ✅ Then only the start and the new filters were loaded
    expect(asked).toEqual([emptyFilters, navigation])
    expect(facets.status.value).toBe('ready')
    expect(facets.facets.value).toEqual(counts)
  })

  it('keeps the old counts when a refresh fails', async () => {
    // 📦 Given loaded counts and a refresh that fails
    const { facets } = start([counts, new Error('down')])
    await settle()

    // ⚡ When an event arrives
    facets.eventArrived()
    await settle()

    // ✅ Then the counts stay and the error shows
    expect(facets.facets.value).toBe(counts)
    expect(facets.status.value).toBe('failed')
    expect(facets.error.value).toBe('Request failed.')
  })

  it('refreshes at most once every 2 seconds while events stream in', async () => {
    // 📦 Given loaded counts
    const { facets, asked } = start()
    await settle()

    // ⚡ When ten events arrive within one second, and 2 seconds pass
    for (let i = 0; i < 10; i++) {
      facets.eventArrived()
      await vi.advanceTimersByTimeAsync(100)
    }
    const withinWindow = asked.length
    await vi.advanceTimersByTimeAsync(2000)

    // ✅ Then the first event refreshed at once and the rest made one trailing refresh
    expect(withinWindow).toBe(2)
    expect(asked).toHaveLength(3)
  })
})
