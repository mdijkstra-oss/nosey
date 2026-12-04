import type { Session, SessionsPage } from '../../shared/api/schemas'

export type SessionsMsg =
  | { readonly type: 'ReloadRequested' }
  | { readonly type: 'FirstPageLoaded'; readonly generation: number; readonly page: SessionsPage }
  | { readonly type: 'FirstPageFailed'; readonly generation: number; readonly error: string }
  | { readonly type: 'MoreRequested' }
  | { readonly type: 'MorePageLoaded'; readonly generation: number; readonly page: SessionsPage }
  | { readonly type: 'MorePageFailed'; readonly generation: number; readonly error: string }
  | { readonly type: 'SessionReceived'; readonly session: Session }

export type SessionsEffect =
  | { readonly type: 'FetchFirstPage'; readonly generation: number }
  | { readonly type: 'FetchMore'; readonly generation: number; readonly cursor: number }
