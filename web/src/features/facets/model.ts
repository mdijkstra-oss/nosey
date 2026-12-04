import type { Filters } from '../../shared/api/filters'
import type { Facets } from '../../shared/api/schemas'

export interface FacetsModel {
  readonly filters: Filters
  readonly generation: number
  readonly status: 'loading' | 'ready' | 'failed'
  readonly error: string | null
  /** The last counts, kept while a refresh loads so the sidebar does not flicker. */
  readonly facets: Facets | null
}
