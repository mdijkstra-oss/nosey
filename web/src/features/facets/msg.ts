import type { Filters } from '../../shared/api/filters'
import type { Facets } from '../../shared/api/schemas'

export type FacetsMsg =
  | { readonly type: 'FiltersChanged'; readonly filters: Filters; readonly now: number }
  | { readonly type: 'Loaded'; readonly generation: number; readonly facets: Facets }
  | { readonly type: 'Failed'; readonly generation: number; readonly error: string }
  | { readonly type: 'EventArrived'; readonly now: number }
  | { readonly type: 'RefreshTimerFired'; readonly now: number }

export type FacetsEffect =
  | { readonly type: 'Fetch'; readonly generation: number; readonly filters: Filters }
  | { readonly type: 'ScheduleRefresh'; readonly delayMs: number }
  | { readonly type: 'CancelRefresh' }
