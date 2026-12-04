import type { Filters } from '../../shared/api/filters'
import type { AuditEvent } from '@nosey/api'

export type LoadStatus = 'loading' | 'ready' | 'failed'

/** `offline`: the browser gave up reconnecting; only a new stream helps. */
export type StreamState = 'closed' | 'connecting' | 'live' | 'reconnecting' | 'offline'

export interface EventsModel {
  readonly filters: Filters
  /** Increments on every new query, so results of an older query are dropped. */
  readonly generation: number
  readonly status: LoadStatus
  readonly error: string | null
  /** Newest seq first. */
  readonly items: readonly AuditEvent[]
  /** Ids of the rows that the stream added. The list shows each with a short highlight. */
  readonly fresh: ReadonlySet<string>
  /** The most rows the list keeps while the stream adds rows. It grows when the user loads older rows. */
  readonly window: number
  readonly nextCursor: number | null
  readonly loadingMore: boolean
  readonly moreError: string | null
  readonly stream: StreamState
  /** Seq of the newest row seen, the start position for a new stream. */
  readonly streamCursor: number | null
}
