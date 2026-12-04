import { z } from 'zod'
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

type FacetValue = FacetValues[FacetKey]

/** The parser of each facet value in a URL. Values that fail are dropped. */
const FACET_VALUE_SCHEMAS = {
  kind: eventKindSchema,
  host: z.string().min(1),
  path_pattern: z.string().min(1),
  is_sensitive: z.stringbool({ truthy: ['true'], falsy: ['false'] }),
  session_id: z.string().min(1),
} satisfies { readonly [K in FacetKey]: z.ZodType<FacetValues[K]> }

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

/** Reads filters from untrusted input (a URL). Unknown and repeated values are dropped, not rejected. */
export function filtersFromParams(params: URLSearchParams): Filters {
  let filters = emptyFilters
  for (const key of FACET_KEYS) {
    const values = params.getAll(key).flatMap((raw) => {
      const parsed = FACET_VALUE_SCHEMAS[key].safeParse(raw)
      return parsed.success ? [parsed.data] : []
    })
    filters = { ...filters, [key]: [...new Set(values)] }
  }
  return filters
}

export function filtersEqual(a: Filters, b: Filters): boolean {
  return filtersToParams(a).toString() === filtersToParams(b).toString()
}
