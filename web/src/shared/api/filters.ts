import type { EventKind, paths } from '@nosey/api'

// The filter names are the query parameter names of GET /v1/events, so the page URL and the API share one encoding.
export const FACET_KEYS = ['kind', 'host', 'path_pattern', 'is_sensitive', 'session_id'] as const
export type FacetKey = (typeof FACET_KEYS)[number]

export interface FacetValues {
  kind: EventKind
  host: string
  path_pattern: string
  is_sensitive: boolean
  session_id: string
}

export type Filters = { readonly [K in FacetKey]: readonly FacetValues[K][] }

export type FacetSelection = { [K in FacetKey]: { readonly facet: K; readonly value: FacetValues[K] } }[FacetKey]

export const emptyFilters: Filters = { kind: [], host: [], path_pattern: [], is_sensitive: [], session_id: [] }

type FacetValue = FacetValues[FacetKey]

// A Record, so the compiler fails when the API adds or drops a kind.
const EVENT_KINDS: Readonly<Record<EventKind, true>> = { navigation: true, form_submitted: true }

const nonEmpty = (raw: string): string | undefined => (raw === '' ? undefined : raw)

/** The parser of each facet value in a URL. Values that fail are dropped. */
const FACET_VALUE_PARSERS: { readonly [K in FacetKey]: (raw: string) => FacetValues[K] | undefined } = {
  kind: (raw) => (Object.hasOwn(EVENT_KINDS, raw) ? (raw as EventKind) : undefined),
  host: nonEmpty,
  path_pattern: nonEmpty,
  is_sensitive: (raw) => (raw === 'true' ? true : raw === 'false' ? false : undefined),
  session_id: nonEmpty,
}

/** TypeScript cannot tie a value to a key that is a union of keys, so this is the one cast. */
export function selectionOf(facet: FacetKey, value: FacetValue): FacetSelection {
  return { facet, value } as FacetSelection
}

function valuesOf(filters: Filters, key: FacetKey): readonly FacetValue[] {
  return filters[key]
}

export function selectionsOf(filters: Filters, key: FacetKey): readonly FacetSelection[] {
  return valuesOf(filters, key).map((value) => selectionOf(key, value))
}

export function selections(filters: Filters): readonly FacetSelection[] {
  return FACET_KEYS.flatMap((key) => selectionsOf(filters, key))
}

export function isSelected(filters: Filters, selection: FacetSelection): boolean {
  return valuesOf(filters, selection.facet).includes(selection.value)
}

export function toggleFilter(filters: Filters, selection: FacetSelection): Filters {
  const values = valuesOf(filters, selection.facet)
  const next = values.includes(selection.value) ? values.filter((v) => v !== selection.value) : [...values, selection.value]
  return { ...filters, [selection.facet]: next }
}

export function hasFilters(filters: Filters): boolean {
  return FACET_KEYS.some((key) => filters[key].length > 0)
}

/** Writes the filters in a fixed order, so equal filters give equal strings. */
export function filtersToParams(filters: Filters): URLSearchParams {
  const params = new URLSearchParams()
  for (const key of FACET_KEYS) {
    for (const value of filters[key].map(String).sort()) params.append(key, value)
  }
  return params
}

type FilterQuery = Pick<NonNullable<paths['/v1/events']['get']['parameters']['query']>, FacetKey>

const sorted = <T extends string>(values: readonly T[]): T[] => [...values].sort()

/** The filters as API query parameters, sorted, so equal filters give equal requests. */
export function filtersToQuery(filters: Filters): FilterQuery {
  return {
    kind: sorted(filters.kind),
    host: sorted(filters.host),
    path_pattern: sorted(filters.path_pattern),
    is_sensitive: sorted(filters.is_sensitive.map((v) => (v ? 'true' : 'false'))),
    session_id: sorted(filters.session_id),
  }
}

/** Reads filters from untrusted input (a URL). Unknown and repeated values are dropped, not rejected. */
export function filtersFromParams(params: URLSearchParams): Filters {
  let filters = emptyFilters
  for (const key of FACET_KEYS) {
    const values = params.getAll(key).flatMap((raw) => {
      const value = FACET_VALUE_PARSERS[key](raw)
      return value === undefined ? [] : [value]
    })
    filters = { ...filters, [key]: [...new Set(values)] }
  }
  return filters
}

export function filtersEqual(a: Filters, b: Filters): boolean {
  return filtersToParams(a).toString() === filtersToParams(b).toString()
}
