import { FACET_KEYS, isSelected, type FacetKey, type FacetSelection, type Filters } from '../../shared/api/filters'
import type { Facets } from '../../shared/api/schemas'

export interface FacetOption {
  readonly selection: FacetSelection
  readonly label: string
  readonly count: number
  readonly checked: boolean
}

export interface FacetGroup {
  readonly key: FacetKey
  readonly title: string
  readonly options: readonly FacetOption[]
}

const TITLES: Record<FacetKey, string> = {
  kind: 'Type',
  host: 'Domain',
  path_pattern: 'Path',
  is_sensitive: 'Sensitive',
  session_id: 'Session',
}

function label(selection: FacetSelection): string {
  switch (selection.facet) {
    case 'kind':
      return selection.value === 'navigation' ? 'navigation' : 'form submitted'
    case 'is_sensitive':
      return selection.value ? 'sensitive' : 'not sensitive'
    default:
      return selection.value
  }
}

function bucketsOf(facets: Facets | null, key: FacetKey): { selection: FacetSelection; count: number }[] {
  if (facets === null) return []
  switch (key) {
    case 'kind':
      return facets.kind.map((b) => ({ selection: { facet: key, value: b.value }, count: b.count }))
    case 'host':
      return facets.host.map((b) => ({ selection: { facet: key, value: b.value }, count: b.count }))
    case 'path_pattern':
      return facets.path_pattern.map((b) => ({ selection: { facet: key, value: b.value }, count: b.count }))
    case 'is_sensitive':
      return facets.is_sensitive.map((b) => ({ selection: { facet: key, value: b.value }, count: b.count }))
    case 'session_id':
      return facets.session_id.map((b) => ({ selection: { facet: key, value: b.value }, count: b.count }))
  }
}

function selectedOf(filters: Filters, key: FacetKey): FacetSelection[] {
  return (filters[key] as readonly FacetSelection['value'][]).map((value) => ({ facet: key, value }) as FacetSelection)
}

/**
 * The checkbox groups of the sidebar. A checked value stays visible with count 0 when the backend no longer
 * returns it (it is over the 50-value cap, or the data changed), so the user can always uncheck it.
 */
export function facetGroups(facets: Facets | null, filters: Filters): readonly FacetGroup[] {
  return FACET_KEYS.map((key) => {
    const buckets = bucketsOf(facets, key)
    const missing = selectedOf(filters, key).filter((s) => !buckets.some((b) => b.selection.value === s.value))
    const options = [...buckets, ...missing.map((selection) => ({ selection, count: 0 }))].map(({ selection, count }) => ({
      selection,
      label: label(selection),
      count,
      checked: isSelected(filters, selection),
    }))
    return { key, title: TITLES[key], options }
  })
}
