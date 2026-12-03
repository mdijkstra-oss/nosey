import type { Filters } from '../../shared/api/filters'
import type { AuditEvent, EventsPage } from '../../shared/api/schemas'

export type EventsMsg =
  | { readonly type: 'FiltersChanged'; readonly filters: Filters }
  | { readonly type: 'FirstPageLoaded'; readonly generation: number; readonly page: EventsPage }
  | { readonly type: 'FirstPageFailed'; readonly generation: number; readonly error: string }
  | { readonly type: 'RetryRequested' }
  | { readonly type: 'MoreRequested' }
  | { readonly type: 'MorePageLoaded'; readonly generation: number; readonly page: EventsPage }
  | { readonly type: 'MorePageFailed'; readonly generation: number; readonly error: string }
  | { readonly type: 'StreamOpened'; readonly generation: number }
  | { readonly type: 'StreamDropped'; readonly generation: number; readonly closed: boolean }
  | { readonly type: 'StreamEventReceived'; readonly generation: number; readonly event: AuditEvent; readonly cursor: string | null }
  | { readonly type: 'StreamRestartRequested' }

export type EventsEffect =
  | { readonly type: 'FetchFirstPage'; readonly generation: number; readonly filters: Filters }
  | { readonly type: 'FetchMore'; readonly generation: number; readonly filters: Filters; readonly cursor: string }
  | { readonly type: 'OpenStream'; readonly generation: number; readonly filters: Filters; readonly after: string | null }
  | { readonly type: 'CloseStream' }
  | { readonly type: 'NotifyEventArrived' }
  | { readonly type: 'NotifyStreamResumed' }
