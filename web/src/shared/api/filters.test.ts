import { describe, expect, it } from 'vitest'
import { emptyFilters, filtersEqual, filtersFromParams, filtersToParams, hasFilters, selections, toggleFilter } from './filters'

describe('filters', () => {
  it('adds a value on the first toggle and removes it on the second', () => {
    // 📦 Given no filters
    const selection = { facet: 'host', value: 'shop.example.com' } as const

    // ⚡ When one value is toggled twice
    const once = toggleFilter(emptyFilters, selection)
    const twice = toggleFilter(once, selection)

    // ✅ Then it is first present, then gone
    expect(once.host).toEqual(['shop.example.com'])
    expect(twice.host).toEqual([])
  })

  it('writes repeated parameters in a fixed order', () => {
    // 📦 Given filters with values added in two different orders
    const a = toggleFilter(toggleFilter(emptyFilters, { facet: 'kind', value: 'navigation' }), { facet: 'kind', value: 'form_submitted' })
    const b = toggleFilter(toggleFilter(emptyFilters, { facet: 'kind', value: 'form_submitted' }), { facet: 'kind', value: 'navigation' })
    const withSensitive = toggleFilter(a, { facet: 'is_sensitive', value: true })

    // ⚡ When both are written as query parameters
    const query = filtersToParams(withSensitive).toString()

    // ✅ Then the order is canonical and equal filters compare equal
    expect(query).toBe('kind=form_submitted&kind=navigation&is_sensitive=true')
    expect(filtersEqual(a, b)).toBe(true)
  })

  it('reads every facet back from the query it wrote', () => {
    // 📦 Given filters on every facet
    const filters = {
      kind: ['navigation'],
      host: ['a.example', 'b.example'],
      path_pattern: ['/user/:id'],
      is_sensitive: [false],
      session_id: ['s1'],
    } as const

    // ⚡ When they go through the query string and back
    const read = filtersFromParams(new URLSearchParams(filtersToParams(filters).toString()))

    // ✅ Then nothing is lost
    expect(read).toEqual(filters)
  })

  it('drops unknown, empty and repeated values from an untrusted query', () => {
    // 📦 Given a hand-written query
    const params = new URLSearchParams('kind=click&kind=navigation&kind=navigation&is_sensitive=yes&is_sensitive=true&host=&foo=bar')

    // ⚡ When it is read
    const filters = filtersFromParams(params)

    // ✅ Then only valid values remain
    expect(filters).toEqual({ ...emptyFilters, kind: ['navigation'], is_sensitive: [true] })
  })

  it('lists the selections in the order the user chose them', () => {
    // 📦 Given two session values chosen in a known order
    const filters = { ...emptyFilters, session_id: ['z', 'a'] }

    // ⚡ When the selections are listed
    const listed = selections(filters)

    // ✅ Then the order is kept and the filters count as set
    expect(listed).toEqual([{ facet: 'session_id', value: 'z' }, { facet: 'session_id', value: 'a' }])
    expect(hasFilters(filters)).toBe(true)
    expect(hasFilters(emptyFilters)).toBe(false)
  })
})
