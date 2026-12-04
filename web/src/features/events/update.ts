import { filtersEqual, type Filters } from '../../shared/api/filters'
import type { AuditEvent } from '@nosey/api'
import { assertNever, isStale } from '../../shared/elm/types'
import type { EventsModel } from './model'
import type { EventsEffect, EventsMsg } from './msg'

type Result = readonly [EventsModel, readonly EventsEffect[]]

/** A dashboard that stays open for days must not keep every row the stream sent. */
export const WINDOW_ROWS = 500

export function init(filters: Filters): Result {
  const model: EventsModel = {
    filters,
    generation: 1,
    status: 'loading',
    error: null,
    items: [],
    fresh: new Set(),
    window: WINDOW_ROWS,
    nextCursor: null,
    loadingMore: false,
    moreError: null,
    stream: 'closed',
    streamCursor: null,
  }
  return [model, [{ type: 'FetchFirstPage', generation: 1, filters }]]
}

function restart(model: EventsModel, filters: Filters): Result {
  const generation = model.generation + 1
  return [
    { ...init(filters)[0], generation },
    [{ type: 'CloseStream' }, { type: 'FetchFirstPage', generation, filters }],
  ]
}

/**
 * The list shows the Webfuse time, so it sorts by it. The pages and the stream come in arrival order (seq): a retried
 * delivery arrives late with an old time. The wire format has a fixed width, so the strings compare as times.
 */
function newestFirst(a: AuditEvent, b: AuditEvent): number {
  if (a.occurred_at !== b.occurred_at) return a.occurred_at < b.occurred_at ? 1 : -1
  return b.seq - a.seq
}

/**
 * Adds a live row at its place by time. A row below the loaded seq range (the stream resends up to 200 seq values)
 * is left for paging, so it is not shown twice.
 */
export function insertEvent(items: readonly AuditEvent[], event: AuditEvent, seq: number, nextCursor: number | null): readonly AuditEvent[] {
  if (items.some((item) => item.id === event.id)) return items
  if (nextCursor !== null && seq < nextCursor) return items
  return [...items, event].sort(newestFirst)
}

function appendPage(items: readonly AuditEvent[], page: readonly AuditEvent[]): readonly AuditEvent[] {
  const seen = new Set(items.map((item) => item.id))
  return [...items, ...page.filter((item) => !seen.has(item.id))].sort(newestFirst)
}

export function update(model: EventsModel, msg: EventsMsg): Result {
  if (isStale(model, msg)) return [model, []]

  switch (msg.type) {
    case 'FiltersChanged':
      return filtersEqual(model.filters, msg.filters) ? [model, []] : restart(model, msg.filters)

    case 'RetryRequested':
      return model.status === 'failed' ? restart(model, model.filters) : [model, []]

    case 'FirstPageLoaded':
      return [
        {
          ...model,
          status: 'ready',
          items: [...msg.page.items].sort(newestFirst),
          nextCursor: msg.page.next_cursor,
          stream: 'connecting',
          streamCursor: msg.page.head_cursor,
        },
        [{ type: 'OpenStream', generation: model.generation, filters: model.filters, after: msg.page.head_cursor }],
      ]

    case 'FirstPageFailed':
      return [{ ...model, status: 'failed', error: msg.error }, []]

    case 'MoreRequested':
      if (model.status !== 'ready' || model.loadingMore || model.nextCursor === null) return [model, []]
      return [
        { ...model, loadingMore: true, moreError: null },
        [{ type: 'FetchMore', generation: model.generation, filters: model.filters, cursor: model.nextCursor }],
      ]

    case 'MorePageLoaded': {
      const items = appendPage(model.items, msg.page.items)
      // The user asked for these rows, so the window grows to hold them.
      return [{ ...model, loadingMore: false, items, nextCursor: msg.page.next_cursor, window: Math.max(model.window, items.length) }, []]
    }

    case 'MorePageFailed':
      return [{ ...model, loadingMore: false, moreError: msg.error }, []]

    case 'StreamOpened':
      // A stream sends no session change from before it opened, so the sessions load again at each open.
      return [{ ...model, stream: 'live' }, [{ type: 'NotifyStreamOpened' }]]

    case 'StreamDropped':
      if (msg.closed) return [{ ...model, stream: 'offline' }, [{ type: 'CloseStream' }]]
      return [{ ...model, stream: 'reconnecting' }, []]

    case 'StreamRestartRequested':
      if (model.stream !== 'offline' || model.streamCursor === null) return [model, []]
      return [
        { ...model, stream: 'reconnecting' },
        [{ type: 'OpenStream', generation: model.generation, filters: model.filters, after: model.streamCursor }],
      ]

    case 'StreamEventReceived': {
      const items = insertEvent(model.items, msg.event, msg.seq, model.nextCursor)
      const kept = items.slice(0, model.window)
      const fresh = new Set(model.fresh)
      if (items !== model.items) fresh.add(msg.event.id)
      for (const dropped of items.slice(model.window)) fresh.delete(dropped.id)
      // "Load older events" reads below the cursor by seq, so the cursor goes above every row that left the window.
      const nextCursor = items.slice(model.window).reduce<number | null>((cursor, row) => Math.max(cursor ?? 0, row.seq + 1), model.nextCursor)
      return [{ ...model, items: kept, fresh, nextCursor, streamCursor: msg.seq }, [{ type: 'NotifyEventArrived' }]]
    }

    default:
      return assertNever(msg)
  }
}
