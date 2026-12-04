import type { FacetSelection } from '../shared/api/filters'
import type { Session } from '@nosey/api'

export type AppMsg =
  | { readonly type: 'FacetToggled'; readonly selection: FacetSelection }
  | { readonly type: 'FiltersCleared' }
  | { readonly type: 'ReplayRequested'; readonly session: Session }
  | { readonly type: 'ReplayExited' }
  /** The answer to FetchReplaySession. `session` is null when the backend has no such session. */
  | { readonly type: 'ReplaySessionLoaded'; readonly sessionId: string; readonly session: Session | null }
  /** The user moved through history (back, forward). */
  | { readonly type: 'UrlChanged'; readonly search: string }

export type AppEffect =
  | { readonly type: 'PushUrl'; readonly search: string }
  | { readonly type: 'FetchReplaySession'; readonly sessionId: string }
