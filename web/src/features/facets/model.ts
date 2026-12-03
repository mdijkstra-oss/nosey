import type { Filters } from '../../shared/api/filters'
import type { Facets } from '../../shared/api/schemas'

/** architecture/WEB.md, Data flow: refresh the counts at most once every 2 seconds while events stream in. */
export const REFRESH_INTERVAL_MS = 2000

export interface FacetsModel {
  readonly filters: Filters
  readonly generation: number
  readonly status: 'loading' | 'ready' | 'failed'
  readonly error: string | null
  /** The last counts, kept while a refresh loads so the sidebar does not flicker. */
  readonly facets: Facets | null
  readonly lastRequestAt: number
  readonly refreshScheduled: boolean
}
