import type { Filters } from '../../shared/api/filters'
import type { AuditEvent } from '../../shared/api/schemas'

export type LoadStatus = 'loading' | 'ready' | 'failed'

/** `offline`: the browser gave up reconnecting; only a new stream helps. */
export type StreamState = 'closed' | 'connecting' | 'live' | 'reconnecting' | 'offline'

export interface EventsModel {
  readonly filters: Filters
  /** Increments on every new query, so results of an older query are dropped. */
  readonly generation: number
  readonly status: LoadStatus
  readonly error: string | null
  /** Newest first. */
  readonly items: readonly AuditEvent[]
  readonly nextCursor: string | null
  readonly loadingMore: boolean
  readonly moreError: string | null
  readonly stream: StreamState
  /** Cursor of the newest row seen, the start position for a new stream. */
  readonly streamCursor: string | null
}
