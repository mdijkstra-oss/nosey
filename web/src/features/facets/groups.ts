import { FACET_KEYS, isSelected, selectionOf, selectionsOf, type FacetKey, type FacetSelection, type Filters } from '../../shared/api/filters'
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
  const buckets: readonly { value: FacetSelection['value']; count: number }[] = facets?.[key] ?? []
  return buckets.map((bucket) => ({ selection: selectionOf(key, bucket.value), count: bucket.count }))
}

/**
 * The checkbox groups of the sidebar. A checked value stays visible with count 0 when the backend no longer
 * returns it (it is over the 50-value cap, or the data changed), so the user can always uncheck it.
 */
export function facetGroups(facets: Facets | null, filters: Filters): readonly FacetGroup[] {
  return FACET_KEYS.map((key) => {
    const buckets = bucketsOf(facets, key)
    const missing = selectionsOf(filters, key).filter((s) => !buckets.some((b) => b.selection.value === s.value))
    const options = [...buckets, ...missing.map((selection) => ({ selection, count: 0 }))].map(({ selection, count }) => ({
      selection,
      label: label(selection),
      count,
      checked: isSelected(filters, selection),
    }))
    return { key, title: TITLES[key], options }
  })
}
