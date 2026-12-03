import { eventKindSchema, type EventKind } from './schemas'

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

function toggle<T>(values: readonly T[], value: T): readonly T[] {
  return values.includes(value) ? values.filter((v) => v !== value) : [...values, value]
}

export function toggleFilter(filters: Filters, selection: FacetSelection): Filters {
  switch (selection.facet) {
    case 'kind':
      return { ...filters, kind: toggle(filters.kind, selection.value) }
    case 'host':
      return { ...filters, host: toggle(filters.host, selection.value) }
    case 'path_pattern':
      return { ...filters, path_pattern: toggle(filters.path_pattern, selection.value) }
    case 'is_sensitive':
      return { ...filters, is_sensitive: toggle(filters.is_sensitive, selection.value) }
    case 'session_id':
      return { ...filters, session_id: toggle(filters.session_id, selection.value) }
  }
}

export function isSelected(filters: Filters, selection: FacetSelection): boolean {
  return (filters[selection.facet] as readonly unknown[]).includes(selection.value)
}

export function selections(filters: Filters): FacetSelection[] {
  return [
    ...filters.kind.map((value) => ({ facet: 'kind', value }) as const),
    ...filters.host.map((value) => ({ facet: 'host', value }) as const),
    ...filters.path_pattern.map((value) => ({ facet: 'path_pattern', value }) as const),
    ...filters.is_sensitive.map((value) => ({ facet: 'is_sensitive', value }) as const),
    ...filters.session_id.map((value) => ({ facet: 'session_id', value }) as const),
  ]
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

function unique<T>(values: readonly T[]): readonly T[] {
  return [...new Set(values)]
}

/** Reads filters from untrusted input (a URL); unknown values are dropped, not rejected. */
export function filtersFromParams(params: URLSearchParams): Filters {
  const strings = (key: FacetKey) => unique(params.getAll(key).filter((v) => v !== ''))
  return {
    kind: unique(params.getAll('kind').flatMap((v) => {
      const parsed = eventKindSchema.safeParse(v)
      return parsed.success ? [parsed.data] : []
    })),
    host: strings('host'),
    path_pattern: strings('path_pattern'),
    is_sensitive: unique(params.getAll('is_sensitive').flatMap((v) => (v === 'true' ? [true] : v === 'false' ? [false] : []))),
    session_id: strings('session_id'),
  }
}

export function filtersEqual(a: Filters, b: Filters): boolean {
  return filtersToParams(a).toString() === filtersToParams(b).toString()
}
