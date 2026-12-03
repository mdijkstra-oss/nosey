import { describe, expect, it } from 'vitest'
import { emptyFilters } from '../../shared/api/filters'
import { facetGroups } from './groups'

describe('facet groups', () => {
  it('shows each value with its count and check state', () => {
    // 📦 Given counts and one checked kind
    const facets = {
      kind: [{ value: 'navigation' as const, count: 120 }, { value: 'form_submitted' as const, count: 8 }],
      host: [],
      path_pattern: [],
      is_sensitive: [{ value: true, count: 14 }],
      session_id: [],
    }
    const filters = { ...emptyFilters, kind: ['navigation' as const] }

    // ⚡ When the groups are built
    const groups = facetGroups(facets, filters)

    // ✅ Then the groups follow the sidebar order with labels and counts
    expect(groups.map((g) => g.title)).toEqual(['Type', 'Domain', 'Path', 'Sensitive', 'Session'])
    expect(groups[0]?.options.map((o) => [o.label, o.count, o.checked])).toEqual([
      ['navigation', 120, true],
      ['form submitted', 8, false],
    ])
    expect(groups[3]?.options[0]?.label).toBe('sensitive')
  })

  it('keeps a checked value that the counts no longer contain', () => {
    // 📦 Given a checked host that is missing from the counts
    const filters = { ...emptyFilters, host: ['gone.example'] }

    // ⚡ When the groups are built before any counts loaded
    const groups = facetGroups(null, filters)

    // ✅ Then the host stays visible with count 0, so it can be unchecked
    expect(groups[1]?.options).toEqual([
      { selection: { facet: 'host', value: 'gone.example' }, label: 'gone.example', count: 0, checked: true },
    ])
  })
})
