import type { FacetSelection } from '../shared/api/filters'
import type { Session } from '../shared/api/schemas'

export type AppMsg =
  | { readonly type: 'FacetToggled'; readonly selection: FacetSelection }
  | { readonly type: 'FiltersCleared' }
  | { readonly type: 'ReplayRequested'; readonly session: Session }
  | { readonly type: 'ReplayExited' }
  /** The user moved through history (back, forward) or the page loaded. */
  | { readonly type: 'UrlChanged'; readonly search: string }

export type AppEffect = { readonly type: 'PushUrl'; readonly search: string }
